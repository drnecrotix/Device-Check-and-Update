package main

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

type connectorRecord struct {
	Port    port
	Visible bool
	Others  []string
}

func hubKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, prefix := range []string{`\\?\`, `\\.\`, `\??\`} {
		s = strings.TrimPrefix(s, prefix)
	}
	return s
}
func connectorKey(hub string, n int) string { return fmt.Sprintf("%s:%d", hubKey(hub), n) }
func decodeConnector(b []byte) (visible, multiple, typeC bool, other string, number int, ok bool) {
	if len(b) < 18 {
		return
	}
	flags := binary.LittleEndian.Uint32(b[8:12])
	visible, multiple, typeC = flags&1 != 0, flags&4 != 0, flags&8 != 0
	number = int(binary.LittleEndian.Uint16(b[14:16]))
	if n := int(binary.LittleEndian.Uint32(b[4:8])); number > 0 && n >= 18 && n <= len(b) {
		chars := make([]uint16, 0, (n-16)/2)
		for i := 16; i+1 < n; i += 2 {
			c := binary.LittleEndian.Uint16(b[i : i+2])
			if c == 0 {
				break
			}
			chars = append(chars, c)
		}
		other = string(utf16.Decode(chars))
	}
	return visible, multiple, typeC, other, number, true
}

func portOrder(p port) int {
	if p.Code == 1 {
		return 80
	}
	if p.Code > 1 && p.Code < 9 {
		return 70
	}
	if p.Code == 9 || p.Code == 10 {
		return 60
	}
	if p.Code == 0 {
		return 30
	}
	return 20
}
func physicalPorts(records []connectorRecord) []port {
	group := map[string]string{}
	byKey := map[string]connectorRecord{}
	var keys []string
	for _, item := range records {
		if _, seen := group[item.Port.Key]; !seen && item.Port.Key != "" {
			group[item.Port.Key] = item.Port.Key
			byKey[item.Port.Key] = item
			keys = append(keys, item.Port.Key)
		}
	}
	var root func(string) string
	root = func(k string) string {
		for group[k] != k {
			group[k] = group[group[k]]
			k = group[k]
		}
		return k
	}
	for _, k := range keys {
		for _, o := range byKey[k].Others {
			if _, ok := group[o]; ok {
				one, two := root(k), root(o)
				if one > two {
					one, two = two, one
				}
				group[two] = one
			}
		}
	}
	type choice struct {
		face, best port
		isC        bool
	}
	output := map[string]*choice{}
	for _, k := range keys {
		r := root(k)
		c := output[r]
		if c == nil {
			c = &choice{}
			output[r] = c
		}
		item := byKey[k]
		if item.Visible && (c.face.Key == "" || item.Port.Key < c.face.Key) {
			c.face = item.Port
		}
		if c.best.Key == "" || portOrder(item.Port) > portOrder(c.best) {
			c.best = item.Port
		}
		c.isC = c.isC || item.Port.TypeC
	}
	var ports []port
	for key, c := range output {
		if c.face.Key == "" {
			continue
		}
		p := c.best
		p.Key, p.Number, p.Hub, p.Source, p.TypeC = key, c.face.Number, c.face.Hub, c.face.Source, c.isC
		ports = append(ports, p)
	}
	sort.SliceStable(ports, func(i, j int) bool {
		a, b := ports[i], ports[j]
		if a.Hub != b.Hub {
			return a.Hub < b.Hub
		}
		return a.Number < b.Number
	})
	return ports
}

var pciTail = regexp.MustCompile(`(?i)#pci\(([0-9a-f]{2})[0-9a-f]{2}\)$`)

func pciSlot(path string) string {
	s := strings.ToLower(path)
	m := pciTail.FindStringSubmatchIndex(s)
	if m == nil {
		return ""
	}
	return s[:m[0]] + "#pci(" + s[m[2]:m[3]] + ")"
}
func portSource(root bool, hubName string, controller device, list []device) string {
	if !root {
		return "USB хъб: " + hubName
	}
	slot := pciSlot(controller.path)
	if slot != "" {
		for _, d := range list {
			if strings.EqualFold(d.class, "Display") && d.name != "" && pciSlot(d.path) == slot {
				return "Общ PCI възел с видеокарта: " + d.name
			}
		}
	}
	if controller.name != "" {
		return "USB контролер: " + controller.name
	}
	return "Физическото място не е уточнено"
}
