package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

//go:embed wua/storage-health.ps1
var storagePS string

func readStorageHealth() (storageReport, error) {
	var report storageReport
	b, err := nativeScript(storagePS, 50*time.Second)
	if err != nil {
		return report, fmt.Errorf("Windows не върна списък на дисковете. Опитай отново.")
	}
	var inventory struct {
		Disks []struct {
			storageDevice
			Serial string
		}
		Truncated bool
	}
	if err := json.Unmarshal(b, &inventory); err != nil || inventory.Disks == nil {
		return report, fmt.Errorf("Windows върна непълен списък на дисковете. Опитай отново.")
	}
	report.Truncated = inventory.Truncated
	report.Disks = make([]storageDevice, len(inventory.Disks))
	for i, x := range inventory.Disks {
		report.Disks[i] = x.storageDevice
	}
	if len(report.Disks) > 0 {
		helper, db, valid := trustedSMART()
		if !valid {
			report.Notice = "Резервният SMART четец липсва или е променен. Разархивирай целия ZIP, включително папката Smartmontools."
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 36*time.Second)
			defer cancel()
			var wait sync.WaitGroup
			workers := make(chan struct{}, 4)
			for i, x := range inventory.Disks {
				if x.Number > 255 {
					continue
				}
				wait.Add(1)
				go func(i int, serial string) {
					defer wait.Done()
					select {
					case workers <- struct{}{}:
					case <-ctx.Done():
						return
					}
					defer func() { <-workers }()
					report.Disks[i].DirectResult = querySMART(ctx, helper, db, &report.Disks[i], serial)
				}(i, x.Serial)
			}
			wait.Wait()
		}
	}
	report.prepare()
	return report, nil
}

func trustedSMART() (string, string, bool) {
	exe, e := os.Executable()
	if e != nil {
		return "", "", false
	}
	root := filepath.Join(filepath.Dir(exe), "Smartmontools")
	program, db := filepath.Join(root, "smartctl.exe"), filepath.Join(root, "drivedb.h")
	return program, db, verifiedStorageFile(program, 1165312, "b5db94e5082c042be44994b7a4fa8f7b5c8e713b2ab1c9a560d8f7a7995ea27d") &&
		verifiedStorageFile(db, 267943, "dd39c6a520d38895da61923fe26fe7c9c5eb3f42325f2e4477a06ed7a61966d0")
}
func verifiedStorageFile(name string, size int64, want string) bool {
	st, e := os.Lstat(name)
	if e != nil || !st.Mode().IsRegular() || st.Size() != size {
		return false
	}
	b, e := os.ReadFile(name)
	return e == nil && fmt.Sprintf("%x", sha256.Sum256(b)) == want
}
func querySMART(parent context.Context, helper, db string, d *storageDevice, serial string) string {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	// Only inquiry, health status and read-only attributes. No self-tests, writes
	// or settings changes. The device number comes from Windows, not the browser.
	cmd := exec.CommandContext(ctx, helper, "-j", "-i", "-H", "-A", "-B", db, fmt.Sprintf("/dev/pd%d", d.Number))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if system, e := systemWindowsDir(); e == nil {
		cmd.Dir = system
	}
	b, _ := cmd.Output() // smartctl uses nonzero exit bits for successfully reported warnings.
	if ctx.Err() != nil {
		return "timeout"
	}
	return d.useSMART(b, serial)
}
