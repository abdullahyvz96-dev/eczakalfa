// Ekran düğmesi (her zaman üstte duran küçük pencere) ve bilgisayara kurma.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	gdi     = syscall.NewLazyDLL("gdi32.dll")
	sh32    = syscall.NewLazyDLL("shell32.dll")
	pRegCls = u32.NewProc("RegisterClassExW")
	pMkWin  = u32.NewProc("CreateWindowExW")
	pDefWin = u32.NewProc("DefWindowProcW")
	pDisp   = u32.NewProc("DispatchMessageW")
	pPostM  = u32.NewProc("PostMessageW")
	pInval  = u32.NewProc("InvalidateRect")
	pTimer  = u32.NewProc("SetTimer")
	pKillT  = u32.NewProc("KillTimer")
	pBegin  = u32.NewProc("BeginPaint")
	pEnd    = u32.NewProc("EndPaint")
	pCurPos = u32.NewProc("GetCursorPos")
	pWinRc  = u32.NewProc("GetWindowRect")
	pSetPos = u32.NewProc("SetWindowPos")
	pCapt   = u32.NewProc("SetCapture")
	pRelCap = u32.NewProc("ReleaseCapture")
	pMetric = u32.NewProc("GetSystemMetrics")
	pCursor = u32.NewProc("LoadCursorW")
	pSetRgn = u32.NewProc("SetWindowRgn")
	pDrawT  = u32.NewProc("DrawTextW")
	pBrush  = gdi.NewProc("CreateSolidBrush")
	pPen    = gdi.NewProc("CreatePen")
	pSelect = gdi.NewProc("SelectObject")
	pDelObj = gdi.NewProc("DeleteObject")
	pRound  = gdi.NewProc("RoundRect")
	pRgn    = gdi.NewProc("CreateRoundRectRgn")
	pFont   = gdi.NewProc("CreateFontW")
	pTxtCol = gdi.NewProc("SetTextColor")
	pBkMode = gdi.NewProc("SetBkMode")
	pKnown  = sh32.NewProc("SHGetKnownFolderPath")
	pFreeTM = ole.NewProc("CoTaskMemFree")

	btn      uintptr
	btnCount int
	btnWarn  int // SUT sınırı aşılan ilaç sayısı
	blink    int // kalan yanıp sönme adımı, yalnızca düğme iş parçacığında
	warned   int
	btnRep   int // 1 rapor uygun, 2 uygun değil, 3 bakılmalı
	cfgMu    sync.Mutex
)

const btnW, btnH = 76, 64

func saveCfg() error {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	mu.Lock()
	j, _ := json.Marshal(cfg)
	mu.Unlock()
	return writeFile("ayar.json", j)
}

func u16(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func rgb(r, g, b uintptr) uintptr {
	return r | g<<8 | b<<16
}

func box(dc uintptr, x1, y1, x2, y2, r int, col uintptr) {
	b, _, _ := pBrush.Call(col)
	p, _, _ := pPen.Call(0, 1, col)
	ob, _, _ := pSelect.Call(dc, b)
	op, _, _ := pSelect.Call(dc, p)
	pRound.Call(dc, uintptr(x1), uintptr(y1), uintptr(x2), uintptr(y2), uintptr(r), uintptr(r))
	pSelect.Call(dc, ob)
	pSelect.Call(dc, op)
	pDelObj.Call(b)
	pDelObj.Call(p)
}

func label(dc uintptr, s string, x1, y1, x2, y2 int32, size int, col uintptr) {
	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	f, _, _ := pFont.Call(uintptr(-size), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
	of, _, _ := pSelect.Call(dc, f)
	pBkMode.Call(dc, 1)
	pTxtCol.Call(dc, col)
	t, _ := syscall.UTF16FromString(s)
	rc := [4]int32{x1, y1, x2, y2}
	pDrawT.Call(dc, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)-1), uintptr(unsafe.Pointer(&rc)), 1|4|0x20)
	pSelect.Call(dc, of)
	pDelObj.Call(f)
}

var drag struct {
	on, moved      bool
	cx, cy, wx, wy int32
}

func btnProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x0F: // çizim
		var ps [80]byte
		dc, _, _ := pBegin.Call(h, uintptr(unsafe.Pointer(&ps)))
		mu.Lock()
		n, wr, rp := btnCount, btnWarn, btnRep
		mu.Unlock()
		if rp > 0 {
			back, panel, t, ink := rgb(20, 92, 48), rgb(38, 150, 80), "uygun", rgb(255, 255, 255)
			if rp == 2 {
				back, panel, t = rgb(28, 26, 26), rgb(215, 20, 40), "uygun değil"
				if blink%2 == 1 {
					back, panel = panel, back
				}
			} else if rp == 3 {
				back, panel, t, ink = rgb(28, 26, 26), rgb(255, 224, 74), "bakın", rgb(28, 26, 26)
			}
			box(dc, 0, 0, btnW, btnH, 18, back)
			box(dc, 7, 8, btnW-7, 40, 6, panel)
			label(dc, "RAPOR", 7, 8, btnW-7, 40, 16, ink)
			label(dc, t, 0, 41, btnW, 60, 12, rgb(255, 255, 255))
			pEnd.Call(h, uintptr(unsafe.Pointer(&ps)))
			return 0
		}
		if wr > 0 {
			back, panel := rgb(28, 26, 26), rgb(215, 20, 40)
			if blink%2 == 1 {
				back, panel = panel, back
			}
			box(dc, 0, 0, btnW, btnH, 18, back)
			box(dc, 9, 8, btnW-9, 40, 6, panel)
			label(dc, "SUT", 9, 8, btnW-9, 40, 21, rgb(255, 255, 255))
			label(dc, "kontrol edin", 0, 41, btnW, 60, 11, rgb(255, 255, 255))
			pEnd.Call(h, uintptr(unsafe.Pointer(&ps)))
			return 0
		}
		box(dc, 0, 0, btnW, btnH, 18, rgb(12, 103, 128))
		if n > 0 {
			box(dc, 9, 8, btnW-9, 40, 6, rgb(255, 224, 74))
			label(dc, strconv.Itoa(n), 9, 8, btnW-9, 40, 24, rgb(28, 26, 26))
			label(dc, "etiket", 0, 41, btnW, 60, 13, rgb(255, 255, 255))
		} else {
			box(dc, 16, 11, btnW-16, 37, 6, rgb(255, 224, 74))
			box(dc, 22, 17, 46, 21, 2, rgb(28, 26, 26))
			box(dc, 22, 26, 53, 29, 2, rgb(28, 26, 26))
			label(dc, "EczaKalfa", 0, 41, btnW, 60, 12, rgb(255, 255, 255))
		}
		pEnd.Call(h, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x21: // tıklanınca odağı Medula'dan alma
		return 3
	case 0x201:
		var p [2]int32
		var r [4]int32
		pCurPos.Call(uintptr(unsafe.Pointer(&p)))
		pWinRc.Call(h, uintptr(unsafe.Pointer(&r)))
		drag.on, drag.moved = true, false
		drag.cx, drag.cy, drag.wx, drag.wy = p[0], p[1], r[0], r[1]
		pCapt.Call(h)
		return 0
	case 0x200:
		if drag.on {
			var p [2]int32
			pCurPos.Call(uintptr(unsafe.Pointer(&p)))
			dx, dy := p[0]-drag.cx, p[1]-drag.cy
			if dx*dx+dy*dy > 36 {
				drag.moved = true
			}
			if drag.moved {
				pSetPos.Call(h, 0, uintptr(drag.wx+dx), uintptr(drag.wy+dy), 0, 0, 1|4|0x10)
			}
		}
		return 0
	case 0x202:
		if drag.on {
			drag.on = false
			pRelCap.Call()
			if drag.moved {
				var r [4]int32
				pWinRc.Call(h, uintptr(unsafe.Pointer(&r)))
				mu.Lock()
				cfg.X, cfg.Y, cfg.Placed = int(r[0]), int(r[1]), true
				mu.Unlock()
				go saveCfg()
			} else {
				front()
			}
		}
		return 0
	case 0x113: // yanıp sönme
		if blink > 0 {
			blink--
		} else {
			pKillT.Call(h, 1)
		}
		pInval.Call(h, 0, 0)
		return 0
	case 0x8002: // sayı veya görünürlük değişti
		mu.Lock()
		on, wr := cfg.Button, btnWarn
		if btnRep == 2 {
			wr += 100
		}
		mu.Unlock()
		if wr > warned {
			blink = 12
			pTimer.Call(h, 1, 400, 0)
		} else if wr == 0 {
			blink = 0
		}
		warned = wr
		if on {
			pShow.Call(h, 8)
			pInval.Call(h, 0, 0)
		} else {
			pShow.Call(h, 0)
		}
		return 0
	}
	r, _, _ := pDefWin.Call(h, m, w, l)
	return r
}

func buttonLoop() {
	runtime.LockOSThread()
	cls := u16("EczaKalfaDugme")
	cur, _, _ := pCursor.Call(0, 32649)
	type wndClass struct {
		size, style              uint32
		proc                     uintptr
		cbCls, cbWnd             int32
		inst, icon, cursor, back uintptr
		menu, name, small        uintptr
	}
	wc := wndClass{proc: syscall.NewCallback(btnProc), cursor: cur, name: cls}
	wc.size = uint32(unsafe.Sizeof(wc))
	pRegCls.Call(uintptr(unsafe.Pointer(&wc)))
	met := func(i uintptr) int { r, _, _ := pMetric.Call(i); return int(int32(r)) }
	mu.Lock()
	x, y, ok := cfg.X, cfg.Y, cfg.Placed
	mu.Unlock()
	vx, vy, vw, vh := met(76), met(77), met(78), met(79)
	if !ok || x < vx || y < vy || x+btnW > vx+vw || y+btnH > vy+vh {
		x, y = met(0)-btnW-24, met(1)-btnH-120
	}
	h, _, _ := pMkWin.Call(0x8|0x80|0x08000000, cls, u16("Etiket düğmesi"), 0x80000000, uintptr(x), uintptr(y), btnW, btnH, 0, 0, 0, 0)
	if h == 0 {
		return
	}
	r, _, _ := pRgn.Call(0, 0, btnW+1, btnH+1, 18, 18)
	pSetRgn.Call(h, r, 1)
	mu.Lock()
	btn = h
	mu.Unlock()
	pPostM.Call(h, 0x8002, 0, 0)
	var m msg
	for {
		if r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		pDisp.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func refreshButton(n int) {
	mu.Lock()
	if n >= 0 {
		btnCount = n
	}
	h := btn
	mu.Unlock()
	if h != 0 {
		pPostM.Call(h, 0x8002, 0, 0)
	}
}

// ---- kurulum ----

var (
	idDesktop = syscall.GUID{Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C, Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
	idStartup = syscall.GUID{Data1: 0xB97D20BB, Data2: 0xF46A, Data3: 0x4C97, Data4: [8]byte{0xBA, 0x10, 0x5E, 0x36, 0x08, 0x43, 0x08, 0x54}}
	clsidLink = syscall.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidLink   = syscall.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidFile   = syscall.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

var testKlasor string // testler gerçek masaüstüne dokunmasın

func folder(id *syscall.GUID) string {
	if testKlasor != "" {
		return testKlasor
	}
	var p uintptr
	r, _, _ := pKnown.Call(uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if failed(r) || p == 0 {
		return ""
	}
	defer pFreeTM.Call(p)
	var b [1024]uint16
	for i := range b {
		pCopyMem.Call(uintptr(unsafe.Pointer(&b[i])), p+uintptr(i*2), 2)
		if b[i] == 0 {
			break
		}
	}
	return syscall.UTF16ToString(b[:])
}

func installedPath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "EczaKalfa", "EczaKalfa.exe")
}
func deskLink() string  { return filepath.Join(folder(&idDesktop), "EczaKalfa.lnk") }
func startLink() string { return filepath.Join(folder(&idStartup), "EczaKalfa.lnk") }

// tasi: önceki adla kurulu kopyanın yerine yenisini kurar, eski kısayolları kaldırır.
func tasi() bool {
	if fileExists(installedPath()) {
		return false
	}
	var eski [][2]string
	for _, a := range eskiAdlar {
		if fileExists(filepath.Join(os.Getenv("LOCALAPPDATA"), a[0], a[0]+".exe")) {
			eski = append(eski, a)
		}
	}
	if len(eski) == 0 || install() != nil {
		return false
	}
	for _, a := range eski {
		os.Remove(filepath.Join(folder(&idDesktop), a[1]+".lnk"))
		if l := filepath.Join(folder(&idStartup), a[1]+".lnk"); fileExists(l) && setAutostart(true) == nil {
			os.Remove(l)
		}
		os.RemoveAll(filepath.Join(os.Getenv("LOCALAPPDATA"), a[0]))
	}
	return true
}

// installState: "bu" kurulu kopya çalışıyor, "eski" kurulu ama başka kopya çalışıyor, "yok" kurulu değil.
func installState() string {
	me, _ := os.Executable()
	if strings.EqualFold(filepath.Clean(me), filepath.Clean(installedPath())) {
		return "bu"
	}
	if fileExists(installedPath()) {
		return "eski"
	}
	return "yok"
}

func makeLink(at, target string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pCoInit.Call(0, 0)
	var l, f com
	if r, _, _ := pCoMake.Call(uintptr(unsafe.Pointer(&clsidLink)), 0, 1, uintptr(unsafe.Pointer(&iidLink)), uintptr(unsafe.Pointer(&l))); failed(r) || l == 0 {
		return errors.New("kısayol oluşturulamadı")
	}
	defer l.release()
	l.call(20, u16(target))
	l.call(9, u16(filepath.Dir(target)))
	l.call(7, u16("Eczane ilaç tarif etiketleri"))
	l.call(17, u16(target), 0)
	if r := l.call(0, uintptr(unsafe.Pointer(&iidFile)), uintptr(unsafe.Pointer(&f))); failed(r) || f == 0 {
		return errors.New("kısayol kaydedilemedi")
	}
	defer f.release()
	if r := f.call(6, u16(at), 1); failed(r) {
		return errors.New("kısayol yazılamadı")
	}
	return nil
}

func install() error {
	if deneme {
		return errDeneme
	}
	me, err := os.Executable()
	if err != nil {
		return err
	}
	to := installedPath()
	if installState() != "bu" {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		in, err := os.Open(me)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(to + ".yeni")
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if e := out.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
		if err := os.Rename(to+".yeni", to); err != nil {
			return err
		}
	}
	os.WriteFile(versionFile(), []byte(strconv.Itoa(surum)), 0o644)
	return makeLink(deskLink(), to)
}

var wipe bool // kaldırırken kayıtların da silinmesi istendi

// uninstall: kurulu kopyayı ve kısayolları kaldırır. Kayıtlara dokunmaz.
func uninstall() error {
	if deneme {
		return errDeneme
	}
	to := installedPath()
	if !filepath.IsAbs(to) || !fileExists(to) {
		return errors.New("program bilgisayara kurulu değil")
	}
	if err := setAutostart(false); err != nil {
		return err
	}
	if l := deskLink(); fileExists(l) {
		os.Remove(l)
	}
	if installState() == "bu" { // çalışan dosya silinemez, geçici klasöre taşınır
		if err := os.Rename(to, filepath.Join(os.TempDir(), fmt.Sprintf("EczaKalfa-kaldirilan-%d.exe", os.Getpid()))); err != nil {
			return errors.New("program dosyası kaldırılamadı")
		}
	}
	if err := os.RemoveAll(filepath.Dir(to)); err != nil {
		return errors.New("program klasörü silinemedi, programı kapatıp yeniden deneyin")
	}
	return nil
}

// wipeData: yalnızca programın kendi kayıt klasörünü siler.
func wipeData(d string) {
	base := os.Getenv("APPDATA")
	if base == "" || !filepath.IsAbs(d) || filepath.Dir(d) != filepath.Clean(base) {
		return
	}
	for i := 0; i < 10 && os.RemoveAll(d) != nil; i++ {
		time.Sleep(500 * time.Millisecond)
	}
}

func versionFile() string { return filepath.Join(filepath.Dir(installedPath()), "surum.txt") }

// autoUpdate: kurulu bir kopya varsa ve bu dosya ondan yeniyse kuruluyu günceller.
func autoUpdate() bool {
	if tasi() {
		return true
	}
	if installState() != "eski" {
		return false
	}
	b, _ := os.ReadFile(versionFile())
	old, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return old < surum && install() == nil
}

func setAutostart(on bool) error {
	if deneme {
		return errDeneme
	}
	if !on {
		if err := os.Remove(startLink()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if !fileExists(installedPath()) {
		return errors.New("önce programı bilgisayara kurun")
	}
	return makeLink(startLink(), installedPath())
}

// simgeYenile: simge değişince Windows masaüstünde eskisini göstermeyi sürdürebilir; yeni simge bir kez duyurulur.
func simgeYenile() {
	const simge = "petrol"
	if b, _ := os.ReadFile(filepath.Join(dir, "simge")); string(b) == simge {
		return
	}
	if p := sh32.NewProc("SHChangeNotify"); p.Find() == nil {
		for _, l := range []string{deskLink(), startLink()} {
			if fileExists(l) {
				p.Call(0x2000, 0x1005, u16(l), 0) // SHCNE_UPDATEITEM, yol, bekle
			}
		}
		p.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED: simge belleğini tazele
	}
	writeFile("simge", []byte(simge))
}
