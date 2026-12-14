package main

import (
	"fmt"
	"os"
	"time"
)

func snapshot() ([]device, error) {
	return nil, fmt.Errorf("реалната диагностика изисква Windows")
}
func readPorts([]device) ([]port, []string, error) {
	return nil, nil, fmt.Errorf("реалната диагностика изисква Windows")
}
func verifyDrive(string) bool       { return false }
func listDrives() []string          { return nil }
func safeOnDisk(i os.FileInfo) bool { return true }
func openBrowser(string)            {}
func rescan() error {
	return fmt.Errorf("реалното повторно откриване изисква Windows")
}

func openDeviceSettings(string) error { return fmt.Errorf("само за Windows") }

func mountInfo(l string) driveEntry { return driveEntry{Letter: l} }

func queryDrivers(string) (driverVersion, []driverVersion, int, string, error) {
	return driverVersion{}, nil, 0, "", fmt.Errorf("само за Windows")
}
func runDriverWizard(string) int { return wizardUnavailable }
func launchDriverWizard(string) (int, error) {
	return wizardUnavailable, fmt.Errorf("само за Windows")
}
func readDriverInventory() ([]installedEntry, error) { return nil, fmt.Errorf("само за Windows") }
func scanDriverUpdates() ([]updateItem, error)       { return nil, fmt.Errorf("само за Windows") }
func installElevatedUpdates([]updatePlanItem) int    { return 44 }
func startCatalogUpdate([]updatePlanItem) (int, error) {
	return 44, fmt.Errorf("само за Windows")
}
func readUpdateHistory([]updatePlanItem, time.Time) []updateResult { return nil }

func readSystemOverview() (systemOverview, error) {
	return systemOverview{}, fmt.Errorf("Информацията за компютъра изисква Windows.")
}

func readStorageHealth() (storageReport, error) {
	return storageReport{}, fmt.Errorf("Проверката на здравето на дисковете изисква Windows.")
}
