package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWindowsUpdateReviewRoutes(t *testing.T) {
	a := &app{host: "127.0.0.1:8080", token: "test", demo: true, catalog: demoCatalog()}
	a.catalog.ScanRef = "current"
	interactive := a.catalog.Available[3]
	firmware := a.catalog.Available[4]
	call := func(path, id, scan, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "http://"+a.host+"/api/catalog-review-"+path, strings.NewReader(`{"ScanRef":"`+scan+`","UpdateID":"`+id+`"}`))
		r.Header.Set("X-USB-Token", token)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct {
		path, id, scan, token string
		want                  int
	}{
		{"open", interactive.ID, "current", "wrong", 403},
		{"open", interactive.ID, "stale", "test", 409},
		{"open", firmware.ID, "current", "test", 409},
		{"open", a.catalog.Available[0].ID, "current", "test", 409},
		{"check", interactive.ID, "current", "test", 409},
	} {
		if w := call(tc.path, tc.id, tc.scan, tc.token); w.Code != tc.want {
			t.Fatalf("%+v => %d (%s)", tc, w.Code, w.Body.String())
		}
	}
	if w := call("open", interactive.ID, "current", "test"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	u := a.catalog.reviewItem("current", interactive.ID)
	if !u.ReviewOpened || u.reviewAt.IsZero() {
		t.Fatal("missing review state")
	}
	opened := u.reviewAt
	if w := call("open", interactive.ID, "current", "test"); w.Code != 200 || !u.reviewAt.Equal(opened) {
		t.Fatal("reopening reset review start")
	}
	r := httptest.NewRequest(http.MethodPost, "http://"+a.host+"/api/catalog-inventory", strings.NewReader("{}"))
	r.Header.Set("X-USB-Token", "test")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 200 || a.catalog.ScanRef != "current" || !a.catalog.Available[3].ReviewOpened {
		t.Fatal("reading installed drivers lost the update selection")
	}
	w = call("check", interactive.ID, "current", "test")
	var c driverCatalog
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &c) != nil || c.Available[3].Status != "Непотвърден резултат" {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := pickUpdatePlan(a.catalog, "current", "one", interactive.ID); err == nil {
		t.Fatal("interactive driver bypassed restrictions")
	}
	plan, err := pickUpdatePlan(a.catalog, "current", "all", "")
	if err != nil || len(plan) != 2 {
		t.Fatal(plan, err)
	}
	markCatalog(&a.catalog, []updatePlanItem{{interactive.ID, interactive.Revision}}, []updateResult{{ID: interactive.ID, Revision: interactive.Revision + 1, Code: 2}}, "Непотвърден резултат")
	if u.Status != "Непотвърден резултат" {
		t.Fatal("accepted wrong revision")
	}
	markCatalog(&a.catalog, []updatePlanItem{{interactive.ID, interactive.Revision}}, []updateResult{{ID: interactive.ID, Revision: interactive.Revision, Code: 2}}, "")
	if u.Status != "Инсталирана" || a.catalog.reviewItem("current", interactive.ID) != nil {
		t.Fatal("did not confirm exact result")
	}
}
