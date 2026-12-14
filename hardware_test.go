package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHardwareOverviewReadOnlyAndPrivate(t *testing.T) {
	a := &app{token: "expected", host: "127.0.0.1:8080", demo: true}
	req := func(method, token, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+a.host+"/api/hardware", nil)
		r.Header.Set("X-USB-Token", token)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	if w := req(http.MethodGet, "wrong", ""); w.Code != 403 {
		t.Fatalf("missing authorization: %d", w.Code)
	}
	if w := req(http.MethodGet, "expected", "https://example.test"); w.Code != 403 {
		t.Fatalf("wrong origin: %d", w.Code)
	}
	if w := req(http.MethodPost, "expected", ""); w.Code != 405 {
		t.Fatalf("hardware is not read-only: %d", w.Code)
	}
	w := req(http.MethodGet, "expected", "")
	var r systemOverview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Memory != 16<<30 || len(r.Disk) != 2 || len(r.CPU) != 1 || !strings.Contains(r.OS, "демо") {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "Serial") || strings.Contains(w.Body.String(), "UUID") {
		t.Fatal("unneeded hardware identifiers")
	}
}
