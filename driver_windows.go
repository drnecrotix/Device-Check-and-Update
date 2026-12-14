package main

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	createDriverSet   = setup.NewProc("SetupDiCreateDeviceInfoList")
	buildDriverList   = setup.NewProc("SetupDiBuildDriverInfoList")
	enumDriverList    = setup.NewProc("SetupDiEnumDriverInfoW")
	destroyDriverList = setup.NewProc("SetupDiDestroyDriverInfoList")
	locateDevice      = cfg.NewProc("CM_Locate_DevNodeW")
)

const compatDrivers = 2

type drvInfo struct {
	size, kind                          uint32
	reserved                            uintptr
	description, manufacturer, provider [256]uint16
	date                                syscall.Filetime
	version                             uint64
}

// SP_DRVINFO_DATA_V2_W on x64.
var _ [1568 - unsafe.Sizeof(drvInfo{})]byte
var _ [unsafe.Sizeof(drvInfo{}) - 1568]byte

func liveUSBDriver(id string) (uintptr, *devInfo, error) {
	if !usbDriverTarget(id) {
		return 0, nil, fmt.Errorf("Windows не потвърди конкретно свързано USB устройство.")
	}
	u := txt(id)
	var present uint32
	rt, _, _ := locateDevice.Call(uintptr(unsafe.Pointer(&present)), ptr(u), 0)
	runtime.KeepAlive(u)
	if rt != 0 {
		return 0, nil, fmt.Errorf("Устройството вече не е налично.")
	}
	h, _, e := createDriverSet.Call(0, 0)
	if h == ^uintptr(0) {
		return 0, nil, e
	}
	d := &devInfo{Size: uint32(unsafe.Sizeof(devInfo{}))}
	ok, _, e := openDeviceInfo.Call(h, ptr(u), 0, 0, uintptr(unsafe.Pointer(d)))
	runtime.KeepAlive(u)
	if ok == 0 {
		dropDEVs.Call(h)
		return 0, nil, e
	}
	if strings.HasPrefix(strings.ToUpper(id), `HID\`) && !hasUSBParent(d.DevInst) {
		dropDEVs.Call(h)
		return 0, nil, fmt.Errorf("Това HID устройство не е потвърдено като USB.")
	}
	return h, d, nil
}
func driverProperty(h uintptr, d *devInfo, pid uint32) ([]byte, uint32) {
	key := propertyKey{syscall.GUID{Data1: 0xa8b865dd, Data2: 0x2e3d, Data3: 0x4094, Data4: [8]byte{0xad, 0x97, 0xe5, 0x93, 0xa7, 0x0c, 0x75, 0xd6}}, pid}
	p := make([]byte, 1024)
	var typ, n uint32
	ok, _, _ := getProp.Call(h, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)), uintptr(unsafe.Pointer(&n)), 0)
	if ok == 0 || n > uint32(len(p)) {
		return nil, 0
	}
	return p[:n], typ
}
func stringProp(h uintptr, d *devInfo, pid uint32) string {
	p, typ := driverProperty(h, d, pid)
	if typ != 0x12 {
		return ""
	}
	return utf16Bytes(p)
}
func driverDate(t syscall.Filetime) string {
	if t.LowDateTime == 0 && t.HighDateTime == 0 {
		return ""
	}
	out := time.Unix(0, t.Nanoseconds()).UTC()
	if out.Year() < 1980 || out.Year() > 2200 {
		return ""
	}
	return out.Format("2006-01-02")
}
func queryDrivers(id string) (driverVersion, []driverVersion, int, string, error) {
	var current driverVersion
	h, d, e := liveUSBDriver(id)
	if e != nil {
		return current, nil, 0, "", e
	}
	defer dropDEVs.Call(h)
	current.Version = stringProp(h, d, 3)
	current.Provider = stringProp(h, d, 9)
	if b, typ := driverProperty(h, d, 2); typ == 0x10 && len(b) >= 8 {
		current.Date = driverDate(syscall.Filetime{LowDateTime: binary.LittleEndian.Uint32(b), HighDateTime: binary.LittleEndian.Uint32(b[4:])})
	}
	var flags, problem uint32
	stat, _, _ := getStatus.Call(uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&problem)), uintptr(d.DevInst), 0)
	prob := int(problem)
	if stat != 0 {
		prob = -1
	}
	ok, _, _ := buildDriverList.Call(h, uintptr(unsafe.Pointer(d)), compatDrivers)
	if ok == 0 {
		return current, nil, prob, "Windows не предостави списък с локални съвместими пакети.", nil
	}
	defer destroyDriverList.Call(h, uintptr(unsafe.Pointer(d)), compatDrivers)
	var list []driverVersion
	seen := map[string]bool{}
	note := ""
	for i := uintptr(0); i < 64; i++ {
		x := drvInfo{size: uint32(unsafe.Sizeof(drvInfo{}))}
		ok, _, err := enumDriverList.Call(h, uintptr(unsafe.Pointer(d)), compatDrivers, i, uintptr(unsafe.Pointer(&x)))
		if ok == 0 {
			if err != syscall.Errno(259) {
				note = "Windows върна непълен списък с локални пакети."
			}
			break
		}
		v := driverVersion{versionString(x.version), syscall.UTF16ToString(x.provider[:]), driverDate(x.date), syscall.UTF16ToString(x.description[:])}
		key := v.Version + "|" + v.Provider + "|" + v.Description
		if !seen[key] {
			seen[key] = true
			list = append(list, v)
		}
	}
	return current, list, prob, note, nil
}

func runDriverWizard(id string) int {
	// Restrict all DLL lookups in the elevated helper to the Windows system directory.
	setDirs := k32.NewProc("SetDefaultDllDirectories")
	if ok, _, _ := setDirs.Call(0x800); ok == 0 {
		return wizardError
	}
	h, d, e := liveUSBDriver(id)
	if e != nil {
		return wizardUnavailable
	}
	defer dropDEVs.Call(h)
	var dir [32768]uint16
	n, _, _ := sysDir.Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		return wizardError
	}
	mod := syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(dir[:n]), "newdev.dll"))
	wiz := mod.NewProc("DiShowUpdateDevice")
	if err := wiz.Find(); err != nil {
		return wizardError
	}
	var reboot uint32
	ok, _, e := wiz.Call(0, h, uintptr(unsafe.Pointer(d)), 0, uintptr(unsafe.Pointer(&reboot)))
	if ok != 0 {
		if reboot != 0 {
			return wizardRestart
		}
		return wizardUpdated
	}
	if e == syscall.Errno(1223) {
		return wizardCancelled
	}
	if e == syscall.Errno(5) {
		return wizardDenied
	}
	return wizardError
}

func launchDriverWizard(id string) (int, error) {
	if !usbDriverTarget(id) {
		return wizardUnavailable, nil
	}
	exe, e := os.Executable()
	if e != nil {
		return wizardError, e
	}
	args := "--driver-wizard " + base64.RawURLEncoding.EncodeToString([]byte(id))
	action, target, options := txt("runas"), txt(exe), txt(args)
	info := shellInfo{mask: 0x40, verb: ptr(action), file: ptr(target), param: ptr(options), show: 1}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, err := shellExec.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(action)
	runtime.KeepAlive(target)
	runtime.KeepAlive(options)
	if ok == 0 {
		if err == syscall.Errno(1223) {
			return wizardCancelled, nil
		}
		if err == syscall.Errno(5) {
			return wizardDenied, nil
		}
		return wizardError, err
	}
	if info.process == 0 {
		return wizardError, fmt.Errorf("Windows не върна сведения за помощника.")
	}
	defer syscall.CloseHandle(syscall.Handle(info.process))
	r, _, _ := wait.Call(info.process, 0xFFFFFFFF)
	if r != 0 {
		return wizardError, fmt.Errorf("Windows не върна резултат от помощника.")
	}
	var code uint32
	got, _, _ := exitCode.Call(info.process, uintptr(unsafe.Pointer(&code)))
	if got == 0 {
		return wizardError, fmt.Errorf("Не успях да прочета резултата от помощника.")
	}
	return int(code), nil
}
