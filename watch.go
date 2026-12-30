// Medula / Botanik penceresindeki ilaç satırlarını Windows erişilebilirlik arayüzüyle (UI Automation) okur.
// Yalnızca başlığında izlenen kelimeler geçen etkin pencereye bakar; ilaç satırları ile hasta adı dışındaki her şey atılır, hiçbir şey diske yazılmaz.
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unsafe"
)

var (
	ole      = syscall.NewLazyDLL("ole32.dll")
	oleaut   = syscall.NewLazyDLL("oleaut32.dll")
	pCoInit  = ole.NewProc("CoInitializeEx")
	pCoMake  = ole.NewProc("CoCreateInstance")
	pSysLen  = oleaut.NewProc("SysStringLen")
	pSysFree = oleaut.NewProc("SysFreeString")
	pVarClr  = oleaut.NewProc("VariantClear")
	pForeWin = u32.NewProc("GetForegroundWindow")
	pWinPid  = u32.NewProc("GetWindowThreadProcessId")
	pOpenPr  = k32.NewProc("OpenProcess")
	pPrName  = k32.NewProc("QueryFullProcessImageNameW")
	pCloseH  = k32.NewProc("CloseHandle")

	clsidUIA = syscall.GUID{Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201, Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iidUIA   = syscall.GUID{Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a, Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}

	rowBar    = regexp.MustCompile(`(?:^|\D)0?86\d{11}(?:\D|$)|(?:^|\D)010?86\d{11}`)
	longDigit = regexp.MustCompile(`\d{10,}`)
	watchWord = []string{"medula", "medeczane", "botanik"}
)

type com uintptr

// COM nesnesinin sanal tablosundaki n. işlevi çağırır.
func (o com) call(n int, a ...uintptr) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(uintptr(o)))
	fn := *(*uintptr)(unsafe.Pointer(vt + uintptr(n)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(o)}, a...)...)
	return r
}
func (o com) release() {
	if o != 0 {
		o.call(2)
	}
}
func failed(r uintptr) bool { return int32(r) < 0 }

func bstr(p uintptr) string {
	if p == 0 {
		return ""
	}
	n, _, _ := pSysLen.Call(p)
	if n == 0 || n > 4000 {
		return ""
	}
	b := make([]uint16, n)
	pCopyMem.Call(uintptr(unsafe.Pointer(&b[0])), p, n*2)
	return syscall.UTF16ToString(b)
}

type cell struct {
	x1, y1, x2, y2 int32
	s              string
}

func (c cell) mid() int32 { return (c.y1 + c.y2) / 2 }
func (c cell) has(o cell) bool {
	return o.x1 >= c.x1-2 && o.x2 <= c.x2+2 && o.y1 >= c.y1-2 && o.y2 <= c.y2+2
}
func (c cell) area() int64 { return int64(c.x2-c.x1) * int64(c.y2-c.y1) }

func count(s string) map[string]int {
	m := map[string]int{}
	for _, t := range strings.Fields(s) {
		m[t]++
	}
	return m
}

// flat: iç içe öğelerin tekrarını atar. Kapsayıcı, içindekilerde olmayan bir sözcük taşıyorsa korunur; hiçbir sayı kaybolmaz.
func flat(g []cell) string {
	sort.SliceStable(g, func(a, b int) bool { return g[a].area() > g[b].area() })
	dead := make([]bool, len(g))
	for i, c := range g {
		if dead[i] {
			continue
		}
		left, inner := count(c.s), []int{}
		for j := i + 1; j < len(g); j++ {
			if dead[j] || !c.has(g[j]) {
				continue
			}
			if g[j].s == c.s {
				dead[j] = true
				continue
			}
			inner = append(inner, j)
		}
		all := count(c.s)
		for _, j := range inner {
			for t, n := range count(g[j].s) {
				left[t] -= n
			}
		}
		covered := len(inner) > 0
		for _, n := range left {
			if n > 0 {
				covered = false
			}
		}
		if covered {
			dead[i] = true
			continue
		}
		for _, j := range inner {
			sub := true
			for t, n := range count(g[j].s) {
				if all[t] < n {
					sub = false
				}
			}
			if sub {
				dead[j] = true
			}
		}
	}
	var o []cell
	for i, c := range g {
		if !dead[i] {
			o = append(o, c)
		}
	}
	sort.SliceStable(o, func(a, b int) bool { return o[a].x1 < o[b].x1 })
	p := make([]string, len(o))
	for i, c := range o {
		p[i] = c.s
	}
	return strings.Join(p, "\t")
}

// joinRows: her barkodun hizasındaki öğeleri tek satırda toplar.
func joinRows(cs []cell) []string {
	var ys []int32
	for _, c := range cs {
		if rowBar.MatchString(c.s) && c.y2-c.y1 <= 60 {
			ys = append(ys, c.mid())
		}
	}
	sort.Slice(ys, func(a, b int) bool { return ys[a] < ys[b] })
	var u []int32
	for _, y := range ys {
		if len(u) == 0 || y-u[len(u)-1] > 7 {
			u = append(u, y)
		}
	}
	var out []string
	for i, y := range u {
		up, dn := int32(18), int32(18)
		if i > 0 && (y-u[i-1])/2 < up {
			up = (y - u[i-1]) / 2
		}
		if i+1 < len(u) && (u[i+1]-y)/2 < dn {
			dn = (u[i+1] - y) / 2
		}
		var g []cell
		for _, c := range cs {
			if m := c.mid(); m > y-up && m < y+dn {
				g = append(g, c)
			}
		}
		w := g[:0]
		named := false
		for _, c := range g {
			if ctlName.MatchString(c.s) {
				continue
			}
			w = append(w, c)
			named = named || nameLike.MatchString(rowBar.ReplaceAllString(c.s, " "))
		}
		if named { // adı olmayan barkod (arama kutusu gibi) ilaç satırı değildir
			out = append(out, flat(w))
		}
	}
	return out
}

type reader struct {
	uia, cond, req com
	who            string   // son okunan pencerenin hastası
	rep            string   // rapor detay ekranıysa metin öğeleri (JSON)
	seenRep        string   // bu turda herhangi bir pencerede görülen rapor
	docs           [][]leaf // bu pencerede okunan sayfalar
	tam            bool     // son okunan sayfa sonuna kadar yüklenmiş
	tani           bool     // düğmeleri de topla
	btn            []dugme  // sayfadaki düğme ve bağlantılar
	sayfa          cell     // sayfanın yeri
	seenHasta      string   // bu turda görülen hasta bilgisi ekranı
	sonAd          string   // son gönderilen reçetenin hastası
	kind           map[int32]int
	tail           []string // etkin madde başlığından sonraki metinler (ilaç adları, hasta bilgisi yok)
	html           int
	head           []string // görülen sabit Medula başlıkları (hasta bilgisi değil)
	bars           []cell   // okunan barkodların yerleri
	grids          map[uintptr]*grid
	full           bool // bu turda ızgara kısayolu kullanma
}

func newReader() (*reader, error) {
	pCoInit.Call(0, 0)
	var u, c, q com
	r, _, _ := pCoMake.Call(uintptr(unsafe.Pointer(&clsidUIA)), 0, 1, uintptr(unsafe.Pointer(&iidUIA)), uintptr(unsafe.Pointer(&u)))
	if failed(r) || u == 0 {
		return nil, fmt.Errorf("ekran okuma başlatılamadı (%08x)", uint32(r))
	}
	if r = u.call(21, uintptr(unsafe.Pointer(&c))); failed(r) || c == 0 {
		return nil, fmt.Errorf("koşul oluşturulamadı (%08x)", uint32(r))
	}
	if r = u.call(20, uintptr(unsafe.Pointer(&q))); failed(r) || q == 0 {
		return nil, fmt.Errorf("istek oluşturulamadı (%08x)", uint32(r))
	}
	for _, p := range []uintptr{30001, 30003, 30005, 30045} { // konum, tür, ad, değer
		q.call(3, p)
	}
	return &reader{uia: u, cond: c, req: q, grids: map[uintptr]*grid{}}, nil
}

// rows: penceredeki metinleri ekrandaki satırlarına göre birleştirir.
func (d *reader) rows(h uintptr) ([]string, int, error) {
	d.who, d.rep, d.bars = "", "", nil
	var el, arr com
	if r := d.uia.call(6, h, uintptr(unsafe.Pointer(&el))); failed(r) || el == 0 {
		return nil, 0, fmt.Errorf("pencere okunamadı (%08x)", uint32(r))
	}
	defer el.release()
	if r := el.call(8, 4, uintptr(d.cond), uintptr(d.req), uintptr(unsafe.Pointer(&arr))); failed(r) || arr == 0 {
		return nil, 0, fmt.Errorf("pencere içeriği okunamadı (%08x)", uint32(r))
	}
	defer arr.release()
	var n int32
	arr.call(3, uintptr(unsafe.Pointer(&n)))
	if n > 20000 {
		n = 20000
	}
	var cs []cell
	var doc, all []leaf
	d.kind, d.head, d.tail, d.html = map[int32]int{}, nil, nil, 0
	for i := int32(0); i < n; i++ {
		var e com
		if failed(arr.call(4, uintptr(i), uintptr(unsafe.Pointer(&e)))) || e == 0 {
			continue
		}
		var typ int32
		e.call(53, uintptr(unsafe.Pointer(&typ)))
		var rc [4]int32
		e.call(75, uintptr(unsafe.Pointer(&rc)))
		var nm uintptr
		e.call(55, uintptr(unsafe.Pointer(&nm)))
		s := bstr(nm)
		if nm != 0 {
			pSysFree.Call(nm)
		}
		if typ == 50004 || typ == 50003 || typ == 50029 || strings.TrimSpace(s) == "" { // metin kutusu, açılır liste, veri hücresi
			var v [3]uintptr
			if !failed(e.call(12, 30045, uintptr(unsafe.Pointer(&v)))) && uint16(v[0]) == 8 {
				if t := bstr(v[1]); strings.TrimSpace(t) != "" {
					s = t
				}
			}
			pVarClr.Call(uintptr(unsafe.Pointer(&v)))
		}
		if d.tani && (typ == 50000 || typ == 50005 || typ == 50030) {
			var v [3]uintptr
			u := ""
			if typ == 50005 && !failed(e.call(12, 30045, uintptr(unsafe.Pointer(&v)))) && uint16(v[0]) == 8 {
				u = bstr(v[1])
			}
			pVarClr.Call(uintptr(unsafe.Pointer(&v)))
			c := cell{rc[0], rc[1], rc[2], rc[3], ""}
			if typ == 50030 {
				if d.sayfa.x2 <= d.sayfa.x1 {
					d.sayfa = c
				}
			} else {
				d.btn = append(d.btn, dugme{typ, s, u, c})
			}
		}
		e.release()
		ht := rc[3] - rc[1]
		s = strings.Join(strings.Fields(s), " ")
		// Çok yüksek öğeler satır değil, kapsayıcıdır.
		// Edge ekran dışında kalan öğelerin yerini doğru vermez; asıl okuma sayfadaki sıraya göredir.
		if s != "" {
			d.kind[typ]++
			all = append(all, leaf{typ, s, cell{rc[0], rc[1], rc[2], rc[3], ""}})
			switch typ {
			case 50003, 50004, 50005, 50020, 50025, 50026, 50029, 50034, 50035: // liste, kutu, bağlantı, metin, öbek, tablo hücresi ve başlığı
				doc = append(doc, leaf{typ, s, cell{rc[0], rc[1], rc[2], rc[3], ""}})
			}
		}
		if s == "" || ht <= 0 || ht > 90 || rc[2] <= rc[0] {
			continue
		}
		cs = append(cs, cell{rc[0], rc[1], rc[2], rc[3], s})
		if ht <= 60 && rowBar.MatchString(s) {
			d.bars = append(d.bars, cs[len(cs)-1])
		}
	}
	doc = leaves(doc)
	d.docs = append(d.docs, doc)
	d.tam = false
	for _, l := range doc[max(0, len(doc)-4):] {
		d.tam = d.tam || sayfaSonu.MatchString(l.s) // sayfanın sonu da gelmiş, yarım değil
	}
	d.who, d.rep = patientDoc(doc), reportDoc(doc)
	d.head, d.tail = heads(all), drugTail(all)
	if d.rep == "" || !strings.Contains(d.who, "\x01f") { // Botanik içindeki tarayıcı metinleri başka türde verebilir
		alt := plainLeaves(all)
		if d.rep == "" {
			d.rep = reportDoc(fromHead(alt))
		}
		if w := patientDoc(alt); !strings.Contains(d.who, "\x01f") && strings.Contains(w, "\x01f") {
			d.who = w
		}
	}
	if strings.HasPrefix(d.who, "\x01") || d.who == "" { // sırayla bulunamadıysa ekrandaki konumundan
		d.who = patientGeo(cs) + d.who
	}
	return pickRows(rowsDoc(doc), cs), int(n), nil
}

// leaf: sayfa sırasındaki metin öğesi.
type leaf struct {
	typ int32
	s   string
	r   cell
}

func (l leaf) box() bool { return l.typ == 50003 || l.typ == 50004 }

// leaves: içindekiler ayrıca listelenen kapsayıcıları (satır, dolu hücre) ve kutuların yinelenen metnini atar.
// Metni yalnızca hücrenin kendisinde olan öğeler korunur.
func leaves(in []leaf) []leaf {
	tight := func(s string) string { return strings.Join(strings.Fields(s), "") }
	var out []leaf
	for i, l := range in {
		if k := len(out) - 1; !l.box() && k >= 0 && out[k].box() && out[k].s == l.s {
			continue
		}
		wrap := l.typ != 50020 && !l.box() && l.typ != 50005
		if wrap {
			c := tight(l.s)
			for j := i + 1; j < len(in) && j < i+16; j++ {
				t := in[j]
				flatRc := t.r.y2-t.r.y1 <= 2 || l.r.y2-l.r.y1 <= 2 // ekran dışı: konuma güvenme
				if !flatRc && !l.r.has(t.r) {
					break // kapsayıcının dışına çıkıldı
				}
				if t.box() {
					if tight(t.s) == c { // hücre, içindeki kutunun değerini yineliyor
						wrap = false
						break
					}
					continue
				}
				if strings.Contains(c, tight(t.s)) {
					wrap = false
				}
				break
			}
			if !wrap {
				continue
			}
		}
		out = append(out, l)
	}
	return out
}

// plainLeaves: öğe türüne bakmadan, metni ardından gelen öğelerle tümüyle karşılanan kapsayıcıları atar.
func plainLeaves(in []leaf) []leaf {
	tight := func(s string) string { return strings.Join(strings.Fields(s), "") }
	var out []leaf
	for i, l := range in {
		rest := tight(l.s)
		for j := i + 1; j < len(in) && j < i+80 && rest != ""; j++ {
			t := in[j]
			flatRc := t.r.y2-t.r.y1 <= 2 || l.r.y2-l.r.y1 <= 2
			if !flatRc && !l.r.has(t.r) {
				break
			}
			if c := tight(t.s); strings.HasPrefix(rest, c) {
				rest = rest[len(c):]
			} else if flatRc {
				break
			}
		}
		if rest != "" {
			out = append(out, l)
		}
	}
	return out
}

var headWords = []string{"hak sahibi bilgileri", "rapor bilgileri", "tani bilgileri", "doktor bilgileri", "rapor etkin madde bilgileri", "aciklamalar", "recete sahibi"}

// heads: sayfada görülen sabit başlıklar.
func heads(doc []leaf) []string {
	var o []string
	for _, w := range headWords {
		for _, l := range doc {
			if strings.Contains(strings.ToLower(plain(l.s)), w) {
				o = append(o, w)
				break
			}
		}
	}
	return o
}

// drugTail: “Rapor Etkin Madde Bilgileri” başlığından sonraki ilk metinler.
func drugTail(doc []leaf) []string {
	for i, l := range doc {
		p := strings.ToLower(plain(l.s))
		if len([]rune(p)) < 60 && strings.HasPrefix(p, "rapor etkin madde bilgileri") {
			var o []string
			for _, x := range doc[i+1 : min(len(doc), i+31)] {
				o = append(o, x.s)
			}
			return o
		}
	}
	return nil
}

// ie: gömülü Internet Explorer sayfasını belgesinden okur. Reçete veya rapor bulunduysa true döner.
func (d *reader) ie(k uintptr) ([]string, int, bool) {
	doc := htmlLeaves(ieHTML(k))
	if len(doc) == 0 {
		return nil, 0, false
	}
	d.docs = append(d.docs, doc)
	rows, rep := rowsDoc(doc), reportDoc(doc)
	ok := len(rows) > 0
	for _, x := range rows {
		ok = ok && medRow.MatchString(x)
	}
	if !ok {
		rows = nil
	}
	if !ok && rep == "" {
		d.html = max(d.html, len(doc))
		return nil, len(doc), false
	}
	d.who, d.rep, d.kind, d.head, d.tail, d.html = patientDoc(doc), rep, map[int32]int{}, heads(doc), drugTail(doc), len(doc)
	return rows, len(doc), true
}

// fromHead: programın kendi menüsünü ve araç çubuğunu dışarıda bırakır.
func fromHead(doc []leaf) []leaf {
	for i, l := range doc {
		p := strings.ToLower(plain(l.s))
		if len([]rune(p)) < 60 && (strings.HasPrefix(p, "hak sahibi bilgileri") || strings.HasPrefix(p, "rapor bilgileri")) {
			return doc[i:]
		}
	}
	return doc
}

// patientGeo: yedek yöntem. Yalnızca ekranda gerçekten görünen satırlarda, adın etiketin sağında olmasına bakar.
func patientGeo(cs []cell) string {
	for _, l := range cs {
		p := strings.ToLower(plain(l.s))
		if !strings.HasPrefix(p, "recete sahibi adi") || len([]rune(p)) > 32 || l.y2-l.y1 < 6 {
			continue
		}
		var row []cell
		for _, c := range cs {
			d := c.mid() - l.mid()
			if d >= -8 && d <= 8 && c.y2-c.y1 >= 6 && c.x1 >= l.x2-4 && strings.Trim(c.s, " :") != "" {
				row = append(row, c)
			}
		}
		sort.SliceStable(row, func(a, b int) bool { return row[a].x1 < row[b].x1 })
		n, end := "", int32(0)
		for _, c := range row {
			v := strings.Trim(c.s, " :")
			if n == "" {
				if !personName(v) {
					break
				}
				n, end = v, c.x2
				continue
			}
			if !namePart(v) || c.x1 > end+60 {
				break
			}
			if strings.HasPrefix(v+" ", n+" ") {
				n = v
			} else if !strings.Contains(" "+n+" ", " "+v+" ") {
				n += " " + v
			}
			end = max(end, c.x2)
		}
		if n != "" {
			return n
		}
	}
	return ""
}

var (
	ctlName  = regexp.MustCompile(`^(?:(?:pnl|lbl|txt|btn|grd|dgv|cmb|grp|grid|panel|tab|uc|frm|chk)[A-ZÇĞİÖŞÜ0-9_]\w*|(?:Satır|Row|Sütun|Column|Üst Satır|Top Row|Boş satır).{0,12}|.* (?:Satır|Row) -?\d+|(?:Seçili|İşaretli)(?: değil)?|Seçilmemiş|Not selected|Selected)$`)
	nameLike = regexp.MustCompile(`\p{L}{3}`)
	clock    = regexp.MustCompile(`^\d{1,2}:\d{2}$|\b\d{1,2}:\d{2}:\d{2}\b`)
	barOnly  = regexp.MustCompile(`^0?86\d{11}$`)
	medRow   = regexp.MustCompile(`(?i)\t\d+\t/\t\d+\t(?:Günde|Haftada|Ayda|Yılda)\t/\t\d{1,2}\tx\t\d`)
	tcMask   = regexp.MustCompile(`(?:^|\D)([1-9]\d{7})\*{2,4}`)
	tcRe     = regexp.MustCompile(`(?:^|\D)([1-9]\d{10})(?:\D|$)`)
)

// rowsDoc: her barkoddan sonraki öğeleri bir sonraki barkoda veya satır sonuna (Msj: var/yok) kadar toplar.
func rowsDoc(doc []leaf) []string {
	var out []string
	var cur []string
	end := func() {
		if len(cur) > 0 {
			out = append(out, strings.Join(cur, "\t"))
		}
		cur = nil
	}
	for _, l := range doc {
		if barOnly.MatchString(l.s) {
			end()
			cur = []string{l.s}
			continue
		}
		if cur == nil {
			continue
		}
		cur = append(cur, l.s)
		if l.s == "yok" || l.s == "var" || len(cur) >= 24 {
			end()
		}
	}
	end()
	return out
}

// pickRows: sayfa sırası Medula düzenine uyuyorsa onu, uymuyorsa (Botanik gibi) konuma göre okumayı kullanır.
// Görünmeyen satırların konumu üst üste bindiğinden, iki barkod aynı satıra düşerse konum okumasına güvenilmez.
func pickRows(doc []string, cs []cell) []string {
	ok := len(doc) > 0
	for _, x := range doc {
		ok = ok && medRow.MatchString(x)
	}
	if ok {
		return doc
	}
	geo := joinRows(cs)
	for _, g := range geo {
		if len(rowBar.FindAllString(g, 3)) > 1 {
			return doc
		}
	}
	if len(geo) < len(doc) {
		return doc
	}
	return geo
}

func personName(s string) bool {
	n := 0
	for _, c := range s {
		if unicode.IsLetter(c) {
			n++
		} else if !strings.ContainsRune(" .'-", c) {
			return false
		}
	}
	return n >= 3 && len([]rune(s)) <= 60 && !strings.HasPrefix(strings.ToLower(plain(s)), "teslim")
}

// after: etiketten sonraki ilk dolu metin. Etiket ve değer aynı öğedeyse değeri verir.
func after(doc []leaf, label string) string {
	for i, l := range doc {
		p := strings.ToLower(plain(l.s))
		if !strings.HasPrefix(p, label) {
			continue
		}
		if _, v, ok := strings.Cut(l.s, ":"); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		for j := i + 1; j < len(doc) && j < i+4; j++ {
			if v := strings.Trim(doc[j].s, " :"); v != "" {
				return v
			}
		}
	}
	return ""
}

// namePart: hasta adı parçası. Medula ad ve soyadı büyük harfle yazar, etiketleri küçük harfle.
func namePart(s string) bool {
	n := 0
	for _, c := range s {
		if unicode.IsLower(c) || !unicode.IsLetter(c) && !strings.ContainsRune(" .'-", c) {
			return false
		}
		if unicode.IsLetter(c) {
			n++
		}
	}
	switch strings.ToLower(plain(s)) {
	case "erkek", "kadin", "e", "k", "emekli", "calisan", "ssk", "bagkur", "bag-kur", "yesil kart", "sorgula", "ara", "yok", "var":
		return false
	}
	return n >= 1 && len([]rune(s)) <= 40
}

// nameDoc: “Reçete Sahibi Adı/Soy.” etiketinden sonraki ad. Ad ve soyad ayrı öğelerdeyse bir sonraki etikete kadar birleştirir.
func nameDoc(doc []leaf) string {
	for i, l := range doc {
		if !strings.HasPrefix(strings.ToLower(plain(l.s)), "recete sahibi adi") {
			continue
		}
		n := ""
		if _, v, ok := strings.Cut(l.s, ":"); ok {
			n = strings.Trim(v, " :")
		}
		for j := i + 1; j < len(doc) && j <= i+8 && len(strings.Fields(n)) < 6; j++ {
			v := strings.Trim(doc[j].s, " :")
			if v == "" {
				continue
			}
			if !(n == "" && personName(v)) && !namePart(v) {
				break
			}
			switch {
			case n == "" || strings.HasPrefix(v+" ", n+" "): // kapsayıcı, adın tamamını yineliyor
				n = v
			case !strings.Contains(" "+n+" ", " "+v+" "):
				n += " " + v
			}
		}
		if personName(n) {
			return n
		}
	}
	return ""
}

// patientDoc: “Reçete Sahibi” adı ve T.C. numarasının anahtarlı özeti. Numaranın kendisi bu işlevden çıkmaz.
func patientDoc(doc []leaf) string {
	n := nameDoc(doc)
	if m := tcRe.FindStringSubmatch(after(doc, "recete sahibi t.c")); m != nil {
		n += "\x01f" + tcKey(m[1]) + "\x01k" + tcKey(m[1][:8])
	}
	no, gun := receteNo(doc)
	if no != "" {
		n += "\x01r" + no
	}
	if gun != "" {
		n += "\x01t" + gun
	}
	var ek []string // e-reçete numarasının yanında Medula'nın kendi numarası da olabilir
	for _, x := range receteNolar(doc) {
		if x != no {
			ek = append(ek, x)
		}
	}
	if len(ek) > 0 {
		n += "\x01m" + strings.Join(ek, ",")
	}
	if o := olcum(doc); o != "" {
		n += "\x01o" + o
	}
	if b := hekimDali(doc); b != "" {
		n += "\x01b" + b
	}
	if y := hastaYasi(doc, time.Now()); y >= 0 {
		n += "\x01y" + strconv.Itoa(y)
	}
	return n
}

var dalRe = regexp.MustCompile(`(?i)^(uroloji|noroloji|ic hastalik|cocuk|genel cerrah|ruh |psikiyatri|goz |deri |dermato|gogus|kardiyoloji|kalp|kadin|endokrin|geriatri|fizik|anestezi|beyin|norosirurji|romatoloji|immunoloji|alerji|ortopedi|enfeksiyon|acil|aile|nefroloji|hematoloji|gastro|tibbi onkoloji|radyasyon|kulak|plastik|algoloji|pratisyen|dis |nukleer|radyoloji|spor |tibbi genetik|klinik|yogun|halk sag|agiz|ortodonti|periodon|endodon|pedodon|protetik|sualti|cerrahi onkoloji|gelisimsel|perinatoloji|jinekolojik|neonatoloji|is ve meslek)`)

// hekimDali: reçeteyi yazan hekimin branşı. Yalnızca bilinen bir branş adıysa döner.
func hekimDali(doc []leaf) string {
	for _, l := range []string{"doktor brans", "hekim brans", "doktorun brans", "hekimin brans", "doktor uzmanlik", "hekim uzmanlik", "brans"} {
		v := after(doc, l)
		if i := strings.LastIndexAny(v, "-:"); i >= 0 && i < 8 { // "1700 - Üroloji"
			v = v[i+1:]
		}
		v = strings.Trim(v, " 0123456789-:.()")
		if len([]rune(v)) <= 70 && dalRe.MatchString(strings.ToLower(plain(v))+" ") {
			return v
		}
	}
	return ""
}

// hastaYasi: doğum tarihinin kendisi bu işlevden çıkmaz, yalnızca yaş döner. Bulunamazsa -1.
func hastaYasi(doc []leaf, now time.Time) int {
	y := -1
	if m := yilRe.FindStringSubmatch(after(doc, "dogum tar")); m != nil {
		g, _ := strconv.Atoi(m[1])
		a, _ := strconv.Atoi(m[2])
		yil, _ := strconv.Atoi(m[3])
		y = now.Year() - yil
		if int(now.Month()) < a || int(now.Month()) == a && now.Day() < g {
			y--
		}
	} else {
		for _, l := range []string{"hasta yasi", "yasi", "yas:"} {
			if m := yasRe.FindStringSubmatch(after(doc, l)); m != nil {
				y, _ = strconv.Atoi(m[1])
				break
			}
		}
	}
	if y > 120 {
		return -1
	}
	return y
}

var (
	noRe  = regexp.MustCompile(`^[A-Z0-9]{5,12}$`)
	yilRe = regexp.MustCompile(`^(\d{2})[/.](\d{2})[/.]((?:19|20)\d{2})`)
	yasRe = regexp.MustCompile(`^(\d{1,3})(?:\D|$)`)
	gunRe = regexp.MustCompile(`^(\d{2})[/.](\d{2})[/.](20\d{2})`)
)

// receteNo: aylık kontrolde reçeteyi yeniden bulmak için reçete numarası ve tarihi. Bulunamazsa boş döner.
func receteNo(doc []leaf) (no, gun string) {
	for _, l := range []string{"e-recete no", "e-recete numarasi", "erecete no", "recete no", "recete numarasi"} {
		if v := strings.TrimSpace(after(doc, l)); noRe.MatchString(v) && strings.ContainsAny(v, "0123456789") {
			no = v
			break
		}
	}
	if m := gunRe.FindStringSubmatch(after(doc, "recete tarihi")); m != nil {
		gun = m[3] + "-" + m[2] + "-" + m[1]
	}
	return
}

// receteNolar: sayfada bir reçete numarası etiketinin yanında yazan bütün numaralar. Medula'nın listesindeki
// numara, sayfada önce gelen e-reçete numarasından farklı olabilir.
func receteNolar(doc []leaf) []string {
	var o []string
	for i, l := range doc {
		p := strings.ToLower(plain(l.s))
		for _, b := range []string{"e-recete no", "e-recete numarasi", "erecete no", "recete no", "recete numarasi", "medula recete no", "sgk recete no", "takip no"} {
			if !strings.HasPrefix(p, b) {
				continue
			}
			v := strings.TrimSpace(after(doc[i:min(len(doc), i+4)], b))
			if noRe.MatchString(v) && strings.ContainsAny(v, "0123456789") && !slices.Contains(o, v) {
				o = append(o, v)
			}
			break
		}
	}
	return o
}

var tcSecret []byte

func tcKey(tc string) string {
	h := hmac.New(sha256.New, tcSecret)
	h.Write([]byte(tc))
	return hex.EncodeToString(h.Sum(nil))[:24]
}

// reportDoc: rapor detay ekranının metinleri, sayfa sırasıyla. T.C. numaraları yerine özetleri gider.
func reportDoc(doc []leaf) string {
	var tani, etkin bool
	for _, l := range doc {
		p := strings.ToLower(plain(l.s))
		tani = tani || strings.HasPrefix(p, "tani bilgileri")
		etkin = etkin || strings.HasPrefix(p, "rapor etkin madde bilgileri")
	}
	if !tani || !etkin {
		return ""
	}
	o := struct {
		C  []string `json:"c"`
		Tc []string `json:"tc"`
	}{Tc: []string{}}
	for _, l := range doc {
		if m := tcRe.FindStringSubmatch(l.s); m != nil {
			o.Tc = append(o.Tc, "f"+tcKey(m[1]))
			continue
		}
		if m := tcMask.FindStringSubmatch(l.s); m != nil { // Medula rapor ekranında son haneleri gizler
			o.Tc = append(o.Tc, "k"+tcKey(m[1]))
			continue
		}
		if v := strings.TrimSpace(clock.ReplaceAllString(l.s, "")); v != "" { // işleyen saat raporu sürekli değişmiş gösterir
			o.C = append(o.C, v)
		}
	}
	b, _ := json.Marshal(o)
	return string(b)
}

type exeKayit struct {
	ad string
	at time.Time
}

// exeAd: her bakışta bütün programları yeniden sormamak için süreç numarasına göre program adı.
var (
	exeAd = map[uint32]exeKayit{}
	exeMu sync.Mutex
)

func winInfo(h uintptr) (string, string) {
	var b [512]uint16
	pWinText.Call(h, uintptr(unsafe.Pointer(&b[0])), 512)
	t := syscall.UTF16ToString(b[:])
	var pid uint32
	pWinPid.Call(h, uintptr(unsafe.Pointer(&pid)))
	exeMu.Lock()
	defer exeMu.Unlock()
	if x, ok := exeAd[pid]; ok && time.Since(x.at) < time.Minute {
		return t, x.ad
	}
	exe := ""
	if p, _, _ := pOpenPr.Call(0x1000, 0, uintptr(pid)); p != 0 {
		n := uint32(512)
		if r, _, _ := pPrName.Call(p, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r != 0 {
			exe = filepath.Base(strings.ReplaceAll(syscall.UTF16ToString(b[:n]), `\`, "/"))
		}
		pCloseH.Call(p)
	}
	if len(exeAd) > 2000 {
		clear(exeAd)
	}
	exeAd[pid] = exeKayit{exe, time.Now()}
	return t, exe
}

func watched(t, exe string) bool {
	s := strings.ToLower(plain(t + " " + exe))
	if strings.HasPrefix(t, title) || eskiBaslik(t) {
		return false
	}
	for _, w := range watchWord {
		if strings.Contains(s, w) {
			return true
		}
	}
	e := strings.ToLower(plain(exe))
	for _, w := range progWord {
		if strings.Contains(e, w) {
			return true
		}
	}
	mu.Lock()
	defer mu.Unlock()
	return exe != "" && slices.ContainsFunc(cfg.Prog, func(p string) bool { return strings.EqualFold(p, exe) })
}

// progWord: bilinen eczane programları, yalnızca program dosyasının adında aranır.
var progWord = []string{"botanik", "tebeos", "tebos", "eczane"}

// tanitilamaz: eczane programı olamayacaklar. Tarayıcıda Medula zaten sayfa adından tanınır.
var tanitilamaz = []string{"msedge.exe", "chrome.exe", "firefox.exe", "opera.exe", "brave.exe", "iexplore.exe", "yandex.exe", "browser.exe", "explorer.exe", "eczakalfa.exe", "searchhost.exe", "applicationframehost.exe", "winword.exe", "excel.exe", "notepad.exe", "claude.exe", "whatsapp.exe"}

var tanitCh = make(chan bool, 1)

// tanit: öndeki pencerenin programını izlenenlere ekler.
func tanit(exe string) string {
	e := strings.ToLower(exe)
	if e == "" {
		return "!Öndeki programın adı okunamadı. Eczane programınız yönetici olarak açıksa EczaKalfa'yı da yönetici olarak açın."
	}
	if slices.Contains(tanitilamaz, e) {
		return "!Öne gelen program " + exe + " oldu, bu eczane programı değil. Medula tarayıcıda kendiliğinden tanınır. Düğmeye basıp 6 saniye içinde eczane programınıza geçin."
	}
	mu.Lock()
	zaten := false
	if zaten = slices.ContainsFunc(cfg.Prog, func(p string) bool { return strings.EqualFold(p, exe) }); !zaten {
		cfg.Prog = append(cfg.Prog, exe)
	}
	mu.Unlock()
	if !zaten && saveCfg() != nil {
		return "!Ayar kaydedilemedi."
	}
	return exe
}

func drugRows(rows []string) []string {
	var o []string
	for _, r := range rows {
		if rowBar.MatchString(r) {
			o = append(o, r)
		}
	}
	return o
}

var probe = make(chan bool, 1)

// report: “Ekranı tanı” çıktısı. Barkodlu satırlar dışında metin içermez.
func report(d *reader) string {
	h, _, _ := pForeWin.Call()
	t, exe := winInfo(h)
	if strings.HasPrefix(t, title) || eskiBaslik(t) {
		return "Etkin pencere bu programdı. Düğmeye bastıktan sonra 6 saniye içinde Medula veya Botanik penceresine geçin."
	}
	t0 := time.Now()
	d.full, d.tani, d.btn, d.sayfa = true, true, nil, cell{}
	rows, n, err := d.deep(h)
	d.full, d.tani = false, false
	t1 := time.Now()
	hit := drugRows(rows)
	gec, gecTc := 0, false
	for _, k := range d.docs {
		if g := gecmisDoc(k); len(g) > gec {
			gec, gecTc = len(g), strings.Contains(hastaDoc(k, "", t0), `"f`)
		}
	}
	kisa := 0
	if x, _ := d.quick(h); len(x) > 0 {
		kisa = len(x)
	}
	t2 := time.Now()
	var s strings.Builder
	fmt.Fprintf(&s, "Program: %s\nİzlenen pencere: %v\nOkunan öğe: %d, barkodlu satır: %d, hasta bulundu: %v, reçete no: %v, reçete tarihi: %v, hekim branşı: %v, yaş: %v, rapor ekranı: %v\n", exe, watched(t, exe), n, len(hit), d.who != "", strings.Contains(d.who, "\x01r"), strings.Contains(d.who, "\x01t"), strings.Contains(d.who, "\x01b"), strings.Contains(d.who, "\x01y"), d.rep != "")
	fmt.Fprintf(&s, "Tam okuma: %d ms, yalnızca satış tablosu: %d ms (%d satır)\n", t1.Sub(t0).Milliseconds(), t2.Sub(t1).Milliseconds(), kisa)
	fmt.Fprintf(&s, "Gömülü tarayıcı: %v, doğrudan okunan: %d\nÖğe türleri: %v\nBaşlıklar: %s\n", kidClass, d.html, d.kind, strings.Join(d.head, ", "))
	if d.rep != "" {
		t := strings.Join(d.tail, " | ")
		t = longDigit.ReplaceAllString(t, "***")
		if x := []rune(t); len(x) > 700 {
			t = string(x[:700])
		}
		fmt.Fprintf(&s, "Etkin madde tablosu: %s\n", t)
	}
	found = nil
	pEnumWin.Call(findCB, 0)
	fmt.Fprintf(&s, "Açık Medula/Botanik penceresi: %d\n", len(found))
	if err != nil {
		fmt.Fprintf(&s, "Hata: %v\n", err)
	}
	if x := dugmeler(d.btn, d.sayfa, d.who); x != "" {
		fmt.Fprintf(&s, "Sayfadaki düğmeler: %s\n", x)
	}
	if gec > 0 { // hastanın ilaçları rapora yazılmaz
		fmt.Fprintf(&s, "İlaç geçmişi ekranı: %d ilaç okundu, hastanın T.C. bilgisi: %v, yaş: %v\n", gec, gecTc, strings.Contains(d.who, "\x01y"))
		return s.String()
	}
	for i, r := range hit {
		if i == 15 {
			break
		}
		r = longDigit.ReplaceAllStringFunc(r, func(x string) string {
			if len(x) >= 13 && strings.Contains(x, "86") {
				return x
			}
			return "***"
		})
		s.WriteString(strings.ReplaceAll(r, "\t", " | ") + "\n")
	}
	if len(hit) == 0 {
		s.WriteString("Bu pencerede barkodlu ilaç satırı okunamadı.\n")
	}
	var en []leaf
	recete := false
	for _, k := range d.docs {
		recete = recete || rowsDoc(k) != nil
		if len(k) > len(en) {
			en = k
		}
	}
	if !recete && d.rep == "" {
		fmt.Fprintf(&s, "Hasta yaşı: %v\nEkran düzeni (adlar, ilaçlar ve rakamlar gizli): %s\n", hastaYasi(en, t0) >= 0, duzen(en))
	}
	return s.String()
}

var (
	pEnumChild = u32.NewProc("EnumChildWindows")
	pClass     = u32.NewProc("GetClassNameW")
	pSendTmo   = u32.NewProc("SendMessageTimeoutW")
	kids       []uintptr
	kidClass   = map[string]int{}
	poked      = map[uintptr]bool{}
	kidCB      = syscall.NewCallback(func(h, _ uintptr) uintptr {
		var b [128]uint16
		pClass.Call(h, uintptr(unsafe.Pointer(&b[0])), 128)
		c := syscall.UTF16ToString(b[:])
		if browserClass(c) {
			kidClass[c]++
			if v, _, _ := pVisible.Call(h); v != 0 {
				kids = append(kids, h)
			}
		}
		return 1
	})
)

func browserClass(c string) bool {
	return c == "Internet Explorer_Server" || strings.HasPrefix(c, "Chrome_RenderWidgetHostHWND") || strings.HasPrefix(c, "CefBrowserWindow") || strings.HasPrefix(c, "Mozilla")
}

// deep: pencereyi, bir şey bulunamazsa içine gömülü tarayıcıyı doğrudan okur.
func (d *reader) deep(h uintptr) ([]string, int, error) {
	if x, n := d.quick(h); len(x) > 0 {
		return x, n, nil
	}
	d.docs, d.tam = nil, false
	kids, kidClass = nil, map[string]int{}
	pEnumChild.Call(h, kidCB, 0)
	ks := kids
	for _, k := range ks { // gömülü Chromium metinleri ancak istenince hazırlar
		if !poked[k] {
			poked[k] = true
			var r uintptr
			pSendTmo.Call(k, 0x3D, 0, 1, 2, 500, uintptr(unsafe.Pointer(&r)))
		}
	}
	seen := 0
	for _, k := range ks {
		var b [64]uint16
		pClass.Call(k, uintptr(unsafe.Pointer(&b[0])), 64)
		if syscall.UTF16ToString(b[:]) == "Internet Explorer_Server" {
			x, n, ok := d.ie(k)
			if ok {
				return x, n, nil
			}
			seen = max(seen, n)
		}
	}
	rows, n, err := d.rows(h)
	d.html = seen
	if err != nil || d.rep != "" {
		return rows, n, err
	}
	if x := drugRows(rows); len(x) > 0 {
		if !medRow.MatchString(x[0]) {
			if y := d.learn(h); len(y) > 0 {
				return y, n, nil
			}
		}
		return rows, n, nil
	}
	who, kind, head := d.who, d.kind, d.head
	for i, k := range ks {
		if i == 4 {
			break
		}
		x, m, e := d.rows(k)
		if e != nil {
			continue
		}
		if d.rep != "" || len(drugRows(x)) > 0 {
			return x, m, nil
		}
		if m > n {
			n, kind, head = m, d.kind, d.head
		}
	}
	d.who, d.kind, d.head = who, kind, head
	return rows, n, nil
}

var (
	found  []uintptr
	findCB = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if v, _, _ := pVisible.Call(h); v != 0 {
			if ic, _, _ := pIconic.Call(h); ic == 0 {
				if t, exe := winInfo(h); watched(t, exe) {
					found = append(found, h)
				}
			}
		}
		return 1
	})
	ask = make(chan chan string)
)

var sayfaSonu = regexp.MustCompile(`:\s*\d+\.\d{3,}$`) // en alttaki sürüm yazısı

// readDrugs: önce etkin pencereye, sonra açık duran Medula/Botanik pencerelerine bakar.
func readDrugs(d *reader) string {
	d.seenRep, d.seenHasta = "", ""
	found = nil
	pEnumWin.Call(findCB, 0) // üstteki pencereden alttakine doğru gelir
	var bos []uintptr        // okunan ama ilaç satırı olmayan üst pencereler
	for i, h := range found {
		if i == 10 {
			break
		}
		if rows, _, e := d.deep(h); e == nil {
			if d.seenRep == "" {
				d.seenRep = d.rep
			}
			gecEkran := false
			for _, k := range d.docs {
				g := gecmisDoc(k) != nil
				gecEkran = gecEkran || g
				if d.seenHasta == "" && (g || rowsDoc(k) == nil) {
					d.seenHasta = hastaDoc(k, d.sonAd, time.Now())
				}
			}
			if gecEkran { // geçmiş tablosu reçete değildir, etiket listesine alınmaz
				bos = append(bos, h)
				continue
			}
			x := drugRows(rows)
			if d.seenRep != "" && len(x) > 0 && !medRow.MatchString(x[0]) {
				continue
			}
			if len(x) > 0 && isSale(x) && hiddenBy(h, bos) {
				continue // altta kalmış eski satış penceresi
			}
			if len(x) > 0 {
				return d.who + "\x00" + strings.Join(x, "\n")
			}
			bos = append(bos, h)
		}
	}
	return ""
}

// screenDrugs: kısayol tuşu için ekrandaki ilaç satırlarını ister.
func screenDrugs() string {
	c := make(chan string, 1)
	select {
	case ask <- c:
	case <-time.After(3 * time.Second):
		return ""
	}
	select {
	case s := <-c:
		return s
	case <-time.After(8 * time.Second):
		return ""
	}
}

func watchLoop() {
	runtime.LockOSThread()
	d, err := newReader()
	last, pend := "", ""
	lastRep, pendRep, lastHasta := "", "", ""
	sale := false
	var gate pace
	tik := 200 * time.Millisecond
	var tus, fare time.Time // klavyeye ve sol tuşa son basış
	for {
		select {
		case c := <-ask:
			if err != nil {
				c <- ""
			} else {
				c <- readDrugs(d)
			}
			continue
		case <-tanitCh:
			time.Sleep(6 * time.Second)
			h, _, _ := pForeWin.Call()
			_, exe := winInfo(h)
			send("tanit", tanit(exe))
			front()
			continue
		case <-probe:
			time.Sleep(6 * time.Second)
			if err != nil {
				send("probe", err.Error())
			} else {
				send("probe", report(d))
			}
			front()
			continue
		case <-time.After(tik):
		}
		mu.Lock()
		on := cfg.Watch && len(clients) > 0
		mu.Unlock()
		if !on || err != nil {
			last, pend, sale = "", "", false
			gate = pace{}
			continue
		}
		now, onde := time.Now(), ondeMi()
		if tiklandi() { // Enter'ı yazildi'dan önce gör
			fare, gate.teyitN = now, 0
		}
		if yazildi() {
			tus = now
		}
		if gate.uyuyor(now, onde) { // başka bir programda çalışılıyor: ekrana hiç bakma
			tik = gate.ara(now, onde, 0)
			olay("başka programdasınız, ekran okunmuyor")
			continue
		}
		gate.tik = fare
		if !gate.bakilsin(now, now.Sub(fare), bosta()) { // tıklama yokken ekrana seyrek bak
			tik = 300 * time.Millisecond
			continue
		}
		gate.bakt = now
		fp := look()
		go1, full := gate.due(now, fp, onde, now.Sub(tus))
		tik = gate.ara(now, onde, bosta())
		if !go1 {
			continue
		}
		d.full = full
		s := readDrugs(d)
		d.full = false
		gate.done(now, time.Now(), fp)
		olay("okundu, yaklaşık %d ms, %d ilaç satırı, rapor ekranı: %v, sayfa tam: %v", sure(gate.took), strings.Count(s, "\n")+min(1, len(s)), d.seenRep != "", d.tam)
		if p := d.seenRep; p != "" && p == pendRep && p != lastRep {
			lastRep = p
			send("rapor", p)
		} else if p == "" && pendRep == "" && lastRep != "" {
			lastRep = ""
			send("raporson", "")
		}
		gate.again = d.seenRep != pendRep || s != pend // değişikliği hemen bir kez daha oku
		if !gate.again && (s == last || s == "") && d.seenRep == lastRep {
			if t := gate.teyitN; true {
				gate.ayni(time.Now(), time.Since(fare))
				if gate.teyitN > t {
					olay("tıklamadan sonra içerik aynı, yeniden bakılacak")
				}
			}
		}
		tik = gate.ara(time.Now(), onde, 0)
		pendRep = d.seenRep
		if p := d.seenHasta; p != "" && p != lastHasta {
			lastHasta = p
			send("hasta", p)
		}
		_, body, _ := strings.Cut(s, "\x00")
		isS := s != "" && isSale(strings.Split(body, "\n"))
		// Reçete, ekran iki okumada aynı kalınca gider; yarım yüklenen reçete alınmasın. Satış satır satır büyür, beklemez.
		if s != "" && (s == pend || isS || d.tam) && s != last {
			last, sale = s, isS
			if !isS {
				w, _, _ := strings.Cut(s, "\x00")
				d.sonAd, _, _ = strings.Cut(w, "\x01")
				lastHasta = "" // aynı ekran yeni reçetenin hastası için yeniden değerlendirilsin
			}
			send("auto", s)
			olay("yeni içerik etiketlere gönderildi")
		}
		if s == "" && pend == "" {
			if sale {
				send("satisson", "")
			}
			last, sale = "", false
		}
		pend = s
	}
}
