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
	Taslak bool   `json:"draft"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

// yeniSurum: yayımlanmış son sürüm. Ön sürümler "latest" yanıtında yer almaz; erken açıksa onlar da sayılır.
func yeniSurum(c *http.Client, erken bool) (n int, url, sum string, err error) {
	u := "/releases/latest"
	if erken {
		u = "/releases?per_page=20"
	}
	r, err := c.Get(apiBase + "/repos/" + repo + u)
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
	d := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	var ys []yayin
	if erken {
		err = d.Decode(&ys)
	} else {
		ys = make([]yayin, 1)
		err = d.Decode(&ys[0])
	}
	if err != nil {
		return 0, "", "", errors.New("güncelleme bilgisi okunamadı")
	}
	for _, y := range ys {
		k, e := strconv.Atoi(strings.TrimPrefix(y.Tag, "s"))
		if e != nil {
			if !erken {
				return 0, "", "", errors.New("güncelleme bilgisi okunamadı")
			}
			continue
		}
		dosya := false
		for _, a := range y.Assets {
			if a.Name == "EczaKalfa.exe" {
				dosya = true
				if k > n && !y.Taslak {
					n, url, sum = k, a.URL, strings.TrimPrefix(a.Digest, "sha256:")
				}
			}
		}
		if !dosya && !erken {
			return 0, "", "", errors.New("yayında program dosyası yok")
		}
	}
	return n, url, sum, nil
}

// guncelle: yeni sürüm varsa indirir, özetini doğrular ve kurulu kopyanın yerine koyar. Açık olan pencere etkilenmez.
func guncelle() (int, error) {
	if !repoOK.MatchString(repo) {
		return 0, nil
	}
	updMu.Lock()
	defer updMu.Unlock()
	mu.Lock()
	erken := cfg.Erken
	mu.Unlock()
	c := &http.Client{Timeout: 5 * time.Minute}
	n, url, sum, err := yeniSurum(c, erken)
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
	return n, yerlestir(b, n)
}

// yerlestir: yeni dosyayı kurulu programın yerine koyar.
func yerlestir(b []byte, n int) error {
	to := installedPath()
	if err := os.WriteFile(to+".yeni", b, 0o755); err != nil {
		return errors.New("yeni sürüm yazılamadı")
	}
	os.Remove(to + ".eski")
	if err := os.Rename(to, to+".eski"); err != nil { // Windows çalışan programın adını değiştirmeye izin verir
		return errors.New("yeni sürüm kurulamadı")
	}
	if err := os.Rename(to+".yeni", to); err != nil {
		os.Rename(to+".eski", to)
		return errors.New("yeni sürüm kurulamadı")
	}
	os.WriteFile(versionFile(), []byte(strconv.Itoa(n)), 0o644)
	inen = n
	return nil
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
		mu.Lock()
		ara := 6 * time.Hour
		if cfg.Erken {
			ara = time.Hour
		}
		mu.Unlock()
		time.Sleep(ara)
	}
}
