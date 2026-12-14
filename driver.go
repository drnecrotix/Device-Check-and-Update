package main

import (
	"fmt"
	"regexp"
	"strings"
)

type driverVersion struct{ Version, Provider, Date, Description string }
type driverPanel struct {
	Device, Port, DeviceRef, Status, Message string
	Installed                                driverVersion
	Candidates                               []driverVersion
	CanUpdate, NeedsRestart                  bool
}

const (
	wizardUpdated     = 0
	wizardCancelled   = 2
	wizardUnavailable = 3
	wizardDenied      = 4
	wizardError       = 5
	wizardRestart     = 32
)

var validInstance = regexp.MustCompile(`(?i)^(USB\\VID_[0-9A-F]{4}&PID_[0-9A-F]{4}|USBSTOR\\|HID\\VID_[0-9A-F]{4}&PID_[0-9A-F]{4})`)

func usbDriverTarget(id string) bool {
	if len(id) > 360 || !validInstance.MatchString(id) {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("\\&._-{}# +", r)) {
			return false
		}
	}
	return true
}
func versionString(v uint64) string {
	return fmt.Sprintf("%d.%d.%d.%d", uint16(v>>48), uint16(v>>32), uint16(v>>16), uint16(v))
}
func driverOutcome(code int) (string, string, bool) {
	switch code {
	case wizardUpdated:
		return "Обновяването приключи", "Помощникът на Windows потвърди успех. Проверена е текущата версия, ако устройството още отговаря.", false
	case wizardRestart:
		return "Необходим е рестарт", "Windows потвърди обновяването, но е нужен рестарт. Програмата няма да рестартира компютъра.", true
	case wizardCancelled:
		return "Отказано", "Не е потвърдено обновяване.", false
	case wizardUnavailable:
		return "Устройството не е достъпно", "Свържи същото USB устройство отново.", false
	case wizardDenied:
		return "Няма администраторски достъп", "Windows не разреши действието.", false
	default:
		return "Няма потвърдено обновяване", "Windows не потвърди успешна инсталация. Сравни версията или отвори Windows Update.", false
	}
}
func inspectDriverPanel(p port, demo bool) (driverPanel, error) {
	base := driverPanel{Device: p.Device, Port: fmt.Sprintf("Порт %d", p.Number), DeviceRef: portRef(p.DriverInstance), CanUpdate: true}
	if demo {
		base.Installed = driverVersion{"10.0.10.1", "Microsoft", "2026-01-11", "Примерен драйвер"}
		base.Candidates = []driverVersion{base.Installed, {"10.0.11.0", "Microsoft", "2026-02-13", "Друг примерен локален пакет"}}
		base.Status = "Инсталиран · демо"
		return base, nil
	}
	current, candidates, problem, note, e := queryDrivers(p.DriverInstance)
	if e != nil {
		return base, e
	}
	base.Installed, base.Candidates, base.Message = current, candidates, note
	switch {
	case problem == 14:
		base.Status = "Необходим е рестарт"
		base.NeedsRestart = true
	case problem == 28:
		base.Status = "Няма инсталиран драйвер"
	case problem > 0:
		base.Status = fmt.Sprintf("Проблем в Windows (код %d)", problem)
	case current.Version != "":
		base.Status = "Инсталиран"
	default:
		base.Status = "Инсталираната версия не е достъпна"
	}
	return base, nil
}
