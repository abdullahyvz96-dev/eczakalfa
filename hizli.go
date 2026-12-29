// Ekranı seyrek ve az okumak için: önce pencerenin görüntüsü değişti mi diye bakılır, değiştiyse yalnızca satış ızgarası okunur.
// Görüntü yalnızca bellekte özetlenir, kaydedilmez.
package main

import (
	"regexp"
	"slices"
	"strings"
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

// pace: okuma aralığı. Okuma Botanik'i beklettiği için, okuma ne kadar sürüyorsa o kadar seyrek yapılır.
type pace struct {
	end   time.Time
	took  time.Duration
	seen  []uint32
	again bool
}

func (p *pace) due(now time.Time, fp []uint32) (read, full bool) {
	if p.end.IsZero() {
		return true, true
	}
	idle := now.Sub(p.end)
	if idle >= max(5*time.Second, 8*p.took) { // görüntüsü değişmeyen veya örtülü pencere için
		return true, true
	}
	if idle < max(200*time.Millisecond, min(2*p.took, 3*time.Second)) {
		return false, false
	}
	return p.again || changed(p.seen, fp), false
}

func (p *pace) done(start, end time.Time, fp []uint32) {
	p.end, p.took, p.seen = end, end.Sub(start), fp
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
	for y := 0; y < h; y++ {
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
	for i, h := range found {
		if i == 4 {
			break
		}
		o = append(o, uint32(h))
		r := winRect(h)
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
