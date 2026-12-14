package main

import (
	"fmt"
	"sort"
	"strings"
)

type device struct {
	id, name, class, maker, location, path, driver string
	problem                                        int
	known                                          bool
}

func usbDevice(id, class string) bool {
	id = strings.ToUpper(id)
	switch strings.ToUpper(class) {
	case "USB", "USBDEVICE", "USB4", "USBCONNECTORMANAGER":
		return true
	}
	for _, prefix := range []string{"USB\\", "USBSTOR\\", "HID\\VID_"} {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

func added(before, after []device) []device {
	seen := map[string]bool{}
	for _, d := range before {
		seen[strings.ToUpper(d.id)] = true
	}
	var entries []device
	for _, d := range after {
		key := strings.ToUpper(d.id)
		if key != "" && !seen[key] {
			entries = append(entries, d)
			seen[key] = true
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	return entries
}

func displayName(names ...string) string {
	for _, s := range names {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func issue(code int) string {
	switch code {
	case 10:
		return "устройството не стартира; пробвай друг порт или кабел"
	case 22:
		return "устройството е деактивирано в Device Manager"
	case 28:
		return "липсва драйвер; провери Windows Update или сайта на производителя"
	case 31:
		return "Windows не успя да зареди нужния драйвер"
	case 39:
		return "драйверът не може да се зареди"
	case 43:
		return "устройството съобщи проблем; пробвай друг порт, кабел или компютър"
	case 45:
		return "Windows съобщава, че устройството не е свързано"
	case 0:
		return "без отчетена грешка"
	default:
		return "виж кода в Device Manager"
	}
}
func deviceText(d device) string {
	name := d.name
	if name == "" {
		name = "Неизвестно USB устройство"
	}
	state := "статусът не е наличен"
	if d.known {
		if d.problem == 0 {
			state = issue(0)
		} else {
			state = fmt.Sprintf("код %d: %s", d.problem, issue(d.problem))
		}
	}
	var tags []string
	if d.class != "" {
		tags = append(tags, d.class)
	}
	if d.maker != "" {
		tags = append(tags, d.maker)
	}
	extra := ""
	if len(tags) > 0 {
		extra = " [" + strings.Join(tags, " · ") + "]"
	}
	if d.path != "" {
		extra += "\r\n     Вътрешен USB път: " + d.path
	} else if d.location != "" {
		extra += "\r\n     Местоположение в Windows: " + d.location
	}
	return "• " + name + " · " + state + extra
}

func report(list []device) string {
	if len(list) == 0 {
		return "Windows не върна разпознати USB устройства или контролери."
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if (a.known && a.problem != 0) != (b.known && b.problem != 0) {
			return a.known && a.problem != 0
		}
		return a.name < b.name
	})
	lines := []string{fmt.Sprintf("Открити записи: %d. Едно устройство може да има няколко компонента.", len(list)), ""}
	for _, d := range list {
		lines = append(lines, deviceText(d), "")
	}
	lines = append(lines, "Това са имената и статусите, които Windows разпознава. Липса на грешка не доказва, че всички физически портове работят.")
	return strings.Join(lines, "\r\n")
}

func portResult(list []device) string {
	if len(list) == 0 {
		return "Не е засечено ново устройство. Изчакай няколко секунди и провери пак. Пробвай със същото устройство и кабел на известен работещ порт. Самото зареждане не доказва, че портът предава данни."
	}
	lines := []string{"Windows засече следните нови записи:", ""}
	for _, d := range list {
		lines = append(lines, deviceText(d), "")
	}
	return strings.Join(lines, "\r\n")
}
