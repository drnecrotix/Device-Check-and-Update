package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed ui/*
var assets embed.FS

type row struct {
	Port, Hub, State, Tone, Device, Advice, Test string
	Number, Code, Problem                        int
	Ref, Alias, Speed, Class, IDs, Source        string
	TypeC                                        bool
	DriverAvailable                              bool
}
type screen struct {
	Rows                     []row
	Warnings, Drives         []string
	DriveInfo                []driveEntry
	Connected, Failed, Empty int
	Note                     string
	Demo                     bool
	Auto                     int
	Theme                    string
	Flash                    *flashReport `json:",omitempty"`
	Driver                   *driverPanel `json:",omitempty"`
	Voltage                  map[string][]float64
}
type app struct {
	mu           sync.Mutex
	token, host  string
	demo         bool
	phase        int
	rows         []port
	warnings     []string
	tested       map[string]string
	tests        []device
	baseline     map[string]port
	chosen       string
	logpath      string
	logfile      *os.File
	lastActive   atomic.Int64
	closing      atomic.Bool
	stop         func()
	prefs        prefs
	catalog      driverCatalog
	settingsPath string
	progress     atomic.Value
	hardwareBusy atomic.Bool
	storageBusy  atomic.Bool
	releaseBusy  atomic.Bool
	flash        *flashReport
	voltage      map[string][]float64
}

func main() {
	demo := flag.Bool("demo", false, "run using clearly labeled sample data")
	wizard := flag.String("driver-wizard", "", "internal Windows driver wizard")
	updateFlag := flag.String("windows-driver-update", "", "internal Windows Update installer")
	flag.Parse()
	if *updateFlag != "" {
		if len(*updateFlag) > 29000 {
			os.Exit(43)
		}
		b, e := base64.RawURLEncoding.DecodeString(*updateFlag)
		var list []updatePlanItem
		if e != nil || json.Unmarshal(b, &list) != nil || !validUpdatePlan(list) {
			os.Exit(43)
		}
		os.Exit(installElevatedUpdates(list))
	}
	if *wizard != "" {
		if len(*wizard) > 520 {
			os.Exit(wizardUnavailable)
		}
		id, e := base64.RawURLEncoding.DecodeString(*wizard)
		if e != nil || !usbDriverTarget(string(id)) {
			os.Exit(wizardUnavailable)
		}
		os.Exit(runDriverWizard(string(id)))
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return
	}
	defer listener.Close()
	b := make([]byte, 24)
	if _, e = rand.Read(b); e != nil {
		return
	}
	a := &app{token: hex.EncodeToString(b), host: listener.Addr().String(), demo: *demo, tested: map[string]string{}}
	if base, e := os.UserConfigDir(); e == nil {
		folder := "USB-Port-Check"
		if *demo {
			folder = "USB-Port-Check-Demo"
		}
		config := filepath.Join(base, folder)
		logs := filepath.Join(config, "Logs")
		a.settingsPath = filepath.Join(config, "settings.json")
		a.prefs = loadPrefs(a.settingsPath)
		if e = os.MkdirAll(logs, 0700); e == nil {
			f, e := os.CreateTemp(logs, "usb-"+time.Now().Format("20060102-150405")+"-*.jsonl")
			if e == nil {
				a.logfile = f
				a.logpath = f.Name()
				defer f.Close()
			}
		}
	}
	server := &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	done := make(chan struct{})
	a.stop = func() {
		if !a.closing.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer close(done)
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			if err := server.Shutdown(ctx); err != nil {
				_ = server.Close()
			}
		}()
	}
	a.lastActive.Store(time.Now().UnixNano())
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for now := range ticker.C {
			if now.Sub(time.Unix(0, a.lastActive.Load())) > 3*time.Minute {
				a.stop()
				return
			}
		}
	}()
	u := "http://" + a.host + "/#" + a.token
	if a.demo {
		fmt.Println(u)
	} else {
		openBrowser(u)
	}
	if err := server.Serve(listener); err == http.ErrServerClosed && a.closing.Load() {
		<-done
	}
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	if r.Host != a.host {
		http.Error(w, "Forbidden", 403)
		return
	}
	origin := r.Header.Get("Origin")
	if origin != "" && origin != "http://"+a.host {
		http.Error(w, "Forbidden", 403)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		if r.Method != "GET" || !(r.URL.Path == "/" || r.URL.Path == "/index.html" || r.URL.Path == "/main.js" || r.URL.Path == "/main.css") {
			http.NotFound(w, r)
			return
		}
		ui, _ := fs.Sub(assets, "ui")
		if r.URL.Path == "/index.html" {
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
			return
		}
		http.FileServer(http.FS(ui)).ServeHTTP(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-USB-Token")), []byte(a.token)) != 1 {
		http.Error(w, "Forbidden", 403)
		return
	}
	read := r.URL.Path == "/api/storage-health" || r.URL.Path == "/api/hardware" || r.URL.Path == "/api/drives" || r.URL.Path == "/api/heartbeat" || r.URL.Path == "/api/status" || r.URL.Path == "/api/log" || r.URL.Path == "/api/progress" || r.URL.Path == "/api/live"
	if (read && r.Method != "GET") || (!read && r.Method != "POST") {
		http.Error(w, "Method Not Allowed", 405)
		return
	}
	if a.closing.Load() {
		http.Error(w, "Програмата се затваря", http.StatusServiceUnavailable)
		return
	}
	a.lastActive.Store(time.Now().UnixNano())
	if r.URL.Path == "/api/heartbeat" {
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == "/api/app-release" || r.URL.Path == "/api/app-release-download" {
		a.serveAppRelease(w, r)
		return
	}
	if r.URL.Path == "/api/storage-health" {
		if !a.storageBusy.CompareAndSwap(false, true) {
			http.Error(w, "Вече се четат данни за дисковете.", http.StatusConflict)
			return
		}
		defer a.storageBusy.Store(false)
		var report storageReport
		if a.demo {
			report = sampleStorageReport()
		} else {
			var err error
			report, err = readStorageHealth()
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(report)
		return
	}
	if r.URL.Path == "/api/hardware" {
		if !a.hardwareBusy.CompareAndSwap(false, true) {
			http.Error(w, "Информацията за компютъра вече се зарежда.", http.StatusConflict)
			return
		}
		defer a.hardwareBusy.Store(false)
		var overview systemOverview
		if a.demo {
			overview = demoOverview()
		} else {
			var err error
			overview, err = readSystemOverview()
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(overview)
		return
	}
	if r.URL.Path == "/api/drives" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(flashDrives(a.demo))
		return
	}
	if r.URL.Path == "/api/progress" {
		w.Header().Set("Content-Type", "application/json")
		x, _ := a.progress.Load().(flashProgress)
		json.NewEncoder(w).Encode(x)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var args struct {
		ScanRef, UpdateID                   string
		Approved                            bool
		Index                               int
		Drive, DriveRef                     string
		Ref, Alias, Topic, Theme, DeviceRef string
		Interval                            int
		Deep                                bool
		Volts                               float64
	}
	if r.Method == "POST" {
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if e := json.NewDecoder(r.Body).Decode(&args); e != nil {
			http.Error(w, "Невалидна заявка", 400)
			return
		}
	}
	if r.URL.Path == "/api/catalog-review-open" || r.URL.Path == "/api/catalog-review-check" {
		u := a.catalog.reviewItem(args.ScanRef, args.UpdateID)
		if u == nil {
			http.Error(w, "Този пакет не е наличен за преглед. Направи нова проверка.", http.StatusConflict)
			return
		}
		plan := []updatePlanItem{{u.ID, u.Revision}}
		if r.URL.Path == "/api/catalog-review-open" {
			now := time.Now()
			if !a.demo {
				if e := openDeviceSettings("drivers"); e != nil {
					http.Error(w, e.Error(), http.StatusBadGateway)
					return
				}
			}
			if !u.ReviewOpened {
				u.reviewAt = now
				u.ReviewOpened = true
			}
			a.catalog.Note = "Windows Update → Незадължителни актуализации → Актуализации на драйвери. Потърси „" + u.Title + "“. Ако пакетът не се показва, провери за актуализации в Windows. След това се върни и натисни „Провери резултата“."
			if a.demo {
				a.catalog.Note = "Демо: не са отворени настройки. След реално обновяване се върни и натисни „Провери резултата“."
			}
		} else {
			if !u.ReviewOpened {
				http.Error(w, "Отвори Windows Update от този ред.", http.StatusConflict)
				return
			}
			var results []updateResult
			if a.demo {
				a.catalog.Note = "Демо: не е извършено обновяване."
			} else {
				results = readUpdateHistory(plan, u.reviewAt)
				a.catalog.Note = "Няма потвърден резултат за този пакет и ревизия. Ако обновяването още тече, провери пак след края му."
				if len(results) > 0 {
					a.catalog.Note = u.Title + ": " + updateLabel(results[0].Code) + " (от историята на Windows Update)."
					if entries, err := readDriverInventory(); err == nil {
						a.catalog.Installed = entries
					}
				}
			}
			markCatalog(&a.catalog, plan, results, "Непотвърден резултат")
			a.writeLog("catalog-review-check", a.catalog)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(a.catalog)
		return
	}
	if r.URL.Path == "/api/catalog-scan" || r.URL.Path == "/api/catalog-update" || r.URL.Path == "/api/catalog-inventory" {
		if r.URL.Path == "/api/catalog-inventory" {
			if a.demo {
				a.catalog.Installed = demoCatalog().Installed
			} else if inventory, err := readDriverInventory(); err != nil {
				a.catalog.Warning = err.Error()
			} else {
				a.catalog.Installed = inventory
				a.catalog.Warning = ""
			}
			a.catalog.Note = "Текущите версии са прочетени отделно, без онлайн проверка."
			if a.catalog.Warning != "" {
				a.catalog.Note = "Windows не успя да прочете текущите версии."
			}
		} else if r.URL.Path == "/api/catalog-scan" {
			reboot := a.catalog.RebootRequired
			if a.demo {
				a.catalog = demoCatalog()
			} else {
				a.catalog = driverCatalog{}
				inventory, err := readDriverInventory()
				a.catalog.Installed = inventory
				if err != nil {
					a.catalog.Warning = err.Error()
				}
				rows, err := scanDriverUpdates()
				if err != nil {
					a.catalog.Note = err.Error()
				} else {
					a.catalog.Available = rows
					a.catalog.Note = fmt.Sprintf("Приключи проверката в Windows Update. Намерени пакети: %d.", len(rows))
				}
			}
			a.catalog.RebootRequired = reboot
			if len(a.catalog.Available) > 0 {
				a.catalog.ScanRef = scanToken()
			}
			a.catalog.ScannedAt = time.Now().Format(time.RFC3339)
		} else {
			if !args.Approved {
				http.Error(w, "Потвърди конкретния списък с драйвери.", http.StatusBadRequest)
				return
			}
			if a.catalog.RebootRequired {
				http.Error(w, "Windows иска рестарт преди следващото обновяване.", http.StatusConflict)
				return
			}
			chosen, e := pickUpdatePlan(a.catalog, args.ScanRef, args.Topic, args.UpdateID)
			if e != nil {
				http.Error(w, e.Error(), http.StatusConflict)
				return
			}
			if a.demo {
				markCatalog(&a.catalog, chosen, nil, "Демо · без инсталация")
				a.catalog.Note = "Демо: прегледаният избор е приет. Не са инсталирани драйвери."
			} else {
				stamp := time.Now().Add(-1 * time.Second)
				code, _ := startCatalogUpdate(chosen)
				switch code {
				case 2:
					a.catalog.Note = "Действието е отказано. Няма потвърдена инсталация."
				case 32:
					a.catalog.RebootRequired = true
					a.catalog.Note = "Windows поиска рестарт. Програмата няма да рестартира автоматично."
				case 42:
					a.catalog.Note = "Windows завърши с частичен резултат. Прегледай състоянието за всеки пакет."
				case 43:
					a.catalog.Note = "Пакетите се промениха или искат преглед в Windows Update. Направи нова проверка."
				case 45:
					a.catalog.Note = "Windows Update вече обработва друга операция. Опитай по-късно."
				case 0:
					a.catalog.Note = "Windows Update приключи. Подробните резултати са от системната история."
				default:
					a.catalog.Note = "Windows не потвърди успешна инсталация. Прегледай статуса и Windows Update."
				}
				fallback := "Непотвърден резултат"
				if code == 2 {
					fallback = "Отказана"
				}
				results := readUpdateHistory(chosen, stamp)
				markCatalog(&a.catalog, chosen, results, fallback)
			}
		}
		a.writeLog(strings.TrimPrefix(r.URL.Path, "/api/"), a.catalog)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(a.catalog)
		return
	}
	note := ""
	var panel *driverPanel
	switch r.URL.Path {
	case "/api/status", "/api/live":
		if e := a.reload(); e != nil {
			note = e.Error()
		}
	case "/api/baseline":
		if args.Index < 0 || args.Index >= len(a.rows) {
			note = "Избери порт от таблицата."
			break
		}
		if args.Ref != "" && portRef(a.rows[args.Index].Key) != args.Ref {
			note = "Портовете се промениха; избери реда отново."
			break
		}
		a.chosen = a.rows[args.Index].Key
		if e := a.reload(); e != nil {
			note = e.Error()
			break
		}
		a.baseline = map[string]port{}
		for _, p := range a.rows {
			a.baseline[p.Key] = p
		}
		if p, ok := a.baseline[a.chosen]; !ok || p.Code != 0 {
			a.baseline = nil
			note = "За теста избраният порт трябва да е празен. Извади флашката и натисни „Начало на тест“."
			break
		}
		note = "Началното състояние е записано. Включи работещо устройство за данни и натисни „Провери включването“."
	case "/api/test":
		if a.baseline == nil {
			note = "Първо започни тест на празен порт."
			break
		}
		if a.demo {
			a.phase = 1
		}
		if e := a.reload(); e != nil {
			note = e.Error()
			break
		}
		note = "Портът вече не се вижда. Обнови списъка и започни нов тест."
		for _, p := range a.rows {
			if p.Key == a.chosen {
				_, label, advice := health(p)
				switch {
				case p.Code == 1 && p.Problem == 0:
					a.tested[p.Key] = "Работи при тест"
					note = "Успешен тест: " + p.Device
				case p.Code == 0:
					a.tested[p.Key] = "Не засича при тест"
					note = "Избраният порт не засече устройство. Провери същата флашка и кабел на работещ порт; важно е да си тествал същата букса."
					for _, other := range a.rows {
						if old, ok := a.baseline[other.Key]; other.Key != p.Key && other.Code == 1 && (!ok || old.Code != 1) {
							note += " Има нова връзка на " + other.Hub + fmt.Sprintf(" / порт %d.", other.Number)
							break
						}
					}
				default:
					a.tested[p.Key] = label
					note = label + ". " + advice
				}
				break
			}
		}
	case "/api/port-scope":
		if args.Topic != "all" && args.Topic != "selected" {
			note = "Избери обхват на теста."
			break
		}
		if args.Topic == "selected" && args.Ref == "" {
			note = "Избери USB порт от списъка."
			break
		}
		if e := a.reload(); e != nil {
			note = e.Error()
			break
		}
		count, ok, bad, empty, waiting := 0, 0, 0, 0, 0
		for _, p := range a.rows {
			if p.Key == "" || (args.Topic == "selected" && portRef(p.Key) != args.Ref) {
				continue
			}
			count++
			tone, label, advice := health(p)
			switch tone {
			case "good":
				ok++
				if a.tested[p.Key] != "Работи при тест" {
					a.tested[p.Key] = "Връзката отговаря"
				}
			case "bad":
				bad++
				a.tested[p.Key] = label
			case "idle":
				empty++
			default:
				waiting++
			}
			if args.Topic == "selected" {
				note = label + ". " + advice
			}
		}
		if count == 0 {
			note = "Няма потвърден порт за този тест."
			break
		}
		if args.Topic == "all" {
			note = fmt.Sprintf("Общ преглед на %d порта. С разпознато устройство: %d. С проблем: %d. В изчакване или без данни: %d. Празни и нетествани: %d.", count, ok, bad, waiting, empty)
		}
	case "/api/driver", "/api/driver-update":
		if args.Ref == "" {
			note = "Избери порт със свързано USB устройство."
			break
		}
		if e := a.reload(); e != nil {
			note = e.Error()
			break
		}
		var picked port
		for _, p := range a.rows {
			if portRef(p.Key) == args.Ref && usbDriverTarget(p.DriverInstance) {
				picked = p
				break
			}
		}
		if picked.DriverInstance == "" {
			note = "Windows не свърза този порт с конкретно USB устройство."
			break
		}
		info, e := inspectDriverPanel(picked, a.demo)
		if e != nil {
			note = e.Error()
			break
		}
		if r.URL.Path == "/api/driver-update" {
			if args.DeviceRef == "" || args.DeviceRef != info.DeviceRef {
				note = "Устройството е сменено. Провери драйвера отново."
				break
			}
			if a.demo {
				info.Status = "Демо · не е инсталиран драйвер"
				info.Message = "На Windows тук се отваря официалният помощник за избраното устройство."
			} else {
				previous := info.Installed.Version
				code, err := launchDriverWizard(picked.DriverInstance)
				if updated, e := inspectDriverPanel(picked, false); e == nil {
					info = updated
				}
				info.Status, info.Message, info.NeedsRestart = driverOutcome(code)
				if err != nil {
					info.Message += " " + err.Error()
				}
				if previous != "" && info.Installed.Version != "" && previous != info.Installed.Version {
					info.Message += " Версията се промени от " + previous + " на " + info.Installed.Version + "."
				} else if info.Installed.Version != "" && (code == wizardUpdated || code == wizardRestart) {
					info.Message += " Видимата версия е " + info.Installed.Version + "."
				}
			}
		}
		panel = &info
		note = info.Status
	case "/api/alias":
		known := false
		for _, p := range a.rows {
			if p.Key != "" && portRef(p.Key) == args.Ref {
				known = true
				break
			}
		}
		if !known {
			note = "Избери наличен порт."
			break
		}
		label, e := aliasText(args.Alias)
		if e != nil {
			note = e.Error()
			break
		}
		next := prefs{Auto: a.prefs.Auto, Theme: a.prefs.Theme, Aliases: map[string]string{}}
		for k, v := range a.prefs.Aliases {
			next.Aliases[k] = v
		}
		if label == "" {
			delete(next.Aliases, args.Ref)
		} else {
			next.Aliases[args.Ref] = label
		}
		if e = savePrefs(a.settingsPath, next); e != nil {
			note = "Не успях да запиша името локално."
			break
		}
		a.prefs = next
		note = "Името на порта е обновено."
	case "/api/preferences":
		if !validAuto(args.Interval) {
			note = "Невалиден интервал."
			break
		}
		next := prefs{Auto: args.Interval, Theme: a.prefs.Theme, Aliases: a.prefs.Aliases}
		if e := savePrefs(a.settingsPath, next); e != nil {
			note = "Не успях да запиша настройката локално."
			break
		}
		a.prefs = next
		note = "Автоматичното обновяване е настроено."
	case "/api/theme":
		if !validTheme(args.Theme) {
			http.Error(w, "Невалидна тема", http.StatusBadRequest)
			return
		}
		next := a.prefs
		next.Theme = args.Theme
		if e := savePrefs(a.settingsPath, next); e != nil {
			http.Error(w, "Темата не може да се запише на този компютър.", http.StatusInternalServerError)
			return
		}
		a.prefs = next
		note = "Темата е запазена."
	case "/api/quit":
		if a.stop == nil {
			http.Error(w, "Не може да се спре процесът.", http.StatusServiceUnavailable)
			return
		}
		a.writeLog("quit", "Поискана е команда за спиране на процеса.")
		if a.logfile != nil {
			_ = a.logfile.Sync()
		}
		w.WriteHeader(http.StatusAccepted)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		a.stop()
		return
	case "/api/windows":
		if args.Topic != "devices" && args.Topic != "power" && args.Topic != "drivers" {
			note = "Непозната опция."
			break
		}
		if a.demo {
			note = "Демо: не са отворени системни настройки."
		} else if e := openDeviceSettings(args.Topic); e != nil {
			note = e.Error()
		} else {
			note = "Изпратих заявка Windows да отвори настройките. Не са приложени промени."
		}
	case "/api/voltage":
		known := false
		for _, p := range a.rows {
			if p.Key != "" && portRef(p.Key) == args.Ref {
				known = true
				break
			}
		}
		if !known || math.IsNaN(args.Volts) || math.IsInf(args.Volts, 0) || args.Volts < 0 || args.Volts > 60 {
			note = "Избери порт и въведи измерена стойност от 0 до 60 V."
			break
		}
		if a.voltage == nil {
			a.voltage = map[string][]float64{}
		}
		series := append(a.voltage[args.Ref], args.Volts)
		if len(series) > 30 {
			series = series[len(series)-30:]
		}
		a.voltage[args.Ref] = series
		a.writeLog("voltage_manual", struct {
			Port  string
			Volts float64
		}{args.Ref, args.Volts})
		note = "Добавено е ръчно измерване. Не е измерено от програмата."
	case "/api/flash":
		a.progress.Store(flashProgress{Stage: "Проверявам дали носителят е USB"})
		defer a.progress.Store(flashProgress{})
		a.flash = nil
		if !resolveFlashDrive(a.demo, args.Drive, args.DriveRef) {
			note = "Избраната флашка липсва или е сменена. Избери я отново."
		} else if a.demo {
			a.flash = &flashReport{Files: 4, Bytes: 4194304, Points: []speedPoint{{18.4, 1048576}, {20.3, 1048576}, {19.5, 1048576}, {22.0, 1048576}}}
			note = "Демо: примерна флашка, 4 файла прочетени без отчетена грешка."

		} else {
			sample, e := testFlashExtended(args.Drive+"\\", safeOnDisk, args.Deep, func(p flashProgress) { a.progress.Store(p) })
			a.flash = &sample
			if e != nil {
				note = "USB " + args.Drive + " не може да се прочете: " + e.Error()
			} else {
				note = fmt.Sprintf("USB %s · прочетени файлове: %d · байтове: %d · грешки: %d · пропуснати: %d.", args.Drive, sample.Files, sample.Bytes, sample.Errors, sample.Skipped)
				if sample.Files == 0 {
					note += " Няма прочетена проба; работоспособността не е потвърдена."
				} else if sample.Errors == 0 {
					note += " Пробното четене мина. Това не е пълен тест на носителя."
				}
				if sample.Errors > 0 {
					note += " Ако има важни данни, архивирай ги и пробвай на друг порт. Не форматирай заради този резултат."
				}
			}
			a.writeLog("flash_details", struct {
				Drive  string
				Deep   bool
				Sample flashReport
			}{args.Drive, args.Deep, sample})
		}
	case "/api/rescan":
		if a.demo {
			note = "Демо: не е стартирано системно сканиране."
		} else if e := rescan(); e != nil {
			note = e.Error()
		} else if e := a.reload(); e != nil {
			note = e.Error()
		} else {
			note = "Windows приключи повторното откриване."
		}
	case "/api/log":
		if a.logpath == "" {
			http.Error(w, "Логът не е достъпен", 500)
			return
		}
		f, e := os.Open(a.logpath)
		if e != nil {
			http.Error(w, "Логът не е достъпен", 500)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=usb-diagnostics.jsonl")
		http.ServeContent(w, r, "usb-diagnostics.jsonl", time.Time{}, f)
		return
	default:
		http.NotFound(w, r)
		return
	}
	s := a.view(note)
	s.Driver = panel
	if r.URL.Path != "/api/live" {
		a.writeLog(strings.TrimPrefix(r.URL.Path, "/api/"), s)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(s)
}
func (a *app) writeLog(op string, v any) {
	if a.logfile != nil {
		json.NewEncoder(a.logfile).Encode(struct {
			Time, Action string
			Result       any
		}{time.Now().Format(time.RFC3339), op, v})
	}
}
func (a *app) reload() error {
	if a.demo {
		a.rows = []port{{Key: "a", Hub: "1 · Контролер", Number: 1, Code: 1, Device: "Logitech Keyboard", Class: "HID", DriverInstance: `USB\VID_0123&PID_4567\DEMO1`, Source: "USB контролер: AMD xHCI"}, {Key: "b", Hub: "1 · Контролер", Number: 2, Code: 0}, {Key: "c", Hub: "1 · Контролер", Number: 3, Code: 9}, {Key: "d", Hub: "2 · Външен хъб", Number: 1, Code: 1, Device: "Sony Camera", Class: "Camera", DriverInstance: `USB\VID_0511&PID_0322\DEMO2`, Source: "USB хъб: Външен хъб", Speed: "High-Speed · 480 Mb/s"}, {Key: "e", Hub: "2 · Външен хъб", Number: 2, Code: 10}}
		if a.phase == 1 {
			for i := range a.rows {
				if a.rows[i].Key == a.chosen {
					a.rows[i].Code = 1
					a.rows[i].Device = "Kingston USB Flash Drive"
					a.rows[i].DriverInstance = `USB\VID_0322&PID_0511\DEMO3`
				}
			}
		}
		return nil
	}
	dev, e := snapshot()
	if e != nil {
		a.rows = nil
		a.warnings = nil
		return e
	}
	out, warns, err := readPorts(dev)
	a.rows = out
	a.warnings = warns
	if len(out) == 0 && len(dev) > 0 {
		a.warnings = append(a.warnings, "Windows не потвърди физически достъпни USB букси. Непотвърдени записи не се показват.")
	}
	return err
}
func (a *app) view(note string) screen {
	s := screen{Warnings: a.warnings, Note: note, Demo: a.demo, Auto: a.prefs.Auto, Theme: a.prefs.Theme, Flash: a.flash, Voltage: a.voltage}
	drives := flashDrives(a.demo)
	s.Drives, s.DriveInfo = drives.Drives, drives.DriveInfo
	if a.logfile == nil {
		s.Warnings = append(s.Warnings, "Автоматичният лог не може да се създаде.")
	}
	for _, p := range a.rows {
		tone, status, advice := health(p)
		if p.Key == "" {
			advice = "Windows не предостави номер на порт за този запис."
			if p.Problem != 0 {
				tone, status, advice = "bad", fmt.Sprintf("Грешка %d", p.Problem), issue(p.Problem)
			}
		}
		if tone == "good" {
			s.Connected++
		}
		if tone == "bad" {
			s.Failed++
		}
		if p.Code == 0 {
			s.Empty++
		}
		n := "—"
		if p.Number > 0 {
			n = fmt.Sprintf("Порт %d", p.Number)
		}
		ref := portRef(p.Key)
		ids := ""
		if p.VID != 0 {
			ids = fmt.Sprintf("%04X:%04X", p.VID, p.PID)
		}
		s.Rows = append(s.Rows, row{Port: n, Hub: p.Hub, State: status, Tone: tone, Device: p.Device, Advice: advice, Test: a.tested[p.Key], Number: p.Number, Code: p.Code, Problem: p.Problem, Ref: ref, Alias: a.prefs.Aliases[ref], Speed: p.Speed, Class: p.Class, IDs: ids, Source: p.Source, TypeC: p.TypeC, DriverAvailable: usbDriverTarget(p.DriverInstance)})
	}
	return s
}
