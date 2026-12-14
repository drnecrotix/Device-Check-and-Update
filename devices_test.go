package main

import (
	"strings"
	"testing"
)

func TestCandidates(t *testing.T) {
	for _, d := range []device{{id: `USB\VID_0001&PID_0002\X`}, {id: `USBSTOR\A`}, {id: `HID\VID_0001`}, {id: `PCI\VEN_FFFF`, class: "USB"}, {id: `PCI\VEN_FFFF`, class: "USB4"}} {
		if !usbDevice(d.id, d.class) {
			t.Errorf("USB not found: %+v", d)
		}
	}
	if usbDevice(`PCI\VEN_FFFF`, "Display") || usbDevice(`HID\ROOT`, "HIDClass") {
		t.Fatal("unrelated device included")
	}
}
func TestDiffNames(t *testing.T) {
	before := []device{{id: "USB\\ONE", name: "Клавиатура"}}
	after := []device{{id: "usb\\one", name: "Клавиатура"}, {id: "USB\\TWO", name: "Sony Camera", class: "Camera", path: "USBROOT(0)#USB(3)", problem: 43, known: true}, {id: "USB\\TWO", name: "Duplicate"}}
	found := added(before, after)
	if len(found) != 1 || found[0].name != "Sony Camera" {
		t.Fatal(found)
	}
	out := portResult(found)
	for _, s := range []string{"Sony Camera", "код 43", "USB(3)"} {
		if !strings.Contains(out, s) {
			t.Fatal(out)
		}
	}
	if !strings.Contains(portResult(nil), "Не е засечено") {
		t.Fatal("missing negative status")
	}
}
func TestUnknownStatusAndPrivacy(t *testing.T) {
	d := device{id: "USB\\SERIAL123", name: "", known: false}
	out := deviceText(d)
	if !strings.Contains(out, "Неизвестно") || !strings.Contains(out, "статусът не е наличен") || strings.Contains(out, "SERIAL123") {
		t.Fatal(out)
	}
}
func TestProblemsFirst(t *testing.T) {
	out := report([]device{{name: "A good", known: true}, {name: "Z problem", known: true, problem: 28}})
	if !(strings.Index(out, "Z problem") < strings.Index(out, "A good")) {
		t.Fatal(out)
	}
}

func TestDisplayName(t *testing.T) {
	if displayName(" ", "Seller USB Camera ", "USB Composite Device") != "Seller USB Camera" || displayName("User-friendly name", "Other") != "User-friendly name" {
		t.Fatal("incorrect fallbacks")
	}
}
