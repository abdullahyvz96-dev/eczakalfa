package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestYaziciAyari(t *testing.T) {
	eski := dir
	defer func() { dir = eski }()
	dir = t.TempDir()
	os.MkdirAll(filepath.Dir(prefsPath()), 0o700)
	app := `{"version":2,"recentDestinations":[{"id":"ETIKET","origin":"local"},{"id":"HP A4"}],"mediaSize":{"width_microns":60000}}`
	yaz := func(a string) {
		os.WriteFile(prefsPath(), []byte(`{"a":12345678901234567890,"b":"<&>ı","printing":{"x":1,"print_preview_sticky_settings":{"appState":`+quote(a)+`}}}`), 0o600)
	}
	if lastPrinter(app) != "ETIKET" || lastPrinter("x") != "" || !sanal("Microsoft Print to PDF") || !sanal("Save as PDF") || sanal("Xprinter XP-420B") {
		t.Fatal("yazıcı adı")
	}
	yaz(app)
	writeFile("yazici.json", []byte(app))
	yaz(strings.Replace(app, "ETIKET", "BASKA", 1))
	if err := applyPrinter("ETIKET"); err != nil {
		t.Fatal(err)
	}
	_, st, err := readPrefs()
	b, _ := os.ReadFile(prefsPath())
	if err != nil || st["appState"] != app || !strings.Contains(string(b), "12345678901234567890") || !strings.Contains(string(b), "<&>ı") {
		t.Fatal("tarayıcı ayarı bozuldu", string(b))
	}
	if applyPrinter("OLMAYAN") == nil {
		t.Fatal("başka yazıcı kabul edildi")
	}
	os.WriteFile(prefsPath(), []byte("bozuk"), 0o600)
	if applyPrinter("ETIKET") == nil {
		t.Fatal("bozuk dosya kabul edildi")
	}
	t.Log(printers())
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"` }
