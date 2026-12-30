// TİTCK e-reçete ilaç listesi: indirme ve xlsx okuma.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const listPage = "https://www.titck.gov.tr/dinamikmodul/43"

var listLink = regexp.MustCompile(`https://(?:www\.)?titck\.gov\.tr/storage/[^"'\s<>]*skrserecet[^"'\s<>]*\.xlsx`)

type drug struct {
	B string `json:"b"`           // barkod
	N string `json:"n"`           // ad
	A string `json:"a"`           // ATC
	E string `json:"e,omitempty"` // ATC adı: etken madde
}

func get(u string, max int64) ([]byte, error) {
	r, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "EczaKalfa (eczane etiket programi)")
	c := http.Client{Timeout: 3 * time.Minute}
	s, err := c.Do(r)
	if err != nil {
		return nil, err
	}
	defer s.Body.Close()
	if s.StatusCode != 200 {
		return nil, errors.New("site yanıtı " + s.Status)
	}
	return io.ReadAll(io.LimitReader(s.Body, max))
}

func fetchList() ([]drug, error) {
	h, err := get(listPage, 8<<20)
	if err != nil {
		return nil, err
	}
	l := listLink.Find(h) // sayfa en yeniyi başta gösterir
	if l == nil {
		return nil, errors.New("sayfada liste bağlantısı bulunamadı")
	}
	x, err := get(string(l), 100<<20)
	if err != nil {
		return nil, err
	}
	return parseXLSX(x)
}

func plain(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("İ", "i", "I", "i", "ı", "i", "Ü", "u", "ü", "u", "Ç", "c", "ç", "c", "Ö", "o", "ö", "o", "Ş", "s", "ş", "s", "Ğ", "g", "ğ", "g").Replace(s)), " ")
}

func barcode(s string) string {
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "eE.") {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			s = strconv.FormatFloat(f, 'f', 0, 64)
		}
	}
	s = strings.TrimLeft(s, "0")
	if len(s) != 13 {
		return ""
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return ""
		}
	}
	return s
}

func colOf(ref string) int {
	n := 0
	for _, c := range ref {
		if c < 'A' || c > 'Z' {
			break
		}
		n = n*26 + int(c-'A') + 1
	}
	return n - 1
}

func parseXLSX(b []byte) ([]drug, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, errors.New("dosya geçerli bir xlsx değil")
	}
	var shared []string
	for _, f := range z.File {
		if f.Name != "xl/sharedStrings.xml" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		d := xml.NewDecoder(r)
		var cur strings.Builder
		inT, ph := false, false
		for {
			t, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			switch e := t.(type) {
			case xml.StartElement:
				switch e.Name.Local {
				case "si":
					cur.Reset()
				case "t":
					inT = !ph
				case "rPh":
					ph = true
				}
			case xml.EndElement:
				switch e.Name.Local {
				case "si":
					shared = append(shared, cur.String())
				case "t":
					inT = false
				case "rPh":
					ph = false
				}
			case xml.CharData:
				if inT {
					cur.Write(e)
				}
			}
		}
		r.Close()
	}
	var out []drug
	dup := map[string]bool{}
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "xl/worksheets/sheet") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		cb, cn, ca, ce, rows := -1, -1, -1, -1, 0
		row := func(c map[int]string) {
			rows++
			if cb < 0 {
				if rows > 30 {
					return
				}
				b, n, a, e := -1, -1, -1, -1
				for i, v := range c {
					p := strings.ToLower(plain(v))
					switch {
					case p == "barkod" || strings.HasPrefix(p, "barkod"):
						b = i
					case strings.HasPrefix(p, "ilac adi") || strings.HasPrefix(p, "urun adi"):
						n = i
					case strings.HasPrefix(p, "atc kod"):
						a = i
					case strings.HasPrefix(p, "atc ad"):
						e = i
					}
				}
				if b >= 0 && n >= 0 {
					cb, cn, ca, ce = b, n, a, e
				}
				return
			}
			k, n := barcode(c[cb]), strings.Join(strings.Fields(c[cn]), " ")
			if k == "" || n == "" || dup[k] {
				return
			}
			dup[k] = true
			d := drug{B: k, N: n}
			if ca >= 0 {
				d.A = strings.ToUpper(strings.TrimSpace(c[ca]))
				if ce >= 0 && len(d.A) == 7 { // yalnızca tek etken maddeye inen kodların adı işe yarar
					d.E = strings.Join(strings.Fields(c[ce]), " ")
				}
			}
			out = append(out, d)
		}
		d := xml.NewDecoder(r)
		var cells map[int]string
		var val strings.Builder
		typ, col, next, inV := "", 0, 0, false
		for {
			t, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			switch e := t.(type) {
			case xml.StartElement:
				switch e.Name.Local {
				case "row":
					cells, next = map[int]string{}, 0
				case "c":
					typ, col = "", next
					val.Reset()
					for _, a := range e.Attr {
						if a.Name.Local == "t" {
							typ = a.Value
						} else if a.Name.Local == "r" {
							col = colOf(a.Value)
						}
					}
					next = col + 1
				case "v", "t":
					inV = true
				}
			case xml.EndElement:
				switch e.Name.Local {
				case "v", "t":
					inV = false
				case "c":
					s := val.String()
					if typ == "s" {
						i, err := strconv.Atoi(strings.TrimSpace(s))
						if err != nil || i < 0 || i >= len(shared) {
							s = ""
						} else {
							s = shared[i]
						}
					}
					if cells != nil {
						cells[col] = s
					}
				case "row":
					row(cells)
				}
			case xml.CharData:
				if inV {
					val.Write(e)
				}
			}
		}
		r.Close()
	}
	if len(out) == 0 {
		return nil, errors.New("dosyada “Barkod” ve “İlaç Adı” sütunları bulunamadı")
	}
	return out, nil
}

func saveList(d []drug) ([]byte, error) {
	b, err := json.Marshal(map[string]any{"date": time.Now().Format("02.01.2006"), "items": d})
	if err != nil {
		return nil, err
	}
	return b, writeFile("ilaclar.json", b)
}
