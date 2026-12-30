// Hasta bilgisi ekranları (ilaç geçmişi gibi): yalnızca yaş okunur. Ad ve T.C. numarası bu dosyadan çıkmaz.
package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	gecAd  = regexp.MustCompile(`^(.{3,}?)\s*\(0?(86\d{11})\)$`)
	gecGun = regexp.MustCompile(`^(\d{2})[./-](\d{2})[./-](20\d{2})$`)
	gecNo  = regexp.MustCompile(`^[0-9A-Z]{7}$`)
	gecSay = regexp.MustCompile(`^\d{1,3}$`)
)

// gecSatir: hastanın daha önce aldığı bir ilaç.
type gecSatir struct {
	No  string `json:"n"` // reçete numarası
	Bar string `json:"b"`
	Ad  string `json:"a"`
	Gun string `json:"g"` // alındığı gün
	Bit string `json:"s"` // ilacın bittiği gün
	Kut string `json:"k"` // kutu
}

// gecmisDoc: ilaç geçmişi tablosu. Satır: reçete no, ilaç(barkod), reçete tarihi, alındığı gün, bittiği gün, kutu, doz, rapor.
// Üç tarih yan yana yalnızca bu ekranda bulunur; reçete ekranı bununla karışmaz.
func gecmisDoc(doc []leaf) []gecSatir {
	var o []gecSatir
	for i, l := range doc {
		m := gecAd.FindStringSubmatch(l.s)
		if m == nil {
			continue
		}
		s := gecSatir{Ad: m[1], Bar: m[2]}
		if i > 0 && gecNo.MatchString(doc[i-1].s) {
			s.No = doc[i-1].s
		}
		var g []string
		for j := i + 1; j < len(doc) && j <= i+5; j++ {
			if t := gecGun.FindStringSubmatch(doc[j].s); t != nil {
				g = append(g, t[3]+"-"+t[2]+"-"+t[1])
			} else if len(g) == 3 && gecSay.MatchString(doc[j].s) {
				s.Kut = doc[j].s
			} else if doc[j].s != l.s {
				break
			}
			if s.Kut != "" {
				break
			}
		}
		if s.Kut != "" {
			s.Gun, s.Bit = g[1], g[2]
			o = append(o, s)
		}
	}
	return o
}

// hastaDoc: doğum tarihi veya yaş yazan ekrandan yaşı ve hastanın T.C. özetini alır.
// T.C. yoksa yalnızca son reçetedeki hastanın adı ekranda aynen yazıyorsa o hastaya bağlar.
func hastaDoc(doc []leaf, sonAd string, now time.Time) string {
	y, gec := hastaYasi(doc, now), gecmisDoc(doc)
	if y < 0 && gec == nil {
		return ""
	}
	o := struct {
		Tc  []string   `json:"tc"`
		Yas int        `json:"yas"` // -1: yazmıyor
		Gec []gecSatir `json:"gec,omitempty"`
		Ad  bool       `json:"ad"` // son reçetedeki hastanın adı bu ekranda yazıyor
	}{Tc: []string{}, Yas: y, Gec: gec}
	gordu := map[string]bool{}
	koy := func(s string) {
		if !gordu[s] {
			gordu[s] = true
			o.Tc = append(o.Tc, s)
		}
	}
	ekle := func(s string) {
		if m := tcRe.FindStringSubmatch(s); m != nil {
			koy("f" + tcKey(m[1]))
		} else if m := tcMask.FindStringSubmatch(s); m != nil {
			koy("k" + tcKey(m[1]))
		}
	}
	for _, l := range []string{"t.c", "tc ", "tckn", "hasta t.c", "hasta tc", "kimlik no", "recete sahibi t.c"} {
		ekle(after(doc, l))
	}
	if len(o.Tc) == 0 {
		for _, l := range doc {
			ekle(l.s)
		}
	}
	if ad := strings.ToLower(plain(sonAd)); strings.Contains(ad, " ") {
		for _, l := range doc {
			if strings.Contains(" "+strings.ToLower(plain(l.s))+" ", " "+ad+" ") {
				o.Ad = true
				break
			}
		}
	}
	if len(o.Tc) == 0 && !o.Ad {
		return ""
	}
	b, _ := json.Marshal(o)
	return string(b)
}

var acikSoz = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`t.c tc tckn kimlik no numarasi hasta hastanin sahibi adi soyadi ad soyad adi/soyadi adi/soy dogum tarihi tarih tar yas yasi cinsiyet cinsiyeti erkek kadin
		ilac ilacin ilaclar ilaclari gecmisi gecmis listesi liste adet adedi kutu doz dozu periyot barkod barkodu recete receteler no eczane eczanesi tesis kodu kod doktor hekim brans bransi rapor raporu
		bitis baslangic verilis verildigi alim alinan alinis alindigi son islem durum durumu tutar fiyat fiyati toplam sira kullanim suresi sure gun gunluk gunde haftada ayda yilda etkin madde aciklama ara sorgula
		kapat geri temizle yazdir kayit kaydi bulundu bulunamadi sayfa ve ile icin var yok evet hayir secin tumu normal medula provizyon takip turu tur kapsam sigortali emekli calisan ssk bagkur x / - : | * ( )`) {
		m[w] = true
	}
	return m
}()

type dugme struct {
	typ int32
	ad  string
	url string
	r   cell
}

// dugmeler: sayfadaki düğme ve bağlantı adları. Rakam içeren ve hastanın adı geçen yazılar, tarayıcının kendi düğmeleri yazılmaz.
func dugmeler(b []dugme, sayfa cell, who string) string {
	ad, _, _ := strings.Cut(who, "\x01")
	ad = strings.ToLower(plain(ad))
	var o []string
	gordu := map[string]bool{}
	for _, x := range b {
		t := strings.Join(strings.Fields(x.ad), " ")
		if t == "" || len([]rune(t)) > 45 || strings.ContainsAny(t, "0123456789") || !sayfa.has(x.r) {
			continue
		}
		if ad != "" && strings.Contains(strings.ToLower(plain(t)), ad) {
			continue
		}
		tur := "düğme"
		if x.typ == 50005 {
			tur = "bağlantı"
			if u := strings.ToLower(x.url); strings.HasPrefix(u, "javascript") {
				tur += ", betik"
			} else if strings.HasSuffix(u, "#") {
				tur += ", #"
			} else if u != "" {
				tur += ", adres"
			}
		}
		t += " [" + tur + "]"
		if !gordu[t] && len(o) < 120 {
			gordu[t] = true
			o = append(o, t)
		}
	}
	return strings.Join(o, " | ")
}

// duzen: ekranın düzeni. Tanınan başlık sözcükleri dışındaki her harf ve rakam gizlenir.
func duzen(doc []leaf) string {
	var o []string
	for i, l := range doc {
		if i == 220 {
			break
		}
		w := strings.Fields(l.s)
		if len(w) > 12 {
			w = w[:12]
		}
		for j, x := range w {
			if acikSoz[strings.Trim(strings.ToLower(plain(x)), ".,:;()*")] {
				continue
			}
			w[j] = strings.Map(func(r rune) rune {
				switch {
				case unicode.IsDigit(r):
					return '0'
				case unicode.IsLetter(r):
					return 'a'
				}
				return r
			}, x)
		}
		o = append(o, strings.Join(w, " "))
	}
	return strings.Join(o, " | ")
}

var (
	olcumVar = regexp.MustCompile(`\bt\W{0,3}(?:skor|score|deger)|\bkmy\b|\bdexa\b|kemik (?:mineral|dansito|yogunluk|olcum)`)
	olcumSoz = regexp.MustCompile(`^(?:t|kmy|dexa|kemik|mineral|skor\w*|score|deger\w*|dansito\w*|yogunlu\w*|olcum\w*|tarih\w*|femur|total|boyun|boynu|lomber|l\d.*|t\W*skor.*|[-+=:(]*\d[\d.,/:)-]*(?:'?\w{1,4})?)[.,;:)]*$`)
)

// olcum: reçete açıklamasındaki kemik ölçümü. Yalnızca ölçümle ilgili sözcükler ve sayılar alınır.
func olcum(doc []leaf) string {
	var o []string
	for _, l := range doc {
		p := strings.ToLower(plain(l.s))
		k := olcumVar.FindStringIndex(p)
		if k == nil || len(p) > 4000 {
			continue
		}
		for _, w := range strings.Fields(p[max(0, k[0]-120):min(len(p), k[1]+160)]) {
			if olcumSoz.MatchString(w) && !longDigit.MatchString(w) {
				o = append(o, w)
			}
		}
	}
	if x := strings.Join(o, " "); len(x) < 600 {
		return x
	}
	return ""
}
