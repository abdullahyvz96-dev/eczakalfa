// Yeni sürümü GitHub'daki yayından indirir. Depo adı derlenirken verilir: -X main.repo=sahip/depo
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	repo    = ""
	apiBase = "https://api.github.com"
	repoOK  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	updMu   sync.Mutex
	inen    = surum // bu oturumda kurulan en yeni sürüm
)

type yayin struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

// yeniSurum: yayımlanmış son sürüm (ön sürümler "latest" yanıtında yer almaz).
func yeniSurum(c *http.Client) (n int, url, sum string, err error) {
	r, err := c.Get(apiBase + "/repos/" + repo + "/releases/latest")
	if err != nil {
		return 0, "", "", errors.New("internete ulaşılamadı")
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return 0, "", "", nil
	}
	if r.StatusCode != 200 {
		return 0, "", "", fmt.Errorf("güncelleme sunucusu yanıt vermedi (%d)", r.StatusCode)
	}
	var y yayin
	if json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&y) != nil {
		return 0, "", "", errors.New("güncelleme bilgisi okunamadı")
	}
	n, err = strconv.Atoi(strings.TrimPrefix(y.Tag, "s"))
	if err != nil {
		return 0, "", "", errors.New("güncelleme bilgisi okunamadı")
	}
	for _, a := range y.Assets {
		if a.Name == "EczaKalfa.exe" {
			return n, a.URL, strings.TrimPrefix(a.Digest, "sha256:"), nil
		}
	}
	return 0, "", "", errors.New("yayında program dosyası yok")
}

// guncelle: yeni sürüm varsa indirir, özetini doğrular ve kurulu kopyanın yerine koyar. Açık olan pencere etkilenmez.
func guncelle() (int, error) {
	if !repoOK.MatchString(repo) {
		return 0, nil
	}
	updMu.Lock()
	defer updMu.Unlock()
	c := &http.Client{Timeout: 5 * time.Minute}
	n, url, sum, err := yeniSurum(c)
	if err != nil || n <= inen {
		return 0, err
	}
	to := installedPath()
	if !fileExists(to) {
		return n, errors.New("önce programı bilgisayara kurun")
	}
	if len(sum) != 64 {
		return n, errors.New("indirilen dosya doğrulanamadı")
	}
	r, err := c.Get(url)
	if err != nil {
		return n, errors.New("yeni sürüm indirilemedi")
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 80<<20))
	h := sha256.Sum256(b)
	if err != nil || r.StatusCode != 200 {
		return n, errors.New("yeni sürüm indirilemedi")
	}
	if !strings.EqualFold(hex.EncodeToString(h[:]), sum) || len(b) < 2 || string(b[:2]) != "MZ" {
		return n, errors.New("indirilen dosya doğrulanamadı")
	}
	if err := os.WriteFile(to+".yeni", b, 0o755); err != nil {
		return n, errors.New("yeni sürüm yazılamadı")
	}
	os.Remove(to + ".eski")
	if err := os.Rename(to, to+".eski"); err != nil { // Windows çalışan programın adını değiştirmeye izin verir
		return n, errors.New("yeni sürüm kurulamadı")
	}
	if err := os.Rename(to+".yeni", to); err != nil {
		os.Rename(to+".eski", to)
		return n, errors.New("yeni sürüm kurulamadı")
	}
	os.WriteFile(filepath.Join(filepath.Dir(to), "surum.txt"), []byte(strconv.Itoa(n)), 0o644)
	inen = n
	return n, nil
}

func updateLoop() {
	time.Sleep(20 * time.Second)
	for {
		mu.Lock()
		on := cfg.Update
		mu.Unlock()
		if on {
			if n, err := guncelle(); err == nil && n > 0 {
				send("guncelleme", strconv.Itoa(n))
			}
		}
		time.Sleep(6 * time.Hour)
	}
}
