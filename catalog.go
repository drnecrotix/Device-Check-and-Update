package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type updateItem struct {
	ID                                                            string
	Revision                                                      int
	Title, Provider, Model, Class, Date, Version, Blocked, Status string
	Exclusive, Downloaded, WindowsReview, ReviewOpened            bool
	reviewAt                                                      time.Time
}
type updatePlanItem struct {
	ID       string
	Revision int
}
type installedEntry struct{ Device, Provider, Version, Date string }
type updateResult struct {
	ID                      string
	Revision, Code, HResult int
}
type driverCatalog struct {
	Available              []updateItem
	Installed              []installedEntry
	Note, Warning, ScanRef string
	ScannedAt              string
	RebootRequired         bool
}

var idPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func validUpdatePlan(l []updatePlanItem) bool {
	if len(l) == 0 || len(l) > 200 {
		return false
	}
	seen := map[string]bool{}
	for _, u := range l {
		key := strings.ToLower(u.ID)
		if !idPattern.MatchString(u.ID) || u.Revision < 0 || u.Revision > 1000000 || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}
func (c *driverCatalog) reviewItem(scan, id string) *updateItem {
	if scan == "" || scan != c.ScanRef || !idPattern.MatchString(id) {
		return nil
	}
	for i := range c.Available {
		u := &c.Available[i]
		if u.WindowsReview && u.Blocked != "" && strings.EqualFold(u.ID, id) &&
			u.Status != "Инсталирана" && u.Status != "Инсталирана с предупреждение" {
			return u
		}
	}
	return nil
}

func pickUpdatePlan(c driverCatalog, scan, scope, id string) ([]updatePlanItem, error) {
	if scan == "" || scan != c.ScanRef {
		return nil, fmt.Errorf("Списъкът се промени. Направи нова проверка.")
	}
	var list []updatePlanItem
	for _, u := range c.Available {
		if scope == "one" && !strings.EqualFold(u.ID, id) {
			continue
		}
		if scope != "one" && scope != "all" {
			break
		}
		if u.WindowsReview || u.Blocked != "" || u.Status == "Инсталирана" || u.Status == "Инсталирана с предупреждение" || (scope == "all" && u.Exclusive) {
			continue
		}
		if idPattern.MatchString(u.ID) {
			list = append(list, updatePlanItem{u.ID, u.Revision})
		}
	}
	if !validUpdatePlan(list) {
		return nil, fmt.Errorf("Няма допустим избор. Провери списъка и опитай отново.")
	}
	return list, nil
}
func scanToken() string {
	a := make([]byte, 16)
	if _, e := rand.Read(a); e != nil {
		return ""
	}
	return hex.EncodeToString(a)
}
func demoCatalog() driverCatalog {
	return driverCatalog{
		Installed: []installedEntry{{"Realtek USB Audio", "Microsoft", "10.0.1.1", "2026-01-01"}, {"Intel Wi-Fi", "Intel", "23.0.1.0", "2026-03-16"}, {"Display adapter", "NVIDIA", "32.0.15.5400", "2026-08-01"}},
		Available: []updateItem{
			{ID: "12345678-1000-4000-a000-123456789abc", Revision: 201, Title: "Realtek – Audio – 6.0.1.9001", Provider: "Realtek", Class: "MEDIA", Version: "6.0.1.9001", Date: "2026-07-14"},
			{ID: "22345678-1000-4000-a000-123456789abc", Revision: 204, Title: "Intel – Net – 23.50.0.4", Provider: "Intel", Class: "Net", Version: "23.50.0.4", Date: "2026-07-22"},
			{ID: "32345678-1000-4000-a000-123456789abc", Revision: 205, Title: "USB Filter Driver", Provider: "Microsoft", Class: "USB", Exclusive: true},
			{ID: "52345678-1000-4000-a000-123456789abc", Revision: 219, Title: "Example – Camera – 2.4.0.8", Provider: "Example", Class: "Camera", Version: "2.4.0.8", Blocked: "Може да поиска потвърждение", WindowsReview: true},
			{ID: "42345678-1000-4000-a000-123456789abc", Revision: 212, Title: "UEFI Firmware", Provider: "Demo", Class: "Firmware", Blocked: "Фърмуерът е изключен от инсталиране."},
		},
		ScannedAt: time.Now().Format(time.RFC3339), Note: "Демо: примерни версии. Няма достъп до Microsoft или инсталиране на драйвери.",
	}
}
func updateLabel(code int) string {
	switch code {
	case 2:
		return "Инсталирана"
	case 3:
		return "Инсталирана с предупреждение"
	case 4:
		return "Грешка от Windows"
	case 5:
		return "Отказана"
	default:
		return "Непотвърден резултат"
	}
}
func markCatalog(c *driverCatalog, selected []updatePlanItem, results []updateResult, fallback string) {
	known := map[updatePlanItem]int{}
	for _, r := range results {
		known[updatePlanItem{strings.ToLower(r.ID), r.Revision}] = r.Code
	}
	picked := map[updatePlanItem]bool{}
	for _, p := range selected {
		picked[updatePlanItem{strings.ToLower(p.ID), p.Revision}] = true
	}
	for i := range c.Available {
		u := &c.Available[i]
		key := updatePlanItem{strings.ToLower(u.ID), u.Revision}
		if !picked[key] {
			continue
		}
		if code, ok := known[key]; ok {
			u.Status = updateLabel(code)
		} else {
			u.Status = fallback
		}
	}
}
