package main

import (
	"fmt"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Üst üste iki satış formu ve kalabalık bir ürün listesi: altta kalan eski satış okunmamalı, satış tablosu tek başına okunabilmeli.
func TestSatisPenceresi(t *testing.T) {
	const liste = 400
	hw := make(chan uintptr)
	go func() { // pencereler, gerçekteki gibi, ileti işleyen ayrı bir iş parçacığında
		runtime.LockOSThread()
		mk := func(cls, txt string, par uintptr, x, y, w, h int) uintptr {
			st := uintptr(0x50000000)
			if par == 0 {
				st = 0x10CF0000
			}
			r, _, _ := pMkWin.Call(0, uintptr(unsafe.Pointer(u16(cls))), uintptr(unsafe.Pointer(u16(txt))), st, uintptr(x), uintptr(y), uintptr(w), uintptr(h), par, 0, 0, 0)
			return r
		}
		top := mk("Static", "Botanik deneme", 0, 50, 50, 800, 500)
		form := func(bar, ad string) uintptr {
			f := mk("Static", "", top, 0, 0, 780, 440)
			g := mk("Static", "", f, 10, 60, 700, 300)
			mk("Static", bar, g, 5, 5, 120, 20)
			mk("Static", ad, g, 130, 5, 200, 20)
			return f
		}
		form("8699578010690", "ESKI ILAC 50 MG")
		yeni := form("8699543010021", "YENI ILAC 25 MG")
		pSetPos.Call(yeni, 0, 0, 0, 0, 0, 3)
		yan := mk("Static", "", top, 0, 445, 780, 20)
		for i := range liste {
			mk("Static", fmt.Sprintf("urun %d", i), yan, i, 0, 40, 18)
		}
		hw <- top
		var m [8]uintptr
		get := u32.NewProc("GetMessageW")
		for {
			if r, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
				return
			}
			pDisp.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	top := <-hw
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	time.Sleep(500 * time.Millisecond)

	p := [2]int32{20, 70} // yeni satışın barkodu
	u32.NewProc("ClientToScreen").Call(top, uintptr(unsafe.Pointer(&p)))
	g := childAt(top, p[0], p[1])
	if r := winRect(g); r[2]-r[0] != 700 || r[3]-r[1] != 300 {
		t.Fatal("ızgara bulunamadı", r)
	}
	if syscall.NewLazyDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil {
		t.Skip("Wine ekran okumayı desteklemiyor")
	}
	d, err := newReader()
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	rows, n, err := d.rows(top)
	t1 := time.Now()
	t.Log("tam:", drugRows(rows), n, err, t1.Sub(t0))
	x := d.learn(top)
	t2 := time.Now()
	q, _ := d.quick(top)
	t.Log("öğren:", x, t2.Sub(t1), "kısa:", q, time.Since(t2))
	if len(x) != 1 || x[0] != "8699543010021\tYENI ILAC 25 MG" || len(q) != 1 || q[0] != x[0] {
		t.Fatal("üstteki satış ayrılamadı")
	}
}
