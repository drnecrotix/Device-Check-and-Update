package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStorageHealthDistinguishesReadings(t *testing.T) {
	r := sampleStorageReport()
	if r.Disks[0].Level != "ok" || r.Disks[1].Level != "warn" || r.Disks[2].Level != "unknown" {
		t.Fatalf("unexpected demo states: %+v", r.Disks)
	}
	if r.Disks[2].Wear != nil || r.Disks[2].Temperature != nil {
		t.Fatal("missing USB data was invented")
	}
	var d storageDevice
	if err := json.Unmarshal([]byte(`{"Health":"Healthy","Wear":0,"Temperature":0,"Hours":0,"ReadUncorrected":0,"Media":"SSD","Bus":"17"}`), &d); err != nil {
		t.Fatal(err)
	}
	d.prepare()
	if d.Wear == nil || *d.Wear != 0 || d.Hours == nil || d.ReadUncorrected == nil || d.Temperature != nil || d.Kind != "SSD" || d.Bus != "NVMe" {
		t.Fatalf("invalid normalization: %+v", d)
	}
	for _, tt := range []struct{ raw, expected string }{
		{`{"Health":"Healthy","Wear":100}`, "bad"},
		{`{"Health":"Unhealthy"}`, "bad"},
		{`{"Health":"Warning","Hours":0}`, "warn"},
		{`{"Health":"Healthy","Wear":95}`, "warn"},
		{`{"Health":"Healthy","ReadUncorrected":2}`, "warn"},
		{`{"Health":"Healthy","Temperature":71,"TemperatureLimit":70}`, "warn"},
		{`{"Health":"Healthy","Media":"HDD","Wear":100}`, "unknown"},
		{`{"Health":"Healthy","Wear":255}`, "unknown"},
		{`{"Health":"Unknown","Temperature":35}`, "unknown"},
		{`{"Health":"Healthy","Bus":"USB","Temperature":0,"Hours":0,"ReadUncorrected":0,"WriteUncorrected":0}`, "unknown"},
	} {
		var d storageDevice
		if e := json.Unmarshal([]byte(tt.raw), &d); e != nil {
			t.Fatal(e)
		}
		d.prepare()
		if d.Level != tt.expected {
			t.Errorf("%s: got %s want %s", tt.raw, d.Level, tt.expected)
		}
	}
}

func TestStorageHealthRoute(t *testing.T) {
	a := &app{demo: true, token: "test-token", host: "localhost"}
	call := func(method, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost/api/storage-health", nil)
		r.Header.Set("X-USB-Token", token)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	if w := call(http.MethodGet, ""); w.Code != 403 {
		t.Fatalf("unauthorized: %d", w.Code)
	}
	if w := call(http.MethodPost, "test-token"); w.Code != 405 {
		t.Fatalf("POST: %d", w.Code)
	}
	w := call(http.MethodGet, "test-token")
	var report storageReport
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || len(report.Disks) != 3 || report.CheckedAt.IsZero() {
		t.Fatalf("unexpected response: %s", w.Body)
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "application/json") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected headers: %v", w.Header())
	}
}
