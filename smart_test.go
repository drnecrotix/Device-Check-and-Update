package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDirectSMARTFromFourSATAExamples(t *testing.T) {
	cases := []struct{ name, media, fixture, want string }{
		{"ST2000DM006-2DM164", "HDD", `"smart_status":{"passed":true},"temperature":{"current":31},"power_on_time":{"hours":23400},"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","raw":{"value":0}},{"id":197,"name":"Current_Pending_Sector","raw":{"value":2}}]}`, "warn"},
		{"XPG SX950U", "SSD", `"smart_status":{"passed":true},"power_on_time":{"hours":2400},"ata_smart_attributes":{"table":[]}`, "ok"},
		{"Samsung SSD 870 QVO 2TB", "SSD", `"smart_status":{"passed":true},"endurance_used":{"current_percent":18},"temperature":{"current":35}`, "ok"},
		{"TOSHIBA MQ01ABD100", "HDD", `"smart_status":{"passed":false},"temperature":{"current":28},"smartctl":{"exit_status":8}`, "bad"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := storageDevice{Name: c.name + " ATA Device", Media: c.media, Bytes: 2000000000000, Health: "Healthy"}
			j := `{"model_name":"` + c.name + `","serial_number":"fixture123","user_capacity":{"bytes":2000000000000},` + c.fixture + `}`
			if r := d.useSMART([]byte(j), "fixture123"); r != "ok" {
				t.Fatalf("got %s", r)
			}
			d.prepare()
			if d.Source != "smartctl" || d.Level != c.want {
				t.Fatalf("got source=%s state=%s", d.Source, d.Level)
			}
			if c.name == "XPG SX950U" && d.Wear != nil {
				t.Fatal("synthesized SSD endurance")
			}
			if c.name == "Samsung SSD 870 QVO 2TB" && (d.Wear == nil || *d.Wear != 18) {
				t.Fatal("missing SSD endurance")
			}
			if b, _ := json.Marshal(d); strings.Contains(string(b), "fixture123") {
				t.Fatal("leaked serial")
			}
		})
	}
}
func TestDirectSMARTMismatchAndAccessDenied(t *testing.T) {
	d := storageDevice{Name: "Disk A", Bytes: 200, Health: "Healthy"}
	for _, j := range []string{
		`{"model_name":"Disk B","smart_status":{"passed":false}}`,
		`{"model_name":"Disk A","user_capacity":{"bytes":201},"smart_status":{"passed":false}}`,
		`{"model_name":"Disk A","serial_number":"def456","smart_status":{"passed":false}}`,
	} {
		if got := d.useSMART([]byte(j), "abc123"); got != "unavailable" {
			t.Fatalf("accepted mismatch %s", j)
		}
	}
	got := d.useSMART([]byte(`{"smartctl":{"exit_status":2,"messages":[{"string":"Open device failed: Access is denied"}]}}`), "")
	if got != "permission" {
		t.Fatalf("permission status: %s", got)
	}
	d.DirectResult = got
	d.prepare()
	if !strings.Contains(d.Summary, "Run as administrator") {
		t.Fatal(d.Summary)
	}
}
