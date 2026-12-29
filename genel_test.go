package main

import (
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
