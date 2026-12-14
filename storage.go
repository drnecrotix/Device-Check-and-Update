package main

import (
	"strings"
	"time"
)

type storageDevice struct {
	Number                                                                        uint32
	Name, Media, Bus, Health, Operational                                         string
	Bytes                                                                         uint64
	Removable                                                                     bool
	Letters                                                                       []string
	Temperature, TemperatureLimit, Wear, Hours, ReadUncorrected, WriteUncorrected *uint64
	Reallocated, Pending, OfflineUncorrectable, MediaErrors                       *uint64
	Level, Kind, Summary, Source                                                  string
	DirectResult                                                                  string
}
type storageReport struct {
	Disks     []storageDevice
	CheckedAt time.Time
	Truncated bool
	Notice    string
}

func (r *storageReport) prepare() {
	r.CheckedAt = time.Now().UTC()
	if r.Disks == nil {
		r.Disks = []storageDevice{}
	}
	for i := range r.Disks {
		r.Disks[i].prepare()
	}
}

func (d *storageDevice) prepare() {
	if strings.TrimSpace(d.Name) == "" {
		d.Name = "Диск"
	}
	for raw, label := range map[string]string{"7": "USB", "17": "NVMe", "11": "SATA", "10": "SAS", "8": "RAID", "3": "ATA", "0": ""} {
		if d.Bus == raw {
			d.Bus = label
			break
		}
	}
	d.Kind = "Диск"
	if d.Media == "SSD" || d.Media == "HDD" {
		d.Kind = d.Media
	}
	if strings.EqualFold(d.Bus, "USB") && d.Kind == "Диск" {
		if d.Removable {
			d.Kind = "USB · сменяем носител"
		} else {
			d.Kind = "USB носител"
		}
	}
	if d.Temperature != nil && (*d.Temperature == 0 || *d.Temperature > 200) {
		d.Temperature = nil
	}
	if d.TemperatureLimit != nil && (*d.TemperatureLimit == 0 || *d.TemperatureLimit > 200) {
		d.TemperatureLimit = nil
	}
	if d.Media == "HDD" || d.Wear != nil && *d.Wear == 255 {
		d.Wear = nil
	}
	positive := func(p *uint64) bool { return p != nil && *p > 0 }
	hasTelemetry := d.Temperature != nil || d.Wear != nil || d.Hours != nil || d.ReadUncorrected != nil || d.WriteUncorrected != nil || d.Reallocated != nil || d.Pending != nil || d.OfflineUncorrectable != nil || d.MediaErrors != nil || d.Source == "smartctl"
	// USB adapters can return zero-filled counters instead of usable telemetry.
	// Do not turn an otherwise empty report into a clean bill of health.
	if strings.EqualFold(d.Bus, "USB") && d.Source != "smartctl" && d.Temperature == nil && !positive(d.Hours) &&
		!positive(d.ReadUncorrected) && !positive(d.WriteUncorrected) &&
		!(d.Media == "SSD" && d.Wear != nil) && !positive(d.Wear) {
		d.Hours, d.ReadUncorrected, d.WriteUncorrected, d.Wear = nil, nil, nil, nil
		hasTelemetry = false
	}
	if d.Source == "" && hasTelemetry {
		d.Source = "Windows"
	}
	switch {
	case strings.EqualFold(d.Health, "Unhealthy") || d.Health == "2":
		d.Level, d.Summary = "bad", "Диагностиката отчита проблем. Архивирай важните файлове."
	case d.Wear != nil && *d.Wear >= 100:
		d.Level, d.Summary = "bad", "Достигнат е отчетеният лимит на износване. Архивирай данните и планирай смяна."
	case positive(d.Pending) || positive(d.OfflineUncorrectable) || positive(d.MediaErrors):
		d.Level, d.Summary = "warn", "SMART отчита нестабилни или некоригируеми сектори или грешки на носителя. Архивирай важните файлове."
	case positive(d.Reallocated):
		d.Level, d.Summary = "warn", "SMART отчита пренасочени сектори. Архивирай данните и следи дали броят расте."
	case positive(d.ReadUncorrected) || positive(d.WriteUncorrected):
		d.Level, d.Summary = "warn", "Отчетени са некоригирани грешки. Направи архив и провери с инструмента на производителя."
	case strings.EqualFold(d.Health, "Warning") || d.Health == "1":
		d.Level, d.Summary = "warn", "Windows отчита предупреждение. Направи архив и прегледай диска."
	case d.Temperature != nil && d.TemperatureLimit != nil && *d.Temperature >= *d.TemperatureLimit:
		d.Level, d.Summary = "warn", "Температурата е достигнала отчетения лимит. Провери охлаждането."
	case d.Wear != nil && *d.Wear >= 90:
		d.Level, d.Summary = "warn", "Отчетено е високо износване. Поддържай актуален архив."
	case !hasTelemetry && d.DirectResult == "permission":
		d.Level, d.Summary = "unknown", "Windows отказа пряк SMART достъп. Затвори програмата, стартирай .exe с „Run as administrator“ и провери отново."
	case !hasTelemetry && d.DirectResult == "timeout":
		d.Level, d.Summary = "unknown", "Носителят не отговори навреме. Опитай нова проверка."
	case !hasTelemetry:
		d.Level, d.Summary = "unknown", "Не са получени SMART показатели за този носител. Остатъчният живот не може да се оцени."
	case strings.EqualFold(d.Health, "Healthy") || d.Health == "0":
		d.Level, d.Summary = "ok", "Няма предупреждение в наличните данни. Това не гарантира, че носителят няма да се повреди."
	default:
		d.Level, d.Summary = "unknown", "Има отделни измервания, но Windows не предостави обща оценка."
	}
}

func sampleStorageReport() storageReport {
	ptr := func(x uint64) *uint64 { return &x }
	r := storageReport{Disks: []storageDevice{
		{Number: 0, Name: "Примерен NVMe SSD", Bytes: 1000000000000, Media: "SSD", Bus: "NVMe", Health: "Healthy", Letters: []string{"C:"}, Temperature: ptr(39), TemperatureLimit: ptr(75), Wear: ptr(12), Hours: ptr(4241), ReadUncorrected: ptr(0), WriteUncorrected: ptr(0)},
		{Number: 1, Name: "Примерен SATA HDD", Bytes: 2000000000000, Media: "HDD", Bus: "SATA", Health: "Warning", Letters: []string{"D:"}, Temperature: ptr(31), Hours: ptr(17300), ReadUncorrected: ptr(2), WriteUncorrected: ptr(0)},
		{Number: 2, Name: "Примерна USB флашка", Bytes: 64000000000, Bus: "USB", Removable: true, Health: "Healthy", Letters: []string{"E:"}},
	}}
	r.prepare()
	return r
}
