package main

import (
	"encoding/json"
	"strings"
	"unicode"
)

type smartOutput struct {
	Model    string `json:"model_name"`
	Serial   string `json:"serial_number"`
	Capacity struct {
		Bytes uint64 `json:"bytes"`
	} `json:"user_capacity"`
	Status struct {
		Passed *bool `json:"passed"`
	} `json:"smart_status"`
	Temperature struct {
		Current *uint64 `json:"current"`
	} `json:"temperature"`
	Hours struct {
		Total *uint64 `json:"hours"`
	} `json:"power_on_time"`
	Endurance struct {
		Used *uint64 `json:"current_percent"`
	} `json:"endurance_used"`
	NVMe struct {
		Temperature *uint64 `json:"temperature"`
		Used        *uint64 `json:"percentage_used"`
		Hours       *uint64 `json:"power_on_hours"`
		MediaErrors *uint64 `json:"media_errors"`
	} `json:"nvme_smart_health_information_log"`
	ATA struct {
		Table []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Raw  struct {
				Value *uint64 `json:"value"`
			} `json:"raw"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	Tool struct {
		Exit     int `json:"exit_status"`
		Messages []struct {
			Text string `json:"string"`
		} `json:"messages"`
	} `json:"smartctl"`
}

func modelKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, suffix := range []string{" scsi disk device", " ata device", " usb device", " sata disk device"} {
		s = strings.TrimSuffix(s, suffix)
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}
func knownSerial(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	return len(s) >= 4 && strings.Trim(s, "0") != "" && s != "unknown" && s != "none"
}
func (d *storageDevice) useSMART(b []byte, serial string) string {
	var o smartOutput
	if json.Unmarshal(b, &o) != nil {
		return "unavailable"
	}
	for _, m := range o.Tool.Messages {
		lower := strings.ToLower(m.Text)
		if strings.Contains(lower, "access is denied") || strings.Contains(lower, "administrator") || strings.Contains(lower, "permission denied") {
			return "permission"
		}
	}
	if o.Tool.Exit&3 != 0 {
		return "unavailable"
	}
	if modelKey(d.Name) == "" || modelKey(d.Name) != modelKey(o.Model) ||
		(d.Bytes != 0 && o.Capacity.Bytes != 0 && d.Bytes != o.Capacity.Bytes) ||
		(knownSerial(serial) && knownSerial(o.Serial) && !strings.EqualFold(strings.TrimSpace(serial), strings.TrimSpace(o.Serial))) {
		return "unavailable"
	}
	choose := func(a, b *uint64) *uint64 {
		if a != nil {
			return a
		}
		return b
	}
	reported := o.Status.Passed != nil
	if o.Status.Passed != nil {
		if !*o.Status.Passed {
			d.Health = "Unhealthy"
		} else if d.Health == "" || strings.EqualFold(d.Health, "Unknown") || d.Health == "3" {
			d.Health = "Healthy"
		}
	}
	t := choose(o.Temperature.Current, o.NVMe.Temperature)
	if t != nil && *t > 0 && *t <= 200 {
		d.Temperature = t
		reported = true
	}
	h := choose(o.Hours.Total, o.NVMe.Hours)
	if h != nil {
		d.Hours = h
		reported = true
	}
	used := choose(o.Endurance.Used, o.NVMe.Used)
	if d.Media != "HDD" && used != nil && *used <= 254 {
		d.Wear = used
		reported = true
	}
	d.MediaErrors = o.NVMe.MediaErrors
	if d.MediaErrors != nil {
		reported = true
	}
	for _, a := range o.ATA.Table {
		if a.Raw.Value == nil {
			continue
		}
		switch {
		case a.ID == 5 && (a.Name == "Reallocated_Sector_Ct" || a.Name == "Reallocated_Sector_Count"):
			d.Reallocated = a.Raw.Value
			reported = true
		case a.ID == 197 && a.Name == "Current_Pending_Sector":
			d.Pending = a.Raw.Value
			reported = true
		case a.ID == 198 && (a.Name == "Offline_Uncorrectable" || a.Name == "Offline_Uncorrectable_Sector_Ct"):
			d.OfflineUncorrectable = a.Raw.Value
			reported = true
		}
	}
	if !reported {
		return "unavailable"
	}
	d.Source = "smartctl"
	return "ok"
}
