package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

type prefs struct {
	Auto    int
	Theme   string
	Aliases map[string]string
}

func validTheme(s string) bool { return s == "auto" || s == "light" || s == "dark" }
func validAuto(n int) bool     { return n == 0 || n == 5 || n == 15 || n == 30 }
func aliasText(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > 44 {
		return "", fmt.Errorf("Името трябва да е до 44 знака.")
	}
	for _, c := range s {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return "", fmt.Errorf("Името съдържа невалидни знаци.")
		}
	}
	return s, nil
}
func portRef(key string) string {
	if key == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.ToLower(key)))
	return hex.EncodeToString(sum[:12])
}
func loadPrefs(path string) prefs {
	p := prefs{Aliases: map[string]string{}, Theme: "auto"}
	f, e := os.Open(path)
	if e != nil {
		return p
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || info.Size() > 65536 {
		return p
	}
	var n prefs
	if json.NewDecoder(f).Decode(&n) == nil {
		if validTheme(n.Theme) {
			p.Theme = n.Theme
		}
		if validAuto(n.Auto) {
			p.Auto = n.Auto
		}
		for k, v := range n.Aliases {
			if s, e := aliasText(v); e == nil && len(k) == 24 && s != "" {
				p.Aliases[k] = s
			}
		}
	}
	return p
}
func savePrefs(path string, p prefs) error {
	if path == "" {
		return fmt.Errorf("локалните настройки не може да се запишат")
	}
	f, e := os.CreateTemp(filepath.Dir(path), "settings-*.tmp")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	e = json.NewEncoder(f).Encode(p)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(name, path)
}
func linkSpeed(raw byte, v2 uint32, confirmed bool) string {
	if confirmed && v2&4 != 0 {
		return "SuperSpeedPlus или по-бърза"
	}
	if (confirmed && v2&1 != 0) || raw == 3 {
		return "SuperSpeed или по-бърза"
	}
	switch raw {
	case 0:
		return "Low-Speed · 1,5 Mb/s"
	case 1:
		return "Full-Speed · 12 Mb/s"
	case 2:
		if confirmed {
			return "High-Speed · 480 Mb/s"
		}
		return "High-Speed според Windows · USB 3.x не е потвърден"
	}
	return ""
}
