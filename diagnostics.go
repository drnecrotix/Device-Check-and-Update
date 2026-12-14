package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type port struct {
	Key                   string `json:"-"`
	Hub                   string
	Number, Code, Problem int
	VID, PID              uint16
	Device, Class, Speed  string
	Source                string
	TypeC                 bool
	DriverInstance        string `json:"-"`
}

func decodePort(b []byte) (int, uint16, uint16) {
	if len(b) < 35 {
		return -1, 0, 0
	}
	return int(binary.LittleEndian.Uint32(b[31:35])), binary.LittleEndian.Uint16(b[12:14]), binary.LittleEndian.Uint16(b[14:16])
}
func health(p port) (string, string, string) {
	if p.Code == 1 && p.Problem == 0 {
		return "good", "Устройство отговаря", "Windows разпознава USB връзката. Това не е пълен тест на скоростта или на захранването."
	}
	if p.Code == 1 && p.Problem != 0 {
		return "bad", fmt.Sprintf("Грешка %d", p.Problem), issue(p.Problem)
	}
	switch p.Code {
	case 0:
		return "idle", "Празен · нетестван", "Извади работеща флашка, започни тест и я включи в избрания порт."
	case 2:
		return "bad", "Не се разпознава", "Провери с работещ кабел за данни и със същото устройство на друг порт."
	case 3:
		return "bad", "Неуспешен старт", "Пробвай без USB хъб и сравни със същото устройство на друг порт."
	case 4:
		return "bad", "Претоварване", "Изключи свързаното устройство. Не повтаряй теста с него, докато не провериш кабела и устройството."
	case 5, 6:
		return "bad", "Недостатъчен ресурс", "Изключи ненужните устройства, пробвай директен порт или захранван USB хъб."
	case 7:
		return "bad", "Твърде много хъбове", "Свържи устройството директно към компютъра, без верига от USB хъбове."
	case 8:
		return "bad", "Проблем със стар хъб", "Пробвай без този USB хъб или използвай друг порт."
	case 9:
		return "warn", "Разпознава устройство", "Windows разпознава устройството (код 9). Ако се задържи, пробвай с работещ кабел за данни и без хъб."
	case 10:
		return "warn", "Нулира връзката", "Windows нулира връзката (код 10). Ако се повтаря, пробвай друг кабел, устройство и порт."
	default:
		return "warn", "Статусът не е наличен", "Windows не върна достатъчно данни за този порт."
	}
}

type speedPoint struct {
	MiBps float64
	Bytes int
}
type flashReport struct {
	Files, Errors, Skipped, Bytes int
	Limited                       bool
	Points                        []speedPoint
}
type flashProgress struct {
	Stage                string
	Files, Bytes, Target int
}

func testFlash(root string, safe func(os.FileInfo) bool) (flashReport, error) {
	return testFlashExtended(root, safe, false, func(flashProgress) {})
}
func testFlashExtended(root string, safe func(os.FileInfo) bool, deep bool, step func(flashProgress)) (flashReport, error) {
	var r flashReport
	st, e := os.Lstat(root)
	if e != nil || !st.IsDir() || !safe(st) {
		return r, fmt.Errorf("носителят не е достъпен за четене")
	}
	var count int
	stop := errors.New("sample complete")
	due := time.Now().Add(18 * time.Second)
	each, capBytes := 64*1024, 2*1024*1024
	if deep {
		each, capBytes = 8*1024*1024, 64*1024*1024
		due = time.Now().Add(35 * time.Second)
	}
	buf := make([]byte, 256*1024)
	step(flashProgress{Stage: "Търся файлове за безопасно пробно четене", Target: capBytes})
	total := func(stage string) { step(flashProgress{stage, r.Files, r.Bytes, capBytes}) }
	e = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if count >= 450 || r.Files+r.Errors >= 32 || r.Bytes >= capBytes || time.Now().After(due) {
			r.Limited = true
			return stop
		}
		count++
		if err != nil {
			if p == root {
				return fmt.Errorf("Windows не може да прочете главната папка")
			}
			if errors.Is(err, fs.ErrPermission) {
				r.Skipped++
			} else {
				r.Errors++
			}
			return nil
		}
		if p == root {
			return nil
		}
		inf, er := d.Info()
		if er != nil {
			r.Skipped++
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !safe(inf) || inf.Mode()&os.ModeSymlink != 0 {
			r.Skipped++
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if strings.EqualFold(d.Name(), "System Volume Information") || strings.EqualFold(d.Name(), "$RECYCLE.BIN") {
				return filepath.SkipDir
			}
			return nil
		}
		if !inf.Mode().IsRegular() || inf.Size() == 0 {
			return nil
		}
		f, er := os.Open(p)
		if er != nil {
			if errors.Is(er, fs.ErrPermission) {
				r.Skipped++
			} else {
				r.Errors++
			}
			return nil
		}
		max := min(each, capBytes-r.Bytes)
		var bytesRead int
		var took time.Duration
		var readErr error
		for bytesRead < max {
			t := time.Now()
			n, err := io.ReadFull(f, buf[:min(len(buf), max-bytesRead)])
			took += time.Since(t)
			bytesRead += n
			r.Bytes += n
			total("Чета избрани файлове, без запис върху носителя")
			if err != nil {
				if err != io.EOF && err != io.ErrUnexpectedEOF {
					readErr = err
				}
				break
			}
			if time.Now().After(due) {
				r.Limited = true
				break
			}
		}
		f.Close()
		if readErr != nil {
			r.Errors++
			return nil
		}
		if bytesRead == 0 {
			r.Skipped++
			return nil
		}
		r.Files++
		if bytesRead >= 16*1024 && took > 0 {
			r.Points = append(r.Points, speedPoint{float64(bytesRead) / (1024 * 1024) / took.Seconds(), bytesRead})
		}
		total("Чета избрани файлове, без запис върху носителя")
		return nil
	})
	if e == stop {
		e = nil
	}
	total("Подготвям резултата")
	return r, e
}
