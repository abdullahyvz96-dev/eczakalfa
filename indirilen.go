// İndirilenler klasörüne konan yeni sürümü bulur, onay verilince kurulu programın yerine koyup yeniden açar.
package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

const surumIzi = "ECZAKALFA-SURUM:"

// surumDamga: dosyayı açmadan sürümünü anlamak için. main.go’daki surum ile aynı olmalı, test denetler.
var surumDamga = "ECZAKALFA-SURUM:83;"

var (
	idIndir   = syscall.GUID{Data1: 0x374DE290, Data2: 0x123F, Data3: 0x4565, Data4: [8]byte{0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B}}
	indirAd   = regexp.MustCompile(`(?i)^EczaKalfa[-_ ()0-9]*\.(zip|exe)$`)
	surumRe   = regexp.MustCompile(surumIzi + `(\d{1,5});`)
	indirOnce = map[string]int{} // dosya, boyut ve tarih -> sürüm
)

// dosyaSurumu: program dosyasının içindeki sürüm numarası, bizim değilse 0.
func dosyaSurumu(b []byte) int {
	if len(b) < 2 || string(b[:2]) != "MZ" {
		return 0
	}
	if m := surumRe.FindSubmatch(b); m != nil {
		n, _ := strconv.Atoi(string(m[1]))
		return n
	}
	return 0
}

// programOku: exe'yi ya da zip içindeki EczaKalfa.exe'yi okur.
func programOku(p string) ([]byte, error) {
	const enCok = 80 << 20
	if s, err := os.Stat(p); err != nil || s.Size() > enCok {
		return nil, errors.New("dosya okunamadı")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	if len(b) > 2 && string(b[:2]) == "MZ" {
		return b, nil
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		if f.Name == "EczaKalfa.exe" {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			return io.ReadAll(io.LimitReader(r, enCok))
		}
	}
	return nil, errors.New("program bulunamadı")
}

// indirilen: klasördeki bu programdan yeni en yüksek sürüm.
func indirilen(klasor string) (string, int) {
	yol, en := "", max(surum, inen)
	if klasor == "" {
		return "", 0
	}
	l, _ := os.ReadDir(klasor)
	for _, e := range l {
		i, err := e.Info()
		if err != nil || e.IsDir() || !indirAd.MatchString(e.Name()) {
			continue
		}
		k := e.Name() + "|" + strconv.FormatInt(i.Size(), 10) + "|" + i.ModTime().String()
		n, ok := indirOnce[k]
		if !ok {
			b, err := programOku(filepath.Join(klasor, e.Name()))
			if err == nil {
				n = dosyaSurumu(b)
			}
			indirOnce[k] = n
		}
		if n > en {
			yol, en = filepath.Join(klasor, e.Name()), n
		}
	}
	if yol == "" {
		return "", 0
	}
	return yol, en
}

// indirileniKur: bulunan sürümü kurulu programın yerine koyar.
func indirileniKur(klasor string) error {
	updMu.Lock()
	defer updMu.Unlock()
	yol, n := indirilen(klasor)
	if yol == "" {
		return errors.New("indirilen yeni sürüm bulunamadı")
	}
	b, err := programOku(yol)
	if err != nil || dosyaSurumu(b) != n {
		return errors.New("indirilen dosya okunamadı")
	}
	to := installedPath()
	if !fileExists(to) {
		if err := install(); err != nil {
			return err
		}
	}
	return yerlestir(b, n)
}

// yenidenAc: kurulu yeni sürümü başlatır; o da bu pencereyi kapatıp yerine geçer.
func yenidenAc() error { return exec.Command(installedPath()).Start() }

func indirLoop() {
	for {
		time.Sleep(15 * time.Second)
		updMu.Lock()
		_, n := indirilen(folder(&idIndir))
		updMu.Unlock()
		if n > 0 {
			send("inmis", strconv.Itoa(n))
		}
	}
}
