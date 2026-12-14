package main

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestPhysicalPortsOnly(t *testing.T) {
	a := port{Key: "a", Hub: "1 · Root", Number: 2, Code: 0, Source: "USB контролер: AMD"}
	b := port{Key: "b", Hub: "2 · Root", Number: 4, Code: 1, Device: "Flash", TypeC: true}
	c := port{Key: "c", Hub: "3 · Root", Number: 1, Code: 1, Device: "Internal Bluetooth"}
	in := []connectorRecord{{Port: a, Visible: true, Others: []string{"b"}}, {Port: b, Visible: true, Others: []string{"a"}}, {Port: c, Visible: false}}
	p := physicalPorts(in)
	if len(p) != 1 || p[0].Device != "Flash" || p[0].Number != 2 || p[0].Source != "USB контролер: AMD" || !p[0].TypeC || p[0].Key != "a" {
		t.Fatal(p)
	}
	in[0].Port.Code = 1
	in[0].Port.Device = "Alternate"
	in[1].Port.Code = 0
	if q := physicalPorts(in); q[0].Key != "a" || q[0].Device != "Alternate" {
		t.Fatal(q)
	}
}
func TestDecodeConnector(t *testing.T) {
	b := make([]byte, 24)
	binary.LittleEndian.PutUint32(b[4:8], 24)
	binary.LittleEndian.PutUint32(b[8:12], 13)
	binary.LittleEndian.PutUint16(b[14:16], 2)
	binary.LittleEndian.PutUint16(b[16:18], 'A')
	yes, many, c, other, n, ok := decodeConnector(b)
	if !yes || !many || !c || other != "A" || n != 2 || !ok {
		t.Fatal(yes, many, c, other, n, ok)
	}
	if _, _, _, _, _, valid := decodeConnector(b[:12]); valid {
		t.Fatal("truncated response accepted")
	}
	if hubKey(`\\?\USB`) != "usb" || hubKey(`\??\USB`) != "usb" {
		t.Fatal("path prefix")
	}
}
func TestPortSource(t *testing.T) {
	control := device{name: "USB controller", path: "PCIROOT(0)#PCI(0100)#PCI(0002)"}
	display := device{name: "RTX", class: "Display", path: "PCIROOT(0)#PCI(0100)#PCI(0000)"}
	unrelated := device{name: "Other GPU", class: "Display", path: "PCIROOT(0)#PCI(0200)#PCI(0000)"}
	if x := portSource(true, "Hub", control, []device{unrelated, display}); !strings.Contains(x, "RTX") {
		t.Fatal(x)
	}
	if x := portSource(true, "Hub", control, []device{unrelated}); !strings.Contains(x, "USB controller") || strings.Contains(x, "Other GPU") {
		t.Fatal(x)
	}
	if x := portSource(false, "External Hub", control, nil); x != "USB хъб: External Hub" {
		t.Fatal(x)
	}
}
