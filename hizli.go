// Ekranı seyrek ve az okumak için: önce pencerenin görüntüsü değişti mi diye bakılır, değiştiyse yalnızca satış ızgarası okunur.
// Görüntü yalnızca bellekte özetlenir, kaydedilmez.
package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"
)

var (
	pGetDC   = u32.NewProc("GetDC")
	pRelDC   = u32.NewProc("ReleaseDC")
	pChildPt = u32.NewProc("ChildWindowFromPointEx")
	pToCli   = u32.NewProc("ScreenToClient")
	pParent  = u32.NewProc("GetAncestor")
	pIsWin   = u32.NewProc("IsWindow")
	pGetWin  = u32.NewProc("GetWindow")
	pMemDC   = gdi.NewProc("CreateCompatibleDC")
	pDelDC   = gdi.NewProc("DeleteDC")
	pDIB     = gdi.NewProc("CreateDIBSection")
	pBlt     = gdi.NewProc("BitBlt")
	pFlush   = gdi.NewProc("GdiFlush")

	doseLike = regexp.MustCompile(`(?i)(?:Günde|Haftada|Ayda|Yılda)\t|\d\s*x\s*\d`)
)

// isSale: satırların hiçbirinde doz yoksa perakende satıştır.
func isSale(rows []string) bool {
	return !slices.ContainsFunc(rows, doseLike.MatchString)
}

// pace: ne zaman okunacağı. Okuma Medula'yı ve Botanik'i beklettiği için yalnızca gerektiğinde yapılır:
// pencere öndeyken, görüntü değişip durulunca. Okuma ne kadar sürüyorsa arası o kadar açılır.
type pace struct {
	end    time.Time
	took   time.Duration
	seen   []uint32  // son okunan görüntü
	son    []uint32  // son bakılan görüntü
	ilk    time.Time // okunmamış değişikliğin ilk görüldüğü an
	onda   time.Time // izlenen pencerenin önde olduğu son an
	teyit  time.Time // metin eski kalmış olabilir: bu anda bir kez daha oku
	teyitN int
	again  bool
	bakt   time.Time // ekrana son bakılan an
	tik    time.Time // son tıklama ya da Enter
}

const (
	agirOkuma = 120 * time.Millisecond // bundan uzun süren okuma sayfayı bir an takar
	arkada    = 8 * time.Second        // pencere arkaya geçince bu kadar daha izlenir
)

func (p *pace) uyuyor(now time.Time, onde bool) bool {
	return !p.end.IsZero() && !onde && now.Sub(p.onda) > arkada
}

// bakilsin: pencerenin görüntüsünü almak da yüktür. Tıklamadan sonraki 6 saniyede sık, diğer zamanlarda 2-4 saniyede bir bakılır.
func (p *pace) bakilsin(now time.Time, tik, bos time.Duration) bool {
	if p.end.IsZero() || p.again || !p.teyit.IsZero() || tik < 6*time.Second || !p.ilk.IsZero() && tik < 15*time.Second {
		return true
	}
	ara := 2 * time.Second
	if bos > 20*time.Second {
		ara = 4 * time.Second
	}
	return now.Sub(p.bakt) >= ara
}

func (p *pace) due(now time.Time, fp []uint32, onde bool, yazma time.Duration) (read, full bool) {
	if p.end.IsZero() {
		p.onda = now
		return true, true
	}
	if onde {
		p.onda = now
	} else if p.uyuyor(now, onde) {
		return false, false
	}
	idle, agir := now.Sub(p.end), p.took >= agirOkuma
	durgun := !changed(p.son, fp)
	p.son = fp
	if agir && yazma < 500*time.Millisecond && idle < 5*time.Second {
		return false, false
	}
	if p.again { // reçete göründü, doğrulama okuması beklemesin
		return idle >= 100*time.Millisecond, false
	}
	if !p.teyit.IsZero() && !now.Before(p.teyit) {
		p.teyit = time.Time{}
		return true, false
	}
	if !changed(p.seen, fp) {
		p.ilk = time.Time{}
		if agir {
			return idle >= time.Minute, false
		}
		ok := idle >= max(15*time.Second, 8*p.took) // görüntüsü değişmeyen veya örtülü pencere için
		return ok, ok
	}
	if p.ilk.IsZero() {
		p.ilk = now
	}
	if agir && !p.tik.IsZero() && now.Sub(p.tik) > 15*time.Second && idle < 10*time.Second { // kaydırma: yeni sayfa açılmadı
		return false, false
	}
	if agir && !durgun && now.Sub(p.ilk) < 1200*time.Millisecond { // sayfa yükleniyor ya da kaydırılıyor
		return false, false
	}
	if idle >= max(5*time.Second, 8*p.took) && !agir {
		return true, true
	}
	return idle >= max(200*time.Millisecond, min(2*p.took, 3*time.Second)), false
}

// ayni: tıklamadan sonra görüntü değişti ama okunan metin eskisi. Edge metni görüntüden geç yenileyebilir,
// bir iki kez daha bakılır. Kaydırma tıklama olmadığı için bunu başlatmaz.
func (p *pace) ayni(now time.Time, tik time.Duration) {
	if p.took < agirOkuma || tik > 10*time.Second || p.teyitN >= 2 {
		return
	}
	p.teyitN++
	p.teyit = now.Add(time.Duration(p.teyitN) * 800 * time.Millisecond)
}

// ara: bir sonraki bakışa kadar beklenecek süre. bos: klavye ve fareye dokunulmayan süre.
func (p *pace) ara(now time.Time, onde bool, bos time.Duration) time.Duration {
	switch {
	case p.uyuyor(now, onde):
		return 500 * time.Millisecond
	case p.again:
		return 100 * time.Millisecond
	case !p.ilk.IsZero() || !p.teyit.IsZero():
		return 200 * time.Millisecond
	case bos < 5*time.Second:
		return 300 * time.Millisecond
	case bos < 20*time.Second:
		return 700 * time.Millisecond
	}
	return 1500 * time.Millisecond
}

func (p *pace) done(start, end time.Time, fp []uint32) {
	p.end, p.took, p.seen, p.ilk = end, end.Sub(start), fp, time.Time{}
}

// changed: imlecin yanıp sönmesi ve saat gibi birkaç küçük bölge değişiklik sayılmaz.
func changed(a, b []uint32) bool {
	if len(a) != len(b) || len(b) == 0 {
		return true
	}
	n := 0
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return n > 4
}

const tileW, tileH = 64, 16

// tiles: görüntüyü 64x16'lık bölgelere ayırıp her birinin özetini çıkarır.
func tiles(px []uint32, w, h int) []uint32 {
	nx := (w + tileW - 1) / tileW
	o := make([]uint32, nx*((h+tileH-1)/tileH))
	for y := 0; y < h; y += 2 { // yazı iki satırdan yüksektir, yarısına bakmak yeter
		row, base := px[y*w:(y+1)*w], y/tileH*nx
		for x, v := range row {
			k := base + x/tileW
			o[k] = (o[k] ^ v&0xffffff) * 16777619
		}
	}
	return o
}

// look: izlenen pencerelerin ekrandaki görüntüsünün özeti. Alınamazsa boş döner.
func look() []uint32 {
	found = nil
	pEnumWin.Call(findCB, 0)
	var o []uint32
	var gor [][4]int32
	for i, h := range found {
		if i == 4 {
			break
		}
		o = append(o, uint32(h))
		r := winRect(h)
		if slices.ContainsFunc(gor, func(q [4]int32) bool { return q[0] <= r[0] && q[1] <= r[1] && q[2] >= r[2] && q[3] >= r[3] }) {
			continue // bütünüyle üstteki pencerenin altında, görüntüsü zaten alındı
		}
		gor = append(gor, r)
		w, ht := int(r[2]-r[0]), int(r[3]-r[1])
		if w <= 0 || ht <= 0 || w > 8000 || ht > 8000 {
			continue
		}
		t := shot(int(r[0]), int(r[1]), w, ht)
		if t == nil {
			return nil
		}
		o = append(o, t...)
	}
	if len(found) == 0 {
		return []uint32{0}
	}
	return o
}

func winRect(h uintptr) (r [4]int32) {
	pWinRc.Call(h, uintptr(unsafe.Pointer(&r)))
	return
}

func shot(x, y, w, h int) []uint32 {
	sdc, _, _ := pGetDC.Call(0)
	if sdc == 0 {
		return nil
	}
	defer pRelDC.Call(0, sdc)
	mdc, _, _ := pMemDC.Call(sdc)
	if mdc == 0 {
		return nil
	}
	defer pDelDC.Call(mdc)
	bi := struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		comp, img     uint32
		xp, yp        int32
		used, imp, _0 uint32
	}{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
	var bits unsafe.Pointer
	bmp, _, _ := pDIB.Call(mdc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil
	}
	defer pDelObj.Call(bmp)
	old, _, _ := pSelect.Call(mdc, bmp)
	defer pSelect.Call(mdc, old)
	ok, _, _ := pBlt.Call(mdc, 0, 0, uintptr(w), uintptr(h), sdc, uintptr(x), uintptr(y), 0x00CC0020)
	if ok == 0 {
		return nil
	}
	pFlush.Call()
	return tiles(unsafe.Slice((*uint32)(bits), w*h), w, h)
}

// grid: bir pencerede satış satırlarını taşıyan denetimler.
type grid struct {
	wins []uintptr // boşsa bu pencerede işe yaramadı
	pts  [][2]int32
	who  string
	at   time.Time
}

// childAt: üstte duran başka programlardan etkilenmeden, h penceresinin bu noktada görünen denetimi.
func childAt(h uintptr, x, y int32) uintptr {
	w := h
	for range 40 {
		p := [2]int32{x, y}
		pToCli.Call(w, uintptr(unsafe.Pointer(&p)))
		c, _, _ := pChildPt.Call(w, uintptr(uint32(p[0]))|uintptr(uint32(p[1]))<<32, 1|4)
		if c == 0 || c == w {
			break
		}
		w = c
	}
	for w != h { // hücre düzenleme kutusuysa onu taşıyan ızgaraya çık
		if r := winRect(w); r[3]-r[1] >= 60 {
			break
		}
		w, _, _ = pParent.Call(w, 1)
		if w == 0 {
			return h
		}
	}
	return w
}

// learn: tam okumadan sonra barkodların durduğu ızgarayı bulur ve yalnızca onu okur.
// Üst üste açık formlarda altta kalan formun satırları böylece elenir.
func (d *reader) learn(h uintptr) []string {
	if g := d.grids[h]; g != nil && len(g.wins) == 0 && time.Since(g.at) < time.Minute {
		return nil
	}
	if len(d.grids) > 50 {
		clear(d.grids)
	}
	g := &grid{who: d.who, at: time.Now()}
	d.grids[h] = g
	var ws []uintptr
	var pts [][2]int32
	for _, b := range d.bars {
		x, y := (b.x1+b.x2)/2, b.mid()
		if w := childAt(h, x, y); w != h && !slices.Contains(ws, w) {
			ws, pts = append(ws, w), append(pts, [2]int32{x, y})
		}
	}
	if len(ws) == 0 || len(ws) > 4 {
		return nil
	}
	g.wins, g.pts = ws, pts
	rows := d.readGrid(g)
	if len(rows) == 0 {
		g.wins = nil
	}
	return rows
}

func (d *reader) readGrid(g *grid) []string {
	var o []string
	for _, w := range g.wins {
		if x, _, e := d.rows(w); e == nil {
			o = append(o, drugRows(x)...)
		}
	}
	d.who, d.rep = g.who, ""
	return o
}

// quick: ızgarası bilinen pencerede yalnızca ızgarayı okur. Izgara kapandı, örtüldü veya boşaldıysa tam okumaya bırakır.
func (d *reader) quick(h uintptr) ([]string, int) {
	g := d.grids[h]
	if d.full || g == nil || len(g.wins) == 0 {
		return nil, 0
	}
	for i, w := range g.wins {
		if ok, _, _ := pIsWin.Call(w); ok == 0 || childAt(h, g.pts[i][0], g.pts[i][1]) != w {
			delete(d.grids, h)
			return nil, 0
		}
	}
	x := d.readGrid(g)
	if len(x) == 0 {
		delete(d.grids, h)
	}
	return x, len(x)
}

// hiddenBy: h, aynı programın üstte duran ve satışı olmayan büyük bir penceresinin altında mı kalmış.
// O satışın kendi iletişim kutuları (sahibi h olan pencereler) sayılmaz.
func hiddenBy(h uintptr, top []uintptr) bool {
	_, exe := winInfo(h)
	r := winRect(h)
	for _, t := range top {
		if o, _, _ := pGetWin.Call(t, 4); o == h {
			continue
		}
		if _, e := winInfo(t); strings.EqualFold(e, exe) && covers(winRect(t), r) {
			return true
		}
	}
	return false
}

// covers: a, b'nin alanının en az yarısını örtüyor mu.
func covers(a, b [4]int32) bool {
	w := int64(min(a[2], b[2])) - int64(max(a[0], b[0]))
	h := int64(min(a[3], b[3])) - int64(max(a[1], b[1]))
	return w > 0 && h > 0 && 2*w*h >= int64(b[2]-b[0])*int64(b[3]-b[1])
}

// yazildi: son çağrıdan beri klavyeye basıldı mı (fare düğmeleri sayılmaz).
func yazildi() bool {
	o := false
	for k := uintptr(8); k < 255; k++ {
		if r, _, _ := pKeySt.Call(k); r&0x8001 != 0 {
			o = true
		}
	}
	return o
}

// olay: sorun bildirirken gösterilen son olaylar. Hasta, reçete ya da ilaç bilgisi yazılmaz.
var (
	olayMu sync.Mutex
	olayL  []string
	olaySn string
	olayN  int
)

func olay(f string, a ...any) {
	x := fmt.Sprintf(f, a...)
	olayMu.Lock()
	defer olayMu.Unlock()
	if x == olaySn && len(olayL) > 0 { // yinelenen olay tek satırda sayılır
		olayN++
		olayL[len(olayL)-1] = time.Now().Format("15:04:05 ") + x + fmt.Sprintf(" (%d kez)", olayN)
		return
	}
	olaySn, olayN = x, 1
	olayL = append(olayL, time.Now().Format("15:04:05 ")+x)
	if len(olayL) > 80 {
		olayL = olayL[len(olayL)-80:]
	}
}

func olaylar() string {
	olayMu.Lock()
	defer olayMu.Unlock()
	return strings.Join(olayL, "\n")
}

// sure: okuma süresi yuvarlanır ki benzer okumalar birleşsin.
func sure(d time.Duration) int64 { return (d.Milliseconds() + 25) / 50 * 50 }

var pKeySt = u32.NewProc("GetAsyncKeyState")

var pLastIn = u32.NewProc("GetLastInputInfo")

// bosta: klavye ve fareye ne kadardır dokunulmadığı.
func bosta() time.Duration {
	li := struct{ size, at uint32 }{size: 8}
	if r, _, _ := pLastIn.Call(uintptr(unsafe.Pointer(&li))); r == 0 {
		return 0
	}
	t, _, _ := k32.NewProc("GetTickCount").Call()
	return time.Duration(uint32(t)-li.at) * time.Millisecond
}

// tiklandi: son çağrıdan beri sol tuşa ya da Enter'a basıldı mı.
func tiklandi() bool {
	a, _, _ := pKeySt.Call(1)
	b, _, _ := pKeySt.Call(13)
	return (a|b)&0x8001 != 0
}

// ondeMi: öndeki pencere izlenen bir program mı.
func ondeMi() bool {
	h, _, _ := pForeWin.Call()
	return h != 0 && watched(winInfo(h))
}
