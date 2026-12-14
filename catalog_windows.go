package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

//go:embed wua/inventory.ps1
var inventoryPS string

//go:embed wua/scan.ps1
var scanPS string

//go:embed wua/install.ps1
var installPS string

//go:embed wua/history.ps1
var historyPS string

func systemWindowsDir() (string, error) {
	var dir [32768]uint16
	n, _, e := sysDir.Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		return "", fmt.Errorf("не намерих системната папка: %v", e)
	}
	return syscall.UTF16ToString(dir[:n]), nil
}
func psEncoded(s string) string {
	data := utf16.Encode([]rune(s))
	b := make([]byte, len(data)*2)
	for i, c := range data {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
	return base64.StdEncoding.EncodeToString(b)
}
func nativeScript(s string, limit time.Duration) ([]byte, error) {
	dir, e := systemWindowsDir()
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	exe := filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, exe, "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", psEncoded(s))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	b, e := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("Windows не отговори навреме.")
	}
	return b, e
}
func readDriverInventory() ([]installedEntry, error) {
	var out []installedEntry
	b, e := nativeScript(inventoryPS, 55*time.Second)
	if e != nil {
		return nil, fmt.Errorf("Windows не върна списък на инсталираните драйвери.")
	}
	if e = json.Unmarshal(b, &out); e != nil {
		return nil, fmt.Errorf("Отговорът за инсталираните драйвери е непълен.")
	}
	return out, nil
}
func scanDriverUpdates() ([]updateItem, error) {
	var out []updateItem
	b, e := nativeScript(scanPS, 4*time.Minute)
	if e != nil {
		return nil, fmt.Errorf("Windows Update не върна списък. Провери връзката или системните ограничения и опитай отново.")
	}
	if e = json.Unmarshal(b, &out); e != nil {
		return nil, fmt.Errorf("Отговорът на Windows Update е непълен.")
	}
	var visible []updateItem
	seen := map[string]bool{}
	for _, u := range out {
		key := strings.ToLower(u.ID)
		if idPattern.MatchString(u.ID) && u.Revision >= 0 && !seen[key] {
			visible = append(visible, u)
			seen[key] = true
		}
	}
	return visible, nil
}
func planExpression(plan []updatePlanItem) string {
	// Encode an already validated plan as data, not interpolated executable text.
	payload, _ := json.Marshal(plan)
	return "$plan=@((ConvertFrom-Json ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" + base64.StdEncoding.EncodeToString(payload) + "')))));\n"
}
func installElevatedUpdates(plan []updatePlanItem) int {
	if !validUpdatePlan(plan) {
		return 43
	}
	if ok, _, _ := k32.NewProc("SetDefaultDllDirectories").Call(0x800); ok == 0 {
		return 44
	}
	_, e := nativeScript(planExpression(plan)+installPS, 90*time.Minute)
	if e == nil {
		return 0
	}
	if x, ok := e.(*exec.ExitError); ok {
		return x.ExitCode()
	}
	return 44
}
func startCatalogUpdate(plan []updatePlanItem) (int, error) {
	if !validUpdatePlan(plan) {
		return 43, nil
	}
	b, _ := json.Marshal(plan)
	path, e := os.Executable()
	if e != nil {
		return 44, e
	}
	verb, target, args := txt("runas"), txt(path), txt("--windows-driver-update "+base64.RawURLEncoding.EncodeToString(b))
	f := shellInfo{mask: 0x40, verb: ptr(verb), file: ptr(target), param: ptr(args), show: 1}
	f.size = uint32(unsafe.Sizeof(f))
	ok, _, x := shellExec.Call(uintptr(unsafe.Pointer(&f)))
	runtime.KeepAlive(verb)
	runtime.KeepAlive(target)
	runtime.KeepAlive(args)
	if ok == 0 {
		if x == syscall.Errno(1223) {
			return 2, nil
		}
		return 44, x
	}
	if f.process == 0 {
		return 44, fmt.Errorf("Windows не върна статус.")
	}
	defer syscall.CloseHandle(syscall.Handle(f.process))
	w, _, _ := wait.Call(f.process, 0xFFFFFFFF)
	if w != 0 {
		return 44, fmt.Errorf("Не получих резултат от Windows.")
	}
	var code uint32
	ok, _, _ = exitCode.Call(f.process, uintptr(unsafe.Pointer(&code)))
	if ok == 0 {
		return 44, fmt.Errorf("Не получих код на завършване от Windows.")
	}
	return int(code), nil
}
func readUpdateHistory(plan []updatePlanItem, since time.Time) []updateResult {
	if !validUpdatePlan(plan) {
		return nil
	}
	s := planExpression(plan) + "$start=([datetime]::Parse('" + since.UTC().Format(time.RFC3339) + "')).ToUniversalTime();\n" + historyPS
	b, e := nativeScript(s, 25*time.Second)
	if e != nil {
		return nil
	}
	var entries []updateResult
	if json.Unmarshal(b, &entries) != nil {
		return nil
	}
	seen := map[updatePlanItem]bool{}
	var out []updateResult
	for _, x := range entries {
		k := updatePlanItem{strings.ToLower(x.ID), x.Revision}
		if !seen[k] {
			out = append(out, x)
			seen[k] = true
		}
	}
	return out
}
