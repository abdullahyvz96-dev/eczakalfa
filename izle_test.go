package main

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

func TestAgir(t *testing.T) {
	res := func(k uint32) []uint32 {
		o := make([]uint32, 40)
		for i := range o {
			o[i] = k
		}
		return o
	}
	n := time.Now()
	yeni := func() *pace {
		return &pace{end: n.Add(-6 * time.Second), onda: n, took: 400 * time.Millisecond, seen: res(1), son: res(1)}
	}
	oku := func(p *pace, ms int, k uint32, onde bool, yazma time.Duration) bool {
		r, _ := p.due(n.Add(time.Duration(ms)*time.Millisecond), res(k), onde, yazma)
		return r
	}
	p := yeni()
	if oku(p, 0, 1, true, time.Hour) {
		t.Error("değişmeyen sayfa okundu")
	}
	if oku(p, 300, 2, true, time.Hour) || oku(p, 500, 3, true, time.Hour) {
		t.Error("yüklenirken okundu")
	}
	if !oku(p, 700, 3, true, time.Hour) {
		t.Error("durulunca okunmadı")
	}
	p = yeni()
	for i := 0; i < 5; i++ {
		oku(p, i*200, uint32(10+i), true, time.Hour)
	}
	if !oku(p, 1300, 99, true, time.Hour) {
		t.Error("sürekli oynayan sayfa hiç okunmadı")
	}
	p = yeni()
	p.end = n.Add(-2 * time.Second)
	oku(p, 0, 2, true, 0)
	if oku(p, 200, 2, true, 100*time.Millisecond) {
		t.Error("yazarken okundu")
	}
	p = yeni() // EczaKalfa öndeyken Medula okunmaz
	if oku(p, 9000, 2, false, time.Hour) || !p.uyuyor(n.Add(9*time.Second), false) {
		t.Error("arkadaki pencere okundu")
	}
	oku(p, 9500, 2, true, time.Hour)
	if !oku(p, 9800, 2, true, time.Hour) {
		t.Error("öne gelince okunmadı")
	}
	// görüntü yeni, metin eski: tıklamadan sonra iki kez daha bakılır
	p = yeni()
	p.done(n.Add(-400*time.Millisecond), n, res(2))
	p.ayni(n, time.Second)
	if oku(p, 500, 2, true, time.Hour) || !oku(p, 900, 2, true, time.Hour) {
		t.Error("eski metin yeniden okunmadı")
	}
	p.done(n.Add(900*time.Millisecond), n.Add(1300*time.Millisecond), res(2))
	p.ayni(n.Add(1300*time.Millisecond), 2*time.Second)
	if !oku(p, 3000, 2, true, time.Hour) {
		t.Error("ikinci kez bakılmadı")
	}
	p.done(n.Add(3*time.Second), n.Add(3400*time.Millisecond), res(2))
	p.ayni(n.Add(3400*time.Millisecond), 4*time.Second)
	if oku(p, 9000, 2, true, time.Hour) {
		t.Error("durmadan okuyor")
	}
	p = yeni()
	p.ayni(n, time.Minute) // kaydırma: tıklama yok
	if !p.teyit.IsZero() {
		t.Error("kaydırınca yeniden okundu")
	}
}

func TestOlay(t *testing.T) {
	olayL, olaySn = nil, ""
	for i := 0; i < 3; i++ {
		olay("aynı")
	}
	for i := 0; i < 100; i++ {
		olay("olay %d", i)
	}
	if x := olaylar(); strings.Count(x, "\n") != 79 || !strings.HasSuffix(x, "olay 99") {
		t.Error(x)
	}
	olayL, olaySn = nil, ""
	olay("a")
	olay("a")
	if x := olaylar(); !strings.HasSuffix(x, "a (2 kez)") {
		t.Error(x)
	}
}

func TestListeEtkenMadde(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("xl/worksheets/sheet1.xml")
	h := func(v ...string) (s string) {
		for _, x := range v {
			s += `<c t="inlineStr"><is><t>` + x + `</t></is></c>`
		}
		return "<row>" + s + "</row>"
	}
	io.WriteString(w, "<worksheet><sheetData>"+h("İlaç Adı", "Barkod", "ATC Kodu", "ATC Adı", "Firma Adı")+h("ORNEK 10 MG TABLET", "8699543030001", "M04AA03", "febuxostat", "X")+h("ORNEK IKI", "8699543030002", "C09D", "grup adi", "X")+"</sheetData></worksheet>")
	z.Close()
	d, err := parseXLSX(b.Bytes())
	if err != nil || len(d) != 2 || d[0].E != "febuxostat" || d[1].E != "" {
		t.Error(d, err)
	}
}

// Tıklama yokken ekrana seyrek, tıklamadan sonra sık bakılır.
func TestBakisSikligi(t *testing.T) {
	n := time.Now()
	say := func(tik, bos time.Duration) (c int) {
		p := &pace{end: n, took: 400 * time.Millisecond}
		for ms := 0; ms < 60000; ms += 300 {
			x := n.Add(time.Duration(ms) * time.Millisecond)
			if p.bakilsin(x, tik, bos) {
				p.bakt = x
				c++
			}
		}
		return
	}
	a, b, c := say(time.Second, 0), say(time.Minute, 0), say(time.Minute, time.Minute)
	t.Log("dakikada bakış: tıklarken", a, "okurken", b, "boşta", c)
	if a != 200 || b > 30 || c > 15 {
		t.Error(a, b, c)
	}
	// kaydırma gibi tıklamasız değişiklikte ağır okuma 10 saniyeye yayılır, tıklamada hemen yapılır
	k := []uint32{1, 1, 1, 1, 1, 1}
	y := []uint32{2, 2, 2, 2, 2, 2}
	p := &pace{end: n.Add(-6 * time.Second), onda: n, took: 400 * time.Millisecond, seen: k, son: y, tik: n.Add(-time.Minute)}
	if r, _ := p.due(n, y, true, time.Hour); r {
		t.Error("kaydırınca okundu")
	}
	if r, _ := p.due(n.Add(5*time.Second), y, true, time.Hour); !r {
		t.Error("tıklamasız değişiklik hiç okunmadı")
	}
	p = &pace{end: n.Add(-6 * time.Second), onda: n, took: 400 * time.Millisecond, seen: k, son: y, tik: n.Add(-time.Second)}
	if r, _ := p.due(n, y, true, time.Hour); !r {
		t.Error("tıklayınca okunmadı")
	}
}
