package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Örnekler uydurmadır, gerçek hasta bilgisi içermez.

func satir(v ...string) string {
	return "<TR><TD noWrap>" + strings.Join(v, "</TD><TD noWrap>") + "</TD></TR>\r\n"
}

func TestReceteSayfasi(t *testing.T) {
	tcSecret = make([]byte, 32)
	sel := `<SELECT size=1><OPTION value=3>Günde</OPTION><OPTION value=4 selected>Haftada</OPTION></SELECT>`
	s := `<SCRIPT>var a="<b>8699578010690";</SCRIPT><TABLE>` + satir("Reçete Sahibi T.C. (*)", ":", "<INPUT value=12345678901>") +
		satir("Reçete Sahibi Adı/Soy.", ": <SPAN>AYŞE&nbsp;</SPAN><SPAN>ÖRNEK</SPAN>") + `</TABLE><DIV style="DISPLAY: none"><DIV>8699999999999</DIV>gizli</DIV><TABLE>` +
		satir(`<INPUT type=checkbox value=on><INPUT value=8699578010690>`, `<INPUT value=2> / <INPUT value=1>`+sel+` / <INPUT value=1> x <INPUT value="1,0">`, "ÖRNEK 2,5 MG 100 TB", "152,63", "0,00", "04.05", "21/03/2027", "yok") + "</TABLE>"
	d := htmlLeaves(s)
	r := rowsDoc(d)
	if len(r) != 1 || r[0] != "8699578010690\t2\t/\t1\tHaftada\t/\t1\tx\t1,0\tÖRNEK 2,5 MG 100 TB\t152,63\t0,00\t04.05\t21/03/2027\tyok" {
		t.Fatalf("%q", r)
	}
	if w := patientDoc(d); !strings.HasPrefix(w, "AYŞE ÖRNEK\x01f") || strings.Contains(w, "12345678901") {
		t.Fatalf("%q", w)
	}
}

func TestRaporSayfasi(t *testing.T) {
	tcSecret = make([]byte, 32)
	s := `<P>Hak Sahibi Bilgileri</P><TABLE>` + satir("T.C. Kimlik No", ":", "12345678****") + `</TABLE><B>Tanı Bilgileri</B><TABLE>` + satir("N40", "13/05/2026", "13/05/2027") +
		`</TABLE><B>Doktor Bilgileri</B><B>Rapor Etkin Madde Bilgileri</B><TABLE>` + satir("SGKFRL", "TAMSULOSIN HCL", "Ağızdan katı", "Günde 1 x 1.0 Adet") + `</TABLE><DIV>19:45</DIV>`
	r := reportDoc(htmlLeaves(s))
	if !strings.Contains(r, "TAMSULOSIN") || !strings.Contains(r, "k"+tcKey("12345678")) || strings.Contains(r, "19:45") {
		t.Fatal(r)
	}
}

func TestSatisEkrani(t *testing.T) {
	g := joinRows([]cell{{0, 100, 300, 130, "pnlBilgi"}, {310, 105, 400, 125, "8699578010690"}, {0, 200, 900, 220, "Satır 1"}, {10, 200, 100, 220, "8699543010021"}, {105, 200, 109, 220, "Seçili değil"}, {110, 200, 300, 220, "ÖRNEK 25 MG"}})
	if len(g) != 1 || g[0] != "8699543010021\tÖRNEK 25 MG" {
		t.Fatalf("%q", g)
	}
}

func TestBozukSayfa(t *testing.T) {
	for _, x := range []string{"", "<", "<a", "<!--", "<select><option>", "<input value=", `<div style="display:none"><p>`, "<script>x", "İ<P>İI</P>"} {
		htmlLeaves(x)
	}
}

func TestGuncelleme(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	yeni := []byte("MZ yeni program")
	tag, sum := "s999", ""
	h := sha256.Sum256(yeni)
	iyi := "sha256:" + hex.EncodeToString(h[:])
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exe" {
			w.Write(yeni)
			return
		}
		if r.URL.Path == "/repos/a/b/releases" { // ön sürümler
			f := []any{map[string]string{"name": "EczaKalfa.exe", "browser_download_url": srv.URL + "/exe", "digest": iyi}}
			json.NewEncoder(w).Encode([]any{map[string]any{"tag_name": "s1002", "draft": true, "assets": f}, map[string]any{"tag_name": "s1000", "assets": f}, map[string]any{"tag_name": "s1001", "prerelease": true, "assets": f}, map[string]any{"tag_name": "s1003", "assets": []any{}}, map[string]any{"tag_name": "deneme"}})
			return
		}
		if r.URL.Path != "/repos/a/b/releases/latest" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": []any{map[string]string{"name": "EczaKalfa.exe", "browser_download_url": srv.URL + "/exe", "digest": sum}}})
	}))
	defer srv.Close()
	eskiRepo, eskiAPI := repo, apiBase
	defer func() { repo, apiBase, inen = eskiRepo, eskiAPI, surum }()
	oku := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	repo, apiBase = "", srv.URL
	if n, err := guncelle(); n != 0 || err != nil {
		t.Fatal("depo yokken denetlememeli")
	}
	repo = "a/b"
	to := installedPath()
	if _, err := guncelle(); err == nil {
		t.Fatal("kurulu değilken kurmamalı")
	}
	os.MkdirAll(filepath.Dir(to), 0o755)
	os.WriteFile(to, []byte("MZ eski"), 0o755)
	for _, k := range []string{"", "sha256:" + strings.Repeat("0", 64)} {
		if sum = k; true {
			if _, err := guncelle(); err == nil || oku(to) != "MZ eski" {
				t.Fatal("doğrulanmayan dosya kuruldu")
			}
		}
	}
	sum = iyi
	tag = fmt.Sprint("s", surum)
	if n, err := guncelle(); n != 0 || err != nil {
		t.Fatal("aynı sürüm yeniden kurulmamalı", n, err)
	}
	tag = "s999"
	if n, err := guncelle(); n != 999 || err != nil || oku(to) != string(yeni) || oku(versionFile()) != "999" || oku(to+".eski") != "MZ eski" {
		t.Fatal(n, err, oku(to))
	}
	if n, _ := guncelle(); n != 0 {
		t.Fatal("ikinci kez indirmemeli")
	}
	cfg.Erken = true
	n, err := guncelle()
	cfg.Erken = false
	if n != 1001 || err != nil || oku(versionFile()) != "1001" {
		t.Fatal("ön sürüm", n, err)
	}
	if n, _ := guncelle(); n != 0 {
		t.Fatal("eski sürüme dönmemeli")
	}
	repo = "yok/yok"
	if n, err := guncelle(); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}

func TestAdDegisikligi(t *testing.T) {
	d := t.TempDir()
	if g := dataDir(d); g != filepath.Join(d, "EczaKalfa") || fileExists(g) {
		t.Fatal(g)
	}
	for _, a := range eskiAdlar {
		d := t.TempDir()
		os.MkdirAll(filepath.Join(d, a[0]), 0o700)
		os.WriteFile(filepath.Join(d, a[0], "kayitlar.json"), []byte(`{"name":"X"}`), 0o600)
		g := dataDir(d)
		if b, _ := os.ReadFile(filepath.Join(g, "kayitlar.json")); g != filepath.Join(d, "EczaKalfa") || string(b) != `{"name":"X"}` || fileExists(filepath.Join(d, a[0])) {
			t.Fatal(a, g, string(b))
		}
	}
}

func TestSatisHizi(t *testing.T) {
	if !isSale([]string{"8699543010021\tÖRNEK 25 MG\t1\t45,90"}) || isSale([]string{"8699543010021\tÖRNEK\t2 x 1"}) || isSale([]string{"8699543010021\t1\t/\t1\tGünde\t/\t2\tx\t1"}) {
		t.Fatal("satış ayrımı")
	}
	w, h := 640, 160
	px := make([]uint32, w*h)
	a := tiles(px, w, h)
	for y := 20; y < 34; y++ {
		px[y*w+100] = 0xffffff // imleç
	}
	if changed(a, tiles(px, w, h)) {
		t.Fatal("imleç değişiklik sayıldı")
	}
	for x := 0; x < w; x += 3 {
		px[50*w+x] = 0xffffff // yeni satır
	}
	if !changed(a, tiles(px, w, h)) || !changed(a, nil) || !changed(nil, a) {
		t.Fatal("yeni satır görülmedi")
	}
	var p pace
	t0 := time.Unix(1000, 0)
	if r, f := p.due(t0, a, true, time.Hour); !r || !f {
		t.Fatal("ilk okuma")
	}
	p.done(t0, t0.Add(400*time.Millisecond), a)
	at := func(ms int, fp []uint32) string {
		r, f := p.due(p.end.Add(time.Duration(ms)*time.Millisecond), fp, true, time.Hour)
		return fmt.Sprint(r, f)
	}
	b := tiles(px, w, h)
	if x := at(1500, a) + at(300, b) + at(900, b) + at(5000, a) + at(60000, a); x != "false falsefalse falsetrue falsefalse falsetrue false" {
		t.Fatal(x)
	}
	p.done(t0, t0.Add(20*time.Millisecond), a) // satış ekranı hızlı okunur
	if x := at(1500, a) + at(300, b) + at(5000, a) + at(15000, a); x != "false falsetrue falsefalse falsetrue true" {
		t.Fatal(x)
	}
	if !covers([4]int32{0, 0, 100, 100}, [4]int32{0, 0, 100, 150}) || covers([4]int32{0, 0, 40, 100}, [4]int32{0, 0, 100, 100}) {
		t.Fatal("örtme")
	}
	if x := shot(0, 0, 200, 100); len(x) != 4*7 {
		t.Fatal("ekran özeti alınamadı", len(x))
	}
}

func TestKaldir(t *testing.T) {
	l, a := t.TempDir(), t.TempDir()
	testKlasor = t.TempDir()
	defer func() { testKlasor = "" }()
	os.WriteFile(deskLink(), nil, 0o644)
	t.Setenv("LOCALAPPDATA", l)
	t.Setenv("APPDATA", a)
	if uninstall() == nil {
		t.Fatal("kurulu değilken hata vermeli")
	}
	os.MkdirAll(filepath.Dir(installedPath()), 0o755)
	os.WriteFile(installedPath(), []byte("MZ"), 0o755)
	os.WriteFile(filepath.Join(l, "baska.txt"), nil, 0o644)
	d := filepath.Join(a, "EczaKalfa")
	os.MkdirAll(d, 0o700)
	if err := uninstall(); err != nil || fileExists(deskLink()) || fileExists(filepath.Dir(installedPath())) || !fileExists(d) || !fileExists(filepath.Join(l, "baska.txt")) {
		t.Fatal("kaldırma", err)
	}
	wipeData(a) // kendi klasörü dışında hiçbir şeyi silmemeli
	wipeData("")
	if !fileExists(d) {
		t.Fatal("üst klasör silindi")
	}
	wipeData(d)
	if fileExists(d) || !fileExists(a) {
		t.Fatal("kayıtlar silinmedi")
	}
}

func TestReceteNo(t *testing.T) {
	tcSecret = make([]byte, 32)
	kisi := satir("Reçete Sahibi T.C. (*)", ":", "<INPUT value=12345678901>") + satir("Reçete Sahibi Adı/Soy.", ": <SPAN>AYŞE&nbsp;</SPAN><SPAN>ÖRNEK</SPAN>")
	for _, x := range [][2]string{
		{satir("Reçete No", ":", "3AB12CD") + satir("Reçete Tarihi", ":", "<INPUT value='05/12/2026'>"), "\x01r3AB12CD\x01t2026-12-05"},
		{satir("E-Reçete No : 1ZX98QW"), "\x01r1ZX98QW"},
		{satir("E-Reçete No", ":", "1ZX98QW") + satir("Reçete No", ":", "3AB12CD"), "\x01r1ZX98QW\x01m3AB12CD"},
		{satir("Reçete No", ":", "") + satir("Reçete Türü", "Normal"), ""}, // boş alan komşu etiketi numara sanmasın
	} {
		w := patientDoc(htmlLeaves("<TABLE>" + kisi + x[0] + "</TABLE>"))
		if !strings.HasPrefix(w, "AYŞE ÖRNEK\x01f") {
			t.Fatalf("%q", w)
		}
		if i := strings.Index(w, "\x01k"); w[i+2+24:] != x[1] {
			t.Fatalf("%q, beklenen %q", w[i+26:], x[1])
		}
	}
}

func TestHekimVeYas(t *testing.T) {
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	for _, x := range []struct {
		s, b string
		y    int
	}{
		{satir("Doktor Branşı", ":", "Üroloji") + satir("Doğum Tarihi", ":", "30/12/1960"), "Üroloji", 65},
		{satir("Branş Kodu", ":", "1700 - Kadın Hastalıkları ve Doğum") + satir("Yaşı : 34"), "Kadın Hastalıkları ve Doğum", 34},
		{satir("Hekim Branşı", ":", "<SELECT><OPTION>Seçiniz</OPTION><OPTION selected>Çocuk Sağlığı ve Hastalıkları</OPTION></SELECT>"), "Çocuk Sağlığı ve Hastalıkları", -1},
		{satir("Doktor Branşı", ":", "") + satir("Reçete Türü", "Normal"), "", -1},
	} {
		d := htmlLeaves("<TABLE>" + x.s + "</TABLE>")
		if b, y := hekimDali(d), hastaYasi(d, now); b != x.b || y != x.y {
			t.Fatalf("%q %d, beklenen %q %d", b, y, x.b, x.y)
		}
	}
}

func TestHastaEkrani(t *testing.T) {
	tcSecret = make([]byte, 32)
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	s := "<TABLE>" + satir("T.C. Kimlik No", ":", "12345678901") + satir("Adı Soyadı", ":", "AYŞE ÖRNEK") + satir("Doğum Tarihi", ":", "01/02/1950") +
		satir("Reçete Tarihi", "Barkod", "İlaç Adı", "Adet") + satir("05/11/2026", "8699578010690", "GİZLİ İLAÇ 20 MG", "2") + "</TABLE>"
	d := htmlLeaves(s)
	h := hastaDoc(d, "AYŞE ÖRNEK", now)
	if h != `{"tc":["f`+tcKey("12345678901")+`"],"yas":76,"ad":true}` {
		t.Fatal(h)
	}
	if x := hastaDoc(d, "BAŞKA BİRİ", now); !strings.Contains(x, `"ad":false`) || strings.Contains(x, "1950") {
		t.Fatal(x)
	}
	if hastaDoc(htmlLeaves("<TABLE>"+satir("Doğum Tarihi", ":", "01/02/1950")+"</TABLE>"), "AYŞE ÖRNEK", now) != "" {
		t.Fatal("hastası belli olmayan yaş alındı")
	}
	z := duzen(d)
	for _, g := range []string{"AYŞE", "ÖRNEK", "123456", "1950", "2026", "GİZLİ", "8699", "20"} {
		if strings.Contains(z, g) {
			t.Fatalf("%s gizlenmedi: %s", g, z)
		}
	}
	if !strings.Contains(z, "Doğum Tarihi") || !strings.Contains(z, "Barkod | İlaç Adı | Adet") {
		t.Fatal(z)
	}
	t.Log(z)
}

func TestIlacGecmisi(t *testing.T) {
	tcSecret = make([]byte, 32)
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	s := "<TABLE>" + satir("T.C. Kimlik No", ":", "12345678901") + satir("Doğum Tarihi", ":", "01/02/1950") +
		satir("3ABCDE1", "DENEME 60 MG ENJ (1 KORUMALI ENJEKTOR)(8699862950251)", "30/11/2026", "01/12/2026", "30/05/2027", "1", "6 Ayda 1 x 1.0", "20.02 - 100000000") +
		satir("3ABCDE2", "DENEME 10 MG.30 TABLET(8699543010618)", "14/12/2026", "14/12/2026", "14/03/2027", "3", "Günde 1 x 1.0", "") + "</TABLE>"
	d := htmlLeaves(s)
	g := gecmisDoc(d)
	if len(g) != 2 || g[0] != (gecSatir{"3ABCDE1", "8699862950251", "DENEME 60 MG ENJ (1 KORUMALI ENJEKTOR)", "2026-12-01", "2027-05-30", "1"}) || g[1].Kut != "3" || g[1].No != "3ABCDE2" {
		t.Fatalf("%+v", g)
	}
	h := hastaDoc(d, "", now)
	if strings.Count(h, `"f`) != 1 || !strings.Contains(h, `"yas":76`) || strings.Contains(h, "12345678901") {
		t.Fatal(h)
	}
	if gecmisDoc(htmlLeaves("<TABLE>"+satir("8699543010618", "3", "/", "1", "Günde", "/", "1", "x", "1,0", "DENEME 10 MG.30 TABLET", "14/12/2026")+"</TABLE>")) != nil {
		t.Fatal("reçete geçmiş sanıldı")
	}
}

func TestDugmeler(t *testing.T) {
	s := cell{0, 100, 1000, 900, ""}
	i := cell{10, 200, 90, 220, ""}
	x := dugmeler([]dugme{{50000, "İlaç Geçmişi", "", i}, {50005, "Rapor", "javascript:x()", i}, {50000, "Yer imi", "", cell{10, 20, 90, 40, ""}}, {50005, "3ABCDE1", "", i}, {50005, "AYŞE ÖRNEK", "", i}}, s, "AYŞE ÖRNEK\x01fabc")
	if x != "İlaç Geçmişi [düğme] | Rapor [bağlantı, betik]" {
		t.Fatal(x)
	}
}

func TestIndirilen(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	defer func() { inen = surum }()
	d := t.TempDir()
	exe := func(n string) []byte { return []byte("MZ..." + surumIzi + n + ";...") }
	yaz := func(ad string, b []byte) { os.WriteFile(filepath.Join(d, ad), b, 0o644) }
	yaz("baska.exe", exe("950"))
	yaz("EczaKalfa-1.exe", exe("1"))
	yaz("EczaKalfa.exe", []byte("MZ izsiz"))
	if p, n := indirilen(d); p != "" || n != 0 {
		t.Fatal(p, n)
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("EczaKalfa.exe")
	w.Write(exe("901"))
	z.Close()
	yaz("EczaKalfa (2).zip", b.Bytes())
	yaz("EczaKalfa.zip", []byte("yarım inen"))
	if p, n := indirilen(d); n != 901 || filepath.Base(p) != "EczaKalfa (2).zip" {
		t.Fatal(p, n)
	}
	to := installedPath()
	os.MkdirAll(filepath.Dir(to), 0o755)
	os.WriteFile(to, []byte("MZ eski"), 0o755)
	if err := indirileniKur(d); err != nil {
		t.Fatal(err)
	}
	if k, _ := os.ReadFile(to); string(k) != string(exe("901")) {
		t.Fatal(string(k))
	}
	if _, n := indirilen(d); n != 0 {
		t.Fatal("aynı sürüm yeniden önerildi")
	}
	if n := dosyaSurumu([]byte("MZ" + surumDamga)); n != surum {
		t.Fatal("surumDamga ile surum aynı değil", n)
	}
}

func TestGunlukYedek(t *testing.T) {
	eski := dir
	defer func() { dir = eski }()
	dir = t.TempDir()
	g := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		gunlukYedek([]byte(fmt.Sprintf(`{"n":%d}`, i)), g.AddDate(0, 0, i))
	}
	l, _ := filepath.Glob(filepath.Join(dir, "yedekler", "*"))
	if len(l) != yedekGun || filepath.Base(l[0]) != "kayitlar-2026-12-23.json" {
		t.Fatal(l)
	}
	os.WriteFile(filepath.Join(dir, "kayitlar.json"), []byte("bozuk{"), 0o600)
	if b := readJSON("kayitlar.json"); string(b) != `{"n":9}` {
		t.Fatal(string(b))
	}
}

func TestProgramTanit(t *testing.T) {
	ed, ec := dir, cfg
	defer func() { dir, cfg = ed, ec }()
	dir, cfg.Prog = t.TempDir(), nil
	for _, x := range []string{"TEBEOS.exe", "Eczanem.exe", "WinEczane.exe", "Botanik.exe"} {
		if !watched("Satış", x) {
			t.Error(x, "izlenmiyor")
		}
	}
	if watched("Eczanem forum", "msedge.exe") || watched("x", "BaskaProg.exe") || !watched("Medula Eczane", "chrome.exe") {
		t.Error("yanlış izleme")
	}
	if !strings.HasPrefix(tanit("msedge.exe"), "!") || !strings.HasPrefix(tanit(""), "!") || tanit("BaskaProg.exe") != "BaskaProg.exe" || tanit("BASKAPROG.EXE") != "BASKAPROG.EXE" || len(cfg.Prog) != 1 || !watched("x", "baskaprog.exe") {
		t.Error(cfg.Prog)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "ayar.json")); !strings.Contains(string(b), "BaskaProg.exe") {
		t.Error("kaydedilmedi")
	}
}
