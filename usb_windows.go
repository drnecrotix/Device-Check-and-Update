package main

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	setup       = syscall.NewLazyDLL("setupapi.dll")
	cfg         = syscall.NewLazyDLL("cfgmgr32.dll")
	getDEVs     = setup.NewProc("SetupDiGetClassDevsW")
	enumDEV     = setup.NewProc("SetupDiEnumDeviceInfo")
	getReg      = setup.NewProc("SetupDiGetDeviceRegistryPropertyW")
	getProp     = setup.NewProc("SetupDiGetDevicePropertyW")
	getParent   = cfg.NewProc("CM_Get_Parent")
	getParentID = cfg.NewProc("CM_Get_Device_IDW")
	getID       = setup.NewProc("SetupDiGetDeviceInstanceIdW")
	dropDEVs    = setup.NewProc("SetupDiDestroyDeviceInfoList")
	getStatus   = cfg.NewProc("CM_Get_DevNode_Status")
)

type devInfo struct {
	Size     uint32
	Class    [16]byte
	DevInst  uint32
	Reserved uintptr
}

func property(h uintptr, d *devInfo, p uintptr) string {
	var typ, needed uint32
	b := make([]uint16, 1024)
	ok, _, _ := getReg.Call(h, uintptr(unsafe.Pointer(d)), p, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*2), uintptr(unsafe.Pointer(&needed)))
	if ok == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(b))
}

type propertyKey struct {
	id  syscall.GUID
	pid uint32
}

var busNameKey = propertyKey{syscall.GUID{Data1: 0x540b947e, Data2: 0x8b40, Data3: 0x45bc, Data4: [8]byte{0xa8, 0xa2, 0x6a, 0x0b, 0x89, 0x4c, 0xbd, 0xa2}}, 4}

func busName(h uintptr, d *devInfo) string {
	var typ, needed uint32
	var b [512]uint16
	ok, _, _ := getProp.Call(h, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&busNameKey)), uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*2), uintptr(unsafe.Pointer(&needed)), 0)
	if ok == 0 || typ != 0x12 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(b[:]))
}
func hasUSBParent(node uint32) bool {
	for i := 0; i < 24; i++ {
		var parent uint32
		ret, _, _ := getParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(node), 0)
		if ret != 0 || parent == node {
			return false
		}
		var id [512]uint16
		ret, _, _ = getParentID.Call(uintptr(parent), uintptr(unsafe.Pointer(&id[0])), uintptr(len(id)), 0)
		if ret == 0 && strings.HasPrefix(strings.ToUpper(syscall.UTF16ToString(id[:])), "USB\\") {
			return true
		}
		node = parent
	}
	return false
}
func snapshot() ([]device, error) {
	h, _, e := getDEVs.Call(0, 0, 0, 6)
	if h == ^uintptr(0) {
		return nil, fmt.Errorf("Windows не отвори списъка: %v", e)
	}
	defer dropDEVs.Call(h)
	var data []device
	for index := uintptr(0); ; index++ {
		var d devInfo
		d.Size = uint32(unsafe.Sizeof(d))
		ok, _, err := enumDEV.Call(h, index, uintptr(unsafe.Pointer(&d)))
		if ok == 0 {
			if errors.Is(err, syscall.Errno(259)) {
				break
			}
			return nil, fmt.Errorf("непълен списък от Windows: %v", err)
		}
		var idBuffer [512]uint16
		ok, _, _ = getID.Call(h, uintptr(unsafe.Pointer(&d)), uintptr(unsafe.Pointer(&idBuffer[0])), uintptr(len(idBuffer)), 0)
		if ok == 0 {
			continue
		}
		id := syscall.UTF16ToString(idBuffer[:])
		class := property(h, &d, 7)
		if !usbDevice(id, class) && !strings.EqualFold(class, "Display") {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(id), "HID\\") && !hasUSBParent(d.DevInst) {
			continue
		}
		name := displayName(property(h, &d, 12), busName(h, &d), property(h, &d, 0))
		manufacturer := property(h, &d, 11)
		location := property(h, &d, 13)
		path := property(h, &d, 35)
		var flags, problem uint32
		ret, _, _ := getStatus.Call(uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&problem)), uintptr(d.DevInst), 0)
		data = append(data, device{id: id, driver: property(h, &d, 9), name: name, class: class, maker: manufacturer, location: location, path: path, known: ret == 0, problem: int(problem)})
	}
	return data, nil
}
