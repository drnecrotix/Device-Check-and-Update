package main

import (
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativePortBuffer(t *testing.T) {
	b := make([]byte, 35)
	binary.LittleEndian.PutUint16(b[12:], 0x1234)
	binary.LittleEndian.PutUint16(b[14:], 0xabcd)
	binary.LittleEndian.PutUint32(b[31:], 4)
	c, v, p := decodePort(b)
	if c != 4 || v != 0x1234 || p != 0xabcd {
		t.Fatal(c, v, p)
	}
	if k, _, _ := decodePort(b[:34]); k != -1 {
		t.Fatal("truncated buffer accepted")
	}
}
func TestHealthSeparation(t *testing.T) {
	for c, expected := range map[int]string{0: "idle", 1: "good", 2: "bad", 4: "bad", 7: "bad", 8: "bad", 9: "warn", 10: "warn", -1: "warn"} {
		if tone, _, _ := health(port{Code: c}); tone != expected {
			t.Fatal(c, tone)
		}
	}
	if tone, _, _ := health(port{Code: 1, Problem: 43}); tone != "bad" {
		t.Fatal(tone)
	}
}
func TestFlashReadSample(t *testing.T) {
	d := t.TempDir()
	name := filepath.Join(d, "visible.txt")
	if e := os.WriteFile(name, []byte("flash"), 0600); e != nil {
		t.Fatal(e)
	}
	outside := filepath.Join(t.TempDir(), "private")
	os.WriteFile(outside, []byte("must not follow"), 0600)
	os.Symlink(outside, filepath.Join(d, "skip"))
	r, e := testFlash(d, func(os.FileInfo) bool { return true })
	if e != nil || r.Files != 1 || r.Bytes != 5 || r.Errors != 0 {
		t.Fatal(r, e)
	}
	b, e := os.ReadFile(name)
	if e != nil || string(b) != "flash" {
		t.Fatal("file modified")
	}
}
func TestFlashEmpty(t *testing.T) {
	r, e := testFlash(t.TempDir(), func(os.FileInfo) bool { return true })
	if e != nil || r.Files != 0 || r.Bytes != 0 {
		t.Fatal(r, e)
	}
}
func TestLocalWorkflowAndAuth(t *testing.T) {
	a := &app{token: "expected", host: "127.0.0.1:1234", demo: true, tested: map[string]string{}}
	f, e := os.CreateTemp(t.TempDir(), "report*.jsonl")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	a.logfile = f
	a.logpath = f.Name()
	call := func(method, end, origin, key, body string) *httptest.ResponseRecorder {
		q := httptest.NewRequest(method, "http://127.0.0.1:1234/api/"+end, strings.NewReader(body))
		if origin != "" {
			q.Header.Set("Origin", origin)
		}
		q.Header.Set("X-USB-Token", key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, q)
		return w
	}
	if call("GET", "status", "", "wrong", "").Code != 403 {
		t.Fatal("auth missing")
	}
	if call("POST", "rescan", "https://example.com", "expected", "{}").Code != 403 {
		t.Fatal("origin accepted")
	}
	if call("GET", "rescan", "", "expected", "").Code != 405 {
		t.Fatal("GET could trigger repair")
	}
	call("GET", "status", "", "expected", "")
	if got := call("POST", "baseline", "", "expected", `{"Index":1}`); got.Code != 200 || !strings.Contains(got.Body.String(), "Началното") {
		t.Fatal(got.Body.String())
	}
	got := call("POST", "test", "", "expected", "{}")
	var s screen
	if e = json.Unmarshal(got.Body.Bytes(), &s); e != nil || s.Rows[1].Device != "Kingston USB Flash Drive" || s.Rows[1].Test != "Работи при тест" {
		t.Fatal(s, e)
	}
	log := call("GET", "log", "", "expected", "").Body.String()
	if !strings.Contains(log, "Работи при тест") || strings.Contains(log, `"Key":`) {
		t.Fatal(log)
	}
}

func TestPrefsRoundTrip(t *testing.T) {
	ref := portRef("Private-device#INSTANCE")
	if ref == "" || strings.Contains(ref, "INSTANCE") || ref != portRef("private-device#instance") {
		t.Fatal(ref)
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	if e := savePrefs(path, prefs{Auto: 15, Aliases: map[string]string{ref: "Преден ляв"}}); e != nil {
		t.Fatal(e)
	}
	if e := savePrefs(path, prefs{Auto: 30, Aliases: map[string]string{ref: "Заден десен"}}); e != nil {
		t.Fatal(e)
	}
	p := loadPrefs(path)
	if p.Auto != 30 || p.Aliases[ref] != "Заден десен" {
		t.Fatal(p)
	}
	if _, e := aliasText("fake\nname"); e == nil {
		t.Fatal("invalid label accepted")
	}
	if validAuto(1) {
		t.Fatal("interval accepted")
	}
}
func TestDeepFlashAndSpeed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.bin")
	original := make([]byte, 600*1024)
	if e := os.WriteFile(path, original, 0600); e != nil {
		t.Fatal(e)
	}
	check := func(os.FileInfo) bool { return true }
	quick, e := testFlash(dir, check)
	if e != nil || quick.Bytes != 64*1024 || len(quick.Points) != 1 {
		t.Fatal(quick, e)
	}
	var progress []flashProgress
	deep, e := testFlashExtended(dir, check, true, func(p flashProgress) { progress = append(progress, p) })
	if e != nil || deep.Bytes != len(original) || len(deep.Points) != 1 || len(progress) < 3 {
		t.Fatal(deep, e, progress)
	}
	if progress[len(progress)-1].Bytes != deep.Bytes {
		t.Fatal(progress)
	}
	now, e := os.ReadFile(path)
	if e != nil || len(now) != len(original) {
		t.Fatal("changed original")
	}
}
func TestSeparateTransientStates(t *testing.T) {
	_, one, _ := health(port{Code: 9})
	_, two, _ := health(port{Code: 10})
	if one == two || !strings.Contains(one, "Разпознава") || !strings.Contains(two, "Нулира") {
		t.Fatal(one, two)
	}
	if linkSpeed(2, 4, true) != "SuperSpeedPlus или по-бърза" || !strings.Contains(linkSpeed(2, 0, false), "не е потвърден") {
		t.Fatal("wrong speed")
	}
}

func TestThemeAndAuthenticatedExit(t *testing.T) {
	a := &app{token: "expected", host: "127.0.0.1:1234", demo: true, tested: map[string]string{}, prefs: prefs{Auto: 15}}
	a.settingsPath = filepath.Join(t.TempDir(), "settings.json")
	requested := false
	a.stop = func() { requested = true }
	call := func(method, end, key, body string) *httptest.ResponseRecorder {
		q := httptest.NewRequest(method, "http://127.0.0.1:1234/api/"+end, strings.NewReader(body))
		q.Header.Set("X-USB-Token", key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, q)
		return w
	}
	if w := call("POST", "theme", "expected", `{"Theme":"dark"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"Theme":"dark"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if p := loadPrefs(a.settingsPath); p.Theme != "dark" || p.Auto != 15 {
		t.Fatal(p)
	}
	if w := call("POST", "theme", "expected", `{"Theme":"invalid"}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := call("POST", "preferences", "expected", `{"Interval":5}`); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if p := loadPrefs(a.settingsPath); p.Theme != "dark" || p.Auto != 5 {
		t.Fatal(p)
	}
	if w := call("GET", "quit", "expected", ""); w.Code != 405 || requested {
		t.Fatal("GET could stop the app")
	}
	if w := call("POST", "quit", "wrong", "{}"); w.Code != 403 || requested {
		t.Fatal("unauthenticated stop")
	}
	if w := call("POST", "quit", "expected", "{}"); w.Code != 202 || !requested {
		t.Fatal("valid stop did not run")
	}
}

func TestDriveChoiceAndReplacement(t *testing.T) {
	a := &app{token: "expected", host: "127.0.0.1:1234", demo: true, tested: map[string]string{}}
	call := func(method, end, key, body string) *httptest.ResponseRecorder {
		q := httptest.NewRequest(method, "http://127.0.0.1:1234/api/"+end, strings.NewReader(body))
		q.Header.Set("X-USB-Token", key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, q)
		return w
	}
	if call("GET", "drives", "wrong", "").Code != 403 {
		t.Fatal("unprotected drive list")
	}
	var list driveScreen
	if e := json.Unmarshal(call("GET", "drives", "expected", "").Body.Bytes(), &list); e != nil || len(list.DriveInfo) != 2 || list.DriveInfo[0].Name == list.DriveInfo[1].Name {
		t.Fatal(list, e)
	}
	wrong := call("POST", "flash", "expected", `{"Drive":"F:","DriveRef":"`+list.DriveInfo[0].Ref+`"}`)
	if !strings.Contains(wrong.Body.String(), "липсва или е сменена") || a.flash != nil {
		t.Fatal("wrong drive accepted")
	}
	good := call("POST", "flash", "expected", `{"Drive":"F:","DriveRef":"`+list.DriveInfo[1].Ref+`"}`)
	if good.Code != 200 || a.flash == nil {
		t.Fatal("selected drive not tested")
	}
}

func TestDriverTargetAndStatus(t *testing.T) {
	for _, id := range []string{`USB\VID_0123&PID_4567\DEMO`, `HID\VID_123A&PID_EF00&MI_10\7&B9`, `USBSTOR\DISK&VEN_DRIVE\AB`} {
		if !usbDriverTarget(id) {
			t.Fatal(id)
		}
	}
	for _, id := range []string{`PCI\VEN_1234&DEV_5678`, `USB\ROOT_HUB\ABC`, `USB\VID_ZZZZ&PID_4567`, `USB\VID_0123&PID_4567\A"; delete`, `USB\VID_0123&PID_4567\A|C`} {
		if usbDriverTarget(id) {
			t.Fatal(id)
		}
	}
	if versionString(10<<48|23<<32|12345<<16|10) != "10.23.12345.10" {
		t.Fatal("version decode")
	}
	s, _, restart := driverOutcome(wizardRestart)
	if !restart || s != "Необходим е рестарт" {
		t.Fatal(s, restart)
	}
	s, _, restart = driverOutcome(wizardCancelled)
	if restart || s != "Отказано" {
		t.Fatal(s, restart)
	}
}
func TestDriverFlowAndDeviceBinding(t *testing.T) {
	a := &app{token: "expected", host: "127.0.0.1:1234", demo: true, tested: map[string]string{}}
	post := func(path, key, body string) screen {
		q := httptest.NewRequest("POST", "http://127.0.0.1:1234/api/"+path, strings.NewReader(body))
		q.Header.Set("X-USB-Token", key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, q)
		if key != "expected" {
			if w.Code != 403 {
				t.Fatal("action unauthenticated")
			}
			return screen{}
		}
		var res screen
		if e := json.Unmarshal(w.Body.Bytes(), &res); e != nil {
			t.Fatal(w.Code, e, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "VID_0123") {
			t.Fatal("raw identifier leaked")
		}
		return res
	}
	ref := portRef("a")
	post("driver-update", "bad", `{"Ref":"`+ref+`"}`)
	res := post("driver", "expected", `{"Ref":"`+ref+`"}`)
	if res.Driver == nil || res.Driver.Installed.Version != "10.0.10.1" || len(res.Driver.Candidates) != 2 {
		t.Fatal(res)
	}
	wrong := post("driver-update", "expected", `{"Ref":"`+ref+`","DeviceRef":"wrong"}`)
	if wrong.Driver != nil || !strings.Contains(wrong.Note, "сменено") {
		t.Fatal(wrong)
	}
	ok := post("driver-update", "expected", `{"Ref":"`+ref+`","DeviceRef":"`+res.Driver.DeviceRef+`"}`)
	if ok.Driver == nil || !strings.Contains(ok.Driver.Status, "не е инсталиран") {
		t.Fatal(ok)
	}
}

func TestPortScopeKeepsEmptyUntested(t *testing.T) {
	a := &app{token: "expected", host: "127.0.0.1:1234", demo: true, tested: map[string]string{}}
	post := func(body string) screen {
		q := httptest.NewRequest("POST", "http://127.0.0.1:1234/api/port-scope", strings.NewReader(body))
		q.Header.Set("X-USB-Token", "expected")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, q)
		var s screen
		if e := json.Unmarshal(w.Body.Bytes(), &s); e != nil {
			t.Fatal(e, w.Body.String())
		}
		return s
	}
	all := post(`{"Topic":"all"}`)
	if !strings.Contains(all.Note, "Общ преглед на 5 порта") || !strings.Contains(all.Note, "Празни и нетествани: 1") {
		t.Fatal(all.Note)
	}
	if all.Rows[1].Test != "" || all.Rows[0].Test != "Връзката отговаря" {
		t.Fatal(all.Rows)
	}
	one := post(`{"Topic":"selected","Ref":"` + portRef("c") + `"}`)
	if !strings.Contains(one.Note, "код 9") {
		t.Fatal(one.Note)
	}
	missing := post(`{"Topic":"selected","Ref":"unknown"}`)
	if !strings.Contains(missing.Note, "Няма потвърден порт") {
		t.Fatal(missing.Note)
	}
}

func TestCatalogPlanAndResults(t *testing.T) {
	c := demoCatalog()
	c.ScanRef = "preview"
	all, e := pickUpdatePlan(c, c.ScanRef, "all", "")
	if e != nil || len(all) != 2 {
		t.Fatal(all, e)
	}
	solo, e := pickUpdatePlan(c, c.ScanRef, "one", c.Available[2].ID)
	if e != nil || len(solo) != 1 {
		t.Fatal(solo, e)
	}
	if _, e = pickUpdatePlan(c, c.ScanRef, "one", c.Available[3].ID); e == nil {
		t.Fatal("firmware accepted")
	}
	if _, e = pickUpdatePlan(c, "stale", "all", ""); e == nil {
		t.Fatal("stale plan accepted")
	}
	if validUpdatePlan([]updatePlanItem{{"abc", 1}}) || validUpdatePlan([]updatePlanItem{all[0], all[0]}) {
		t.Fatal("invalid plan accepted")
	}
	markCatalog(&c, all, []updateResult{{all[0].ID, all[0].Revision, 2, 0}}, "Непотвърден")
	if c.Available[0].Status != "Инсталирана" || c.Available[1].Status != "Непотвърден" || c.Available[2].Status != "" {
		t.Fatal(c.Available)
	}
}
func TestCatalogRequiresApproval(t *testing.T) {
	a := &app{token: "expected", host: "127.0.0.1:1234", demo: true, tested: map[string]string{}}
	post := func(path, token, body string) *httptest.ResponseRecorder {
		q := httptest.NewRequest("POST", "http://127.0.0.1:1234/api/"+path, strings.NewReader(body))
		q.Header.Set("X-USB-Token", token)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, q)
		return w
	}
	response := post("catalog-scan", "expected", "{}")
	var c driverCatalog
	if e := json.Unmarshal(response.Body.Bytes(), &c); e != nil || c.ScanRef == "" || len(c.Available) != 5 {
		t.Fatal(c, e)
	}
	if w := post("catalog-update", "wrong", `{}`); w.Code != 403 {
		t.Fatal("unauthorized")
	}
	if w := post("catalog-update", "expected", `{"Topic":"all","ScanRef":"`+c.ScanRef+`"}`); w.Code != 400 {
		t.Fatal("unapproved")
	}
	if w := post("catalog-update", "expected", `{"Topic":"all","ScanRef":"stale","Approved":true}`); w.Code != 409 {
		t.Fatal("stale")
	}
	if w := post("catalog-update", "expected", `{"Topic":"all","ScanRef":"`+c.ScanRef+`","Approved":true}`); w.Code != 200 || !strings.Contains(w.Body.String(), "Демо · без инсталация") {
		t.Fatal(w.Code, w.Body.String())
	}
	if a.catalog.Available[2].Status != "" || a.catalog.Available[3].Status != "" || a.catalog.Available[4].Status != "" {
		t.Fatal("exclusive, interactive or firmware included in bulk")
	}
}
