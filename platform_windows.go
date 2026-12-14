package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	k32             = syscall.NewLazyDLL("kernel32.dll")
	shell           = syscall.NewLazyDLL("shell32.dll")
	enumInterface   = setup.NewProc("SetupDiEnumDeviceInterfaces")
	detailInterface = setup.NewProc("SetupDiGetDeviceInterfaceDetailW")
	driveBits       = k32.NewProc("GetLogicalDrives")
	driveType       = k32.NewProc("GetDriveTypeW")
	shellOpen       = shell.NewProc("ShellExecuteW")
	shellExec       = shell.NewProc("ShellExecuteExW")
	sysDir          = k32.NewProc("GetSystemDirectoryW")
	wait            = k32.NewProc("WaitForSingleObject")
	exitCode        = k32.NewProc("GetExitCodeProcess")
)

type shellInfo struct {
	size, mask                   uint32
	hwnd, verb, file, param, dir uintptr
	show                         int32
	instance, idList, class, key uintptr
	hotkey                       uint32
	icon, process                uintptr
}

func txt(s string) *uint16  { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }
func openBrowser(url string) {
	p := txt(url)
	verb := txt("open")
	shellOpen.Call(0, ptr(verb), ptr(p), 0, 0, 1)
	runtime.KeepAlive(p)
	runtime.KeepAlive(verb)
}
func rescan() error {
	var dir [32768]uint16
	n, _, e := sysDir.Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		return fmt.Errorf("не намерих системната програма: %v", e)
	}
	params := txt("/scan-devices")
	f := txt(filepath.Join(syscall.UTF16ToString(dir[:n]), "pnputil.exe"))
	verb := txt("runas")
	info := shellInfo{mask: 0x40, verb: ptr(verb), file: ptr(f), param: ptr(params)}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, er := shellExec.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(verb)
	runtime.KeepAlive(f)
	runtime.KeepAlive(params)
	if ok == 0 {
		if er == syscall.Errno(1223) {
			return fmt.Errorf("администраторското потвърждение е отказано")
		}
		return fmt.Errorf("Windows не стартира повторното откриване: %v", er)
	}
	if info.process == 0 {
		return fmt.Errorf("Windows не върна резултат")
	}
	defer syscall.CloseHandle(syscall.Handle(info.process))
	w, _, _ := wait.Call(info.process, 45000)
	if w != 0 {
		return fmt.Errorf("Windows не потвърди резултат; сканирането може още да върви")
	}
	var code uint32
	got, _, _ := exitCode.Call(info.process, uintptr(unsafe.Pointer(&code)))
	if got == 0 || code != 0 {
		return fmt.Errorf("PnPUtil не потвърди успех (код %d)", code)
	}
	return nil
}

var hubGUID = syscall.GUID{Data1: 0xf18a0e88, Data2: 0xc30c, Data3: 0x11d0, Data4: [8]byte{0x88, 0x15, 0x00, 0xa0, 0xc9, 0x06, 0xbe, 0xd8}}

type interfaceInfo struct {
	size     uint32
	id       syscall.GUID
	flags    uint32
	reserved uintptr
}
type hub struct {
	path, name string
	root       bool
	controller device
}

var openDeviceInfo = setup.NewProc("SetupDiOpenDeviceInfoW")

func nodeID(node uint32) string {
	var buf [512]uint16
	r, _, _ := getParentID.Call(uintptr(node), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}
func parentController(node uint32) device {
	var parent uint32
	r, _, _ := getParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(node), 0)
	if r != 0 {
		return device{}
	}
	id := nodeID(parent)
	if id == "" {
		return device{}
	}
	h, _, _ := getDEVs.Call(0, 0, 0, 6)
	if h == ^uintptr(0) {
		return device{}
	}
	defer dropDEVs.Call(h)
	var d devInfo
	d.Size = uint32(unsafe.Sizeof(d))
	u := txt(id)
	ok, _, _ := openDeviceInfo.Call(h, ptr(u), 0, 0, uintptr(unsafe.Pointer(&d)))
	runtime.KeepAlive(u)
	if ok == 0 {
		return device{}
	}
	return device{name: displayName(property(h, &d, 12), busName(h, &d), property(h, &d, 0)), path: property(h, &d, 35)}
}

func hubPaths() ([]hub, error) {
	h, _, e := getDEVs.Call(uintptr(unsafe.Pointer(&hubGUID)), 0, 0, 0x12)
	if h == ^uintptr(0) {
		return nil, e
	}
	defer dropDEVs.Call(h)
	var hubs []hub
	for i := uintptr(0); ; i++ {
		v := interfaceInfo{}
		v.size = uint32(unsafe.Sizeof(v))
		ok, _, err := enumInterface.Call(h, 0, uintptr(unsafe.Pointer(&hubGUID)), i, uintptr(unsafe.Pointer(&v)))
		if ok == 0 {
			if err == syscall.Errno(259) {
				break
			}
			return hubs, err
		}
		var size uint32
		detailInterface.Call(h, uintptr(unsafe.Pointer(&v)), 0, 0, uintptr(unsafe.Pointer(&size)), 0)
		if size < 10 || size > 65536 {
			continue
		}
		buf := make([]byte, size)
		binary.LittleEndian.PutUint32(buf, 8)
		var d devInfo
		d.Size = uint32(unsafe.Sizeof(d))
		ok, _, _ = detailInterface.Call(h, uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&buf[0])), uintptr(size), 0, uintptr(unsafe.Pointer(&d)))
		if ok == 0 {
			continue
		}
		p := utf16Bytes(buf[4:])
		if p != "" {
			root := strings.HasPrefix(strings.ToUpper(nodeID(d.DevInst)), `USB\ROOT_HUB`)
			info := hub{path: p, name: displayName(property(h, &d, 12), busName(h, &d), property(h, &d, 0), "USB концентратор"), root: root}
			if root {
				info.controller = parentController(d.DevInst)
			}
			hubs = append(hubs, info)
		}
	}
	return hubs, nil
}
func utf16Bytes(b []byte) string {
	t := make([]uint16, len(b)/2)
	for i := range t {
		t[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	return syscall.UTF16ToString(t)
}
func openUSB(path string, access uint32) (syscall.Handle, error) {
	return syscall.CreateFile(txt(path), access, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
}
func ioctl(h syscall.Handle, code uint32, in []byte, out []byte) (uint32, error) {
	var a, b *byte
	var n uint32
	if len(in) > 0 {
		a = &in[0]
	}
	if len(out) > 0 {
		b = &out[0]
	}
	e := syscall.DeviceIoControl(h, code, a, uint32(len(in)), b, uint32(len(out)), &n, nil)
	return n, e
}
func readPorts(list []device) ([]port, []string, error) {
	hubs, e := hubPaths()
	if e != nil && len(hubs) == 0 {
		return nil, nil, e
	}
	if len(hubs) == 0 {
		return nil, []string{"Windows не върна достъпни USB концентратори."}, nil
	}
	name := map[string]device{}
	for _, d := range list {
		if d.driver != "" {
			name[strings.ToLower(d.driver)] = d
		}
	}
	var records []connectorRecord
	hiddenUnknown := 0
	var warnings []string
	if e != nil {
		warnings = append(warnings, "Списъкът с USB концентратори е непълен.")
	}
	for idx, hh := range hubs {
		label := fmt.Sprintf("%d · %s", idx+1, hh.name)
		h, err := openUSB(hh.path, 0x40000000)
		if err != nil {
			h, err = openUSB(hh.path, 0)
		}
		if err != nil {
			warnings = append(warnings, label+": няма достъп до портовете.")
			continue
		}
		info := make([]byte, 128)
		n, err := ioctl(h, 0x220408, info, info)
		if err != nil || n < 7 || info[6] == 0 {
			warnings = append(warnings, label+": Windows не върна брой портове.")
			syscall.CloseHandle(h)
			continue
		}
		for i := 1; i <= int(info[6]); i++ {
			p := port{Key: connectorKey(hh.path, i), Hub: label, Number: i, Code: -1, Source: portSource(hh.root, hh.name, hh.controller, list)}
			query := make([]byte, 8192)
			binary.LittleEndian.PutUint32(query, uint32(i))
			cn, er := ioctl(h, 0x220458, query, query)
			if er != nil || cn < 18 || cn > uint32(len(query)) {
				hiddenUnknown++
				continue
			}
			visible, many, isC, other, no, ok := decodeConnector(query[:cn])
			if !ok {
				hiddenUnknown++
				continue
			}
			p.TypeC = isC
			rec := connectorRecord{Visible: visible}
			if other != "" && no > 0 {
				rec.Others = append(rec.Others, connectorKey(other, no))
			}
			if many {
				for j := 1; j < 4; j++ {
					clear(query)
					binary.LittleEndian.PutUint32(query, uint32(i))
					binary.LittleEndian.PutUint16(query[12:], uint16(j))
					cn, er = ioctl(h, 0x220458, query, query)
					if er != nil || cn < 18 || cn > uint32(len(query)) {
						break
					}
					_, _, _, other, no, _ = decodeConnector(query[:cn])
					if other != "" && no > 0 {
						rec.Others = append(rec.Others, connectorKey(other, no))
					}
				}
			}
			buf := make([]byte, 8192)
			binary.LittleEndian.PutUint32(buf, uint32(i))
			n, err := ioctl(h, 0x220448, buf, buf)
			if err == nil && n >= 35 {
				p.Code, p.VID, p.PID = decodePort(buf[:n])
				if p.Code == 1 {
					v2 := make([]byte, 16)
					binary.LittleEndian.PutUint32(v2, uint32(i))
					binary.LittleEndian.PutUint32(v2[4:], 16)
					binary.LittleEndian.PutUint32(v2[8:], 4)
					got, errV2 := ioctl(h, 0x22045c, v2, v2)
					p.Speed = linkSpeed(buf[23], binary.LittleEndian.Uint32(v2[12:]), errV2 == nil && got >= 16)
				}
				if p.Code != 0 {
					key := make([]byte, 4096)
					binary.LittleEndian.PutUint32(key, uint32(i))
					n, err = ioctl(h, 0x220420, key, key)
					if err == nil && n >= 10 {
						found := name[strings.ToLower(utf16Bytes(key[8:n]))]
						p.Device, p.Class, p.Problem = found.name, found.class, found.problem
						p.DriverInstance = found.id
					}
					if p.Device == "" && p.VID != 0 {
						p.Device = fmt.Sprintf("USB устройство · %04X:%04X", p.VID, p.PID)
					}
					if p.Device == "" && p.Code == 1 {
						p.Device = "Устройство без име"
					}
				}
			}
			rec.Port = p
			records = append(records, rec)
		}
		syscall.CloseHandle(h)
	}
	if hiddenUnknown > 0 {
		warnings = append(warnings, fmt.Sprintf("Скрити са %d записа, за които Windows не потвърди физическа букса.", hiddenUnknown))
	}
	return physicalPorts(records), warnings, nil
}

func usbBus(h syscall.Handle) bool {
	query := make([]byte, 12)
	desc := make([]byte, 1024)
	n, e := ioctl(h, 0x002d1400, query, desc)
	return e == nil && n >= 32 && binary.LittleEndian.Uint32(desc[28:]) == 7
}
func verifyDrive(name string) bool {
	if len(name) != 2 || name[0] < 'A' || name[0] > 'Z' || name[1] != ':' || strings.EqualFold(name, os.Getenv("SystemDrive")) {
		return false
	}
	w := txt(name + `\`)
	typ, _, _ := driveType.Call(ptr(w))
	runtime.KeepAlive(w)
	if typ != 2 && typ != 3 {
		return false
	}
	h, e := openUSB(`\\.\`+name, 0)
	if e != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	if usbBus(h) {
		return true
	}
	nbuf := make([]byte, 12)
	n, e := ioctl(h, 0x002d1080, nil, nbuf)
	if e != nil || n < 12 || binary.LittleEndian.Uint32(nbuf) != 7 {
		return false
	}
	disk, e := openUSB(fmt.Sprintf(`\\.\PhysicalDrive%d`, binary.LittleEndian.Uint32(nbuf[4:])), 0)
	if e != nil {
		return false
	}
	defer syscall.CloseHandle(disk)
	return usbBus(disk)
}
func listDrives() []string {
	m, _, _ := driveBits.Call()
	var list []string
	for i := 0; i < 26; i++ {
		if m&(1<<i) != 0 {
			v := fmt.Sprintf("%c:", 'A'+i)
			if verifyDrive(v) {
				list = append(list, v)
			}
		}
	}
	return list
}
func safeOnDisk(i os.FileInfo) bool {
	props, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && props.FileAttributes&0x400 == 0
}

func openDeviceSettings(topic string) error {
	var dir [32768]uint16
	n, _, e := sysDir.Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		return fmt.Errorf("не намерих системната папка: %v", e)
	}
	base := syscall.UTF16ToString(dir[:n])
	var path string
	switch topic {
	case "devices":
		path = filepath.Join(base, "devmgmt.msc")
	case "power":
		path = filepath.Join(base, "powercfg.cpl")
	case "drivers":
		path = "ms-settings:windowsupdate-optionalupdates"
	default:
		return fmt.Errorf("непозната системна опция")
	}
	verb, target := txt("open"), txt(path)
	result, _, err := shellOpen.Call(0, ptr(verb), ptr(target), 0, 0, 1)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(target)
	if result <= 32 && topic == "drivers" {
		target = txt("ms-settings:windowsupdate")
		result, _, err = shellOpen.Call(0, ptr(verb), ptr(target), 0, 0, 1)
		runtime.KeepAlive(verb)
		runtime.KeepAlive(target)
	}
	if result <= 32 {
		if topic == "drivers" {
			return fmt.Errorf("Windows не отвори настройките. Отвори Настройки → Windows Update → Незадължителни актуализации")
		}
		return fmt.Errorf("Windows не отвори настройките: %v", err)
	}
	return nil
}

var getVolumeInfo = k32.NewProc("GetVolumeInformationW")

func mountInfo(letter string) driveEntry {
	d := driveEntry{Letter: letter, Name: "USB носител"}
	if len(letter) != 2 || letter[0] < 'A' || letter[0] > 'Z' || letter[1] != ':' {
		return d
	}
	u := txt(letter + "\\")
	var name, fs [261]uint16
	var serial, component, flags uint32
	ok, _, _ := getVolumeInfo.Call(ptr(u), uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)), uintptr(unsafe.Pointer(&serial)), uintptr(unsafe.Pointer(&component)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&fs[0])), uintptr(len(fs)))
	runtime.KeepAlive(u)
	if ok != 0 {
		v := strings.TrimSpace(syscall.UTF16ToString(name[:]))
		if v != "" {
			d.Name = v
		}
		d.Ref = portRef(fmt.Sprintf("%s|%08x|%s|%s", letter, serial, v, syscall.UTF16ToString(fs[:])))
	}
	return d
}
