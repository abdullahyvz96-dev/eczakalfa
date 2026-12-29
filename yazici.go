// Etiket yazıcısını hatırlama: kullanıcı yazıcıyı bir kez tarayıcının yazdırma penceresinde seçer,
// o seçim saklanır ve sonraki yazdırmalar pencere açılmadan (--kiosk-printing) aynı yazıcıya gider.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	spool     = syscall.NewLazyDLL("winspool.drv")
	pEnumPrt  = spool.NewProc("EnumPrintersW")
	hold      string // yeniden açılan pencereye aktarılacak etiketler, yalnızca bellekte
	askOnce   bool   // yalnızca bir kez yazıcı penceresi göster (A5 kâğıt)
	learn     bool   // pencere kapanınca seçilen yazıcıyı kaydet
	kiosk     bool   // açık pencere sormadan yazdırıyor
	printNote string // yeniden açılınca gösterilecek bilgi
)

// printers: bu bilgisayardaki yazıcı adları.
func printers() []string {
	var need, n uint32
	pEnumPrt.Call(2|4, 0, 4, 0, 0, uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&n)))
	if need == 0 {
		return nil
	}
	b := make([]uint64, need/8+1)
	r, _, _ := pEnumPrt.Call(2|4, 0, 4, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*8), uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return nil
	}
	type info struct {
		name, server *uint16
		attr         uint32
	}
	var o []string
	for _, p := range unsafe.Slice((*info)(unsafe.Pointer(&b[0])), n) {
		if p.name != nil {
			o = append(o, utf16Ptr(p.name))
		}
	}
	return o
}

func utf16Ptr(p *uint16) string {
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

func printerOK(name string) bool {
	for _, p := range printers() {
		if strings.EqualFold(p, name) {
			return true
		}
	}
	return false
}

func prefsPath() string { return filepath.Join(dir, "pencere", "Default", "Preferences") }

// readPrefs: tarayıcı ayarları ve içindeki yazdırma tercihi bölümü. Sayılar olduğu gibi korunur.
func readPrefs() (all, sticky map[string]any, err error) {
	b, err := os.ReadFile(prefsPath())
	if err != nil {
		return nil, nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&all); err != nil || all == nil {
		return nil, nil, errors.New("tarayıcı ayarları okunamadı")
	}
	pr, _ := all["printing"].(map[string]any)
	if pr == nil {
		pr = map[string]any{}
		all["printing"] = pr
	}
	sticky, _ = pr["print_preview_sticky_settings"].(map[string]any)
	if sticky == nil {
		sticky = map[string]any{}
		pr["print_preview_sticky_settings"] = sticky
	}
	return all, sticky, nil
}

// lastPrinter: yazdırma penceresinde son seçilen yazıcı.
func lastPrinter(appState string) string {
	var s struct {
		R []struct {
			ID string `json:"id"`
		} `json:"recentDestinations"`
	}
	if json.Unmarshal([]byte(appState), &s) != nil || len(s.R) == 0 {
		return ""
	}
	return s.R[0].ID
}

func sanal(name string) bool {
	s := strings.ToLower(name)
	for _, w := range []string{"pdf", "xps", "onenote", "fax", "faks"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// learnPrinter: tarayıcı kapandıktan sonra çağrılır; seçilen yazıcıyı ve kâğıt ayarlarını saklar.
func learnPrinter() (string, error) {
	_, st, err := readPrefs()
	if err != nil {
		return "", errors.New("yazıcı seçimi okunamadı")
	}
	a, _ := st["appState"].(string)
	n := lastPrinter(a)
	switch {
	case n == "" || sanal(n):
		return "", errors.New("yazıcı seçilmemiş")
	case !printerOK(n):
		return "", errors.New("seçilen yazıcı bulunamadı")
	}
	if err := writeFile("yazici.json", []byte(a)); err != nil {
		return "", errors.New("yazıcı kaydedilemedi")
	}
	return n, nil
}

// applyPrinter: tarayıcı açılmadan önce saklanan yazıcıyı ve ayarlarını geri koyar.
func applyPrinter(name string) error {
	saved, err := os.ReadFile(filepath.Join(dir, "yazici.json"))
	if err != nil || !strings.EqualFold(lastPrinter(string(saved)), name) {
		return errors.New("kayıtlı yazıcı ayarı yok")
	}
	all, st, err := readPrefs()
	if err != nil {
		return err
	}
	if st["appState"] == string(saved) {
		return nil
	}
	st["appState"] = string(saved)
	var o bytes.Buffer
	e := json.NewEncoder(&o)
	e.SetEscapeHTML(false)
	if err := e.Encode(all); err != nil {
		return err
	}
	t := prefsPath() + ".yeni"
	if err := os.WriteFile(t, bytes.TrimSpace(o.Bytes()), 0o600); err != nil {
		return err
	}
	return os.Rename(t, prefsPath())
}

// setupPrint: pencere açılmadan hemen önce. Sormadan yazdırılıp yazdırılmayacağını belirler.
func setupPrint() {
	kaydet := false
	defer func() {
		mu.Unlock()
		if kaydet {
			saveCfg()
		}
	}()
	mu.Lock()
	if learn {
		learn = false
		if n, err := learnPrinter(); err != nil {
			printNote = "Yazıcı kaydedilemedi: " + err.Error() + ". Bir kez daha yazdırıp yazıcıyı seçin."
		} else {
			cfg.Printer, cfg.Silent, cfg.Ask = n, true, false
			printNote = n + " kaydedildi. Bundan sonra Yazdır’a basınca sormadan buradan çıkar."
			kaydet = true
		}
	}
	kiosk = cfg.Silent && !askOnce
	if kiosk && cfg.Printer != "" {
		if !printerOK(cfg.Printer) {
			kiosk = false
			printNote = "Kayıtlı yazıcı (" + cfg.Printer + ") bulunamadı. Yazdırırken yazıcıyı yeniden seçin."
		} else if applyPrinter(cfg.Printer) != nil {
			kiosk = false
			printNote = "Kayıtlı yazıcı ayarı okunamadı. Yazdırırken yazıcıyı yeniden seçin."
		}
	}
}
