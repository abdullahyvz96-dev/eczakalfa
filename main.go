// EczaKalfa: 127.0.0.1 üzerinde çalışan yerel arayüz + Windows kısayol tuşu.
package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var addr = "127.0.0.1:48317"
var title = "EczaKalfa"

// eskiBaslik: pencere başlığı önceki sürümlerden birine mi ait.
func eskiBaslik(t string) bool { return t == "tarifEt" || t == "İlaç tarif programı" }

// surum: her gönderilen sürümde artar.
const surum = 83

//go:embed index.html
var page string

type config struct {
	Hotkey  string   `json:"hotkey"`
	Silent  bool     `json:"silent"`
	Ask     bool     `json:"ask"`     // her seferinde yazıcı penceresi istendi
	Printer string   `json:"printer"` // hatırlanan etiket yazıcısı
	Watch   bool     `json:"watch"`
	Button  bool     `json:"button"`
	Update  bool     `json:"update"`
	Erken   bool     `json:"erken"` // ön sürümleri de al (geliştiren eczane)
	X       int      `json:"x"`
	Y       int      `json:"y"`
	Placed  bool     `json:"placed"`
	Prog    []string `json:"prog"` // kullanıcının tanıttığı eczane programları
}

var (
	mu       sync.Mutex
	cfg      = config{Hotkey: "Ctrl+Shift+E", Watch: true, Button: true, Update: true}
	dir      string
	token    string
	clients  = map[chan string]bool{}
	seen     bool
	restart  bool
	hotOK    bool
	hkThread uint32

	u32 = syscall.NewLazyDLL("user32.dll")
	k32 = syscall.NewLazyDLL("kernel32.dll")

	pMsgBox   = u32.NewProc("MessageBoxW")
	pRegHot   = u32.NewProc("RegisterHotKey")
	pUnregHot = u32.NewProc("UnregisterHotKey")
	pGetMsg   = u32.NewProc("GetMessageW")
	pPostThr  = u32.NewProc("PostThreadMessageW")
	pKeybd    = u32.NewProc("keybd_event")
	pKeyState = u32.NewProc("GetAsyncKeyState")
	pClipSeq  = u32.NewProc("GetClipboardSequenceNumber")
	pOpenClip = u32.NewProc("OpenClipboard")
	pCloseCl  = u32.NewProc("CloseClipboard")
	pGetClip  = u32.NewProc("GetClipboardData")
	pEnumWin  = u32.NewProc("EnumWindows")
	pWinText  = u32.NewProc("GetWindowTextW")
	pVisible  = u32.NewProc("IsWindowVisible")
	pIconic   = u32.NewProc("IsIconic")
	pShow     = u32.NewProc("ShowWindow")
	pFore     = u32.NewProc("SetForegroundWindow")
	pThreadID = k32.NewProc("GetCurrentThreadId")
	pLock     = k32.NewProc("GlobalLock")
	pUnlock   = k32.NewProc("GlobalUnlock")
	pSize     = k32.NewProc("GlobalSize")
	pCopyMem  = k32.NewProc("RtlMoveMemory")
)

// Kısayol seçenekleri: değiştirici tuşlar ve sanal tuş kodu.
var hotkeys = map[string][2]uintptr{
	"Ctrl+Shift+E": {2 | 4, 'E'}, "F8": {0, 0x77}, "F9": {0, 0x78}, "F10": {0, 0x79}, "Pause": {0, 0x13},
}

func msgBox(s string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(s)
	pMsgBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40000)
}

func writeFile(name string, b []byte) error {
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return err
	}
	if old, err := os.ReadFile(p); err == nil && len(old) > 0 {
		os.WriteFile(p+".yedek", old, 0o600)
	}
	if name == "kayitlar.json" {
		gunlukYedek(b, time.Now())
	}
	return os.Rename(p+".tmp", p)
}

const yedekGun = 7

// gunlukYedek: tariflerin her günkü son hali, yedi gün.
func gunlukYedek(b []byte, now time.Time) {
	d := filepath.Join(dir, "yedekler")
	if os.MkdirAll(d, 0o700) != nil {
		return
	}
	p := filepath.Join(d, "kayitlar-"+now.Format("2006-01-02")+".json")
	if os.WriteFile(p+".tmp", b, 0o600) != nil || os.Rename(p+".tmp", p) != nil {
		return
	}
	l, _ := filepath.Glob(filepath.Join(d, "kayitlar-*.json")) // ada göre, yani tarihe göre sıralı
	for i := 0; i < len(l)-yedekGun; i++ {
		os.Remove(l[i])
	}
}

func readJSON(name string) []byte {
	for _, s := range []string{"", ".yedek"} {
		if b, err := os.ReadFile(filepath.Join(dir, name+s)); err == nil && json.Valid(b) {
			return b
		}
	}
	if name == "kayitlar.json" { // ikisi de bozuksa son sağlam günlük yedek
		l, _ := filepath.Glob(filepath.Join(dir, "yedekler", "kayitlar-*.json"))
		for i := len(l) - 1; i >= 0; i-- {
			if b, err := os.ReadFile(l[i]); err == nil && json.Valid(b) {
				return b
			}
		}
	}
	return nil
}

func send(kind, text string) {
	who := ""
	if i := strings.IndexByte(text, 0); i >= 0 { // ekrandan okunanlarda: hasta adı, ayraç, satırlar
		who, text = text[:i], text[i+1:]
	}
	b, _ := json.Marshal(map[string]string{"type": kind, "text": text, "who": who})
	mu.Lock()
	defer mu.Unlock()
	for c := range clients {
		select {
		case c <- string(b):
		default:
		}
	}
}

func clipText() (string, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for i := 0; i < 20; i++ {
		if r, _, _ := pOpenClip.Call(0); r != 0 {
			defer pCloseCl.Call()
			h, _, _ := pGetClip.Call(13)
			if h == 0 {
				return "", false
			}
			p, _, _ := pLock.Call(h)
			if p == 0 {
				return "", false
			}
			defer pUnlock.Call(h)
			n, _, _ := pSize.Call(h)
			if n < 2 || n > 4<<20 {
				return "", false
			}
			buf := make([]uint16, n/2)
			pCopyMem.Call(uintptr(unsafe.Pointer(&buf[0])), p, uintptr(len(buf)*2))
			s := syscall.UTF16ToString(buf)
			return s, strings.TrimSpace(s) != ""
		}
		time.Sleep(25 * time.Millisecond)
	}
	return "", false
}

// Etkin pencerede Ctrl+C yapar. Pano değişmezse eski içerik asla kullanılmaz:
// önceki hastanın reçetesi olabilir.
func grab() {
	for i := 0; i < 60; i++ {
		down := false
		for _, k := range []uintptr{0x10, 0x11, 0x12, 'E'} {
			if r, _, _ := pKeyState.Call(k); r&0x8000 != 0 {
				down = true
			}
		}
		if !down {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	h, _, _ := pForeWin.Call()
	if t, exe := winInfo(h); watched(t, exe) {
		if s := screenDrugs(); s != "" {
			send("rx", s)
			return
		}
	}
	before, _, _ := pClipSeq.Call()
	for _, k := range [][2]uintptr{{0x11, 0}, {'C', 0}, {'C', 2}, {0x11, 2}} {
		pKeybd.Call(k[0], 0, k[1], 0)
	}
	for i := 0; i < 60; i++ {
		time.Sleep(25 * time.Millisecond)
		if now, _, _ := pClipSeq.Call(); now != before {
			time.Sleep(80 * time.Millisecond)
			if s, ok := clipText(); ok {
				send("rx", s)
				return
			}
			break
		}
	}
	send("nocopy", "")
	front()
}

var frontCB = syscall.NewCallback(func(h, _ uintptr) uintptr {
	var b [200]uint16
	pWinText.Call(h, uintptr(unsafe.Pointer(&b[0])), 200)
	v, _, _ := pVisible.Call(h)
	if t := syscall.UTF16ToString(b[:]); v != 0 && (t == title || eskiBaslik(t)) {
		if ic, _, _ := pIconic.Call(h); ic != 0 {
			pShow.Call(h, 9)
		}
		pFore.Call(h)
		return 0
	}
	return 1
})

func front() { pEnumWin.Call(frontCB, 0) }

var closeCB = syscall.NewCallback(func(h, _ uintptr) uintptr {
	var b [200]uint16
	pWinText.Call(h, uintptr(unsafe.Pointer(&b[0])), 200)
	if v, _, _ := pVisible.Call(h); v != 0 && (syscall.UTF16ToString(b[:]) == title || eskiBaslik(syscall.UTF16ToString(b[:]))) {
		pPostM.Call(h, 0x10, 0, 0)
	}
	return 1
})

func closeWindow() { pEnumWin.Call(closeCB, 0) }

type msg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

func hotkeyLoop(ready chan bool) {
	runtime.LockOSThread()
	reg := func() {
		pUnregHot.Call(0, 1)
		mu.Lock()
		h := hotkeys[cfg.Hotkey]
		mu.Unlock()
		r, _, _ := pRegHot.Call(0, 1, h[0]|0x4000, h[1])
		mu.Lock()
		hotOK = r != 0
		mu.Unlock()
	}
	t, _, _ := pThreadID.Call()
	hkThread = uint32(t)
	reg()
	ready <- true
	var busy sync.Mutex
	var m msg
	for {
		r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		switch m.message {
		case 0x312:
			if busy.TryLock() {
				go func() { defer busy.Unlock(); grab() }()
			}
		case 0x8001:
			reg()
			ready <- true
		}
	}
}

func browser() string {
	for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, e := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			if r := os.Getenv(e); r != "" {
				if p := filepath.Join(r, rel); fileExists(p) {
					return p
				}
			}
		}
	}
	return ""
}
func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// pencere: yatay ve ekranın ortasında.
func pencere() []string {
	sx, _, _ := pMetric.Call(0)
	sy, _, _ := pMetric.Call(1)
	w, h := min(1180, int(sx)), min(700, int(sy)-40)
	if w < 400 || h < 300 {
		return nil
	}
	return []string{fmt.Sprintf("--window-size=%d,%d", w, h), fmt.Sprintf("--window-position=%d,%d", (int(sx)-w)/2, max(0, (int(sy)-40-h)/2))}
}

func launch() (chan struct{}, error) {
	b := browser()
	if b == "" {
		return nil, fmt.Errorf("Microsoft Edge veya Google Chrome bulunamadı.")
	}
	args := append([]string{"--app=http://" + addr + "/", "--user-data-dir=" + filepath.Join(dir, "pencere"), "--no-first-run",
		"--no-default-browser-check", "--disable-extensions", "--disable-sync", "--disable-component-update", "--disable-background-networking", "--disable-background-mode", "--disable-backgrounding-occluded-windows",
		"--disable-renderer-backgrounding", "--disable-background-timer-throttling"}, pencere()...)
	setupPrint()
	if kiosk {
		args = append(args, "--kiosk-printing")
	}
	c := exec.Command(b, args...)
	if err := c.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	return done, nil
}

// running: açık programın sürümü; sürüm bildirmeyen eskiler için 0, program değilse -1.
func running() int {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get("http://" + addr + "/ping")
	if err != nil {
		return -1
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 50))
	v, ok := strings.CutPrefix(string(b), "ilactarif")
	if !ok {
		return -1
	}
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	return n
}

// eskiAdlar: programın önceki adları, en yenisi başta (klasör ve exe adı, kısayol adı).
var eskiAdlar = [][2]string{{"tarifEt", "tarifEt"}, {"IlacTarif", "İlaç Tarif"}}

// dataDir: kayıt klasörü. Önceki adla tutulan kayıtları yeni ada taşır, taşınamazsa eskisini kullanır.
func dataDir(base string) string {
	yeni := filepath.Join(base, "EczaKalfa")
	if fileExists(yeni) {
		return yeni
	}
	for _, a := range eskiAdlar {
		eski := filepath.Join(base, a[0])
		if !fileExists(eski) {
			continue
		}
		for i := 0; i < 10; i++ { // kapanan eski pencere klasörü birkaç saniye tutabilir
			if os.Rename(eski, yeni) == nil {
				return yeni
			}
			time.Sleep(400 * time.Millisecond)
		}
		return eski
	}
	return yeni
}

func main() {
	noBrowser := slices.Contains(os.Args[1:], "-penceresiz") // yalnızca deneme için
	if slices.Contains(os.Args[1:], "-gelistir") {
		denemeModu()
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		v := running()
		if v == surum {
			front()
			return
		}
		if v >= 0 { // başka sürüm açık: penceresini kapat, kendisi sonlanınca yerine geç
			closeWindow()
			for i := 0; i < 50 && err != nil; i++ {
				time.Sleep(400 * time.Millisecond)
				ln, err = net.Listen("tcp", addr)
			}
			if err != nil {
				front()
				msgBox("Eski sürüm hâlâ açık. Öne gelen pencereyi çarpıdan kapatın, 5 saniye bekleyip bu dosyayı yeniden açın.")
				return
			}
		}
	}
	if err != nil {
		msgBox("Program açılamadı. Bilgisayarı yeniden başlatıp tekrar deneyin.\n\n" + err.Error())
		return
	}
	if !deneme {
		dir = dataDir(os.Getenv("APPDATA"))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		msgBox("Kayıt klasörü açılamadı: " + err.Error())
		return
	}
	updated := !deneme && autoUpdate()
	json.Unmarshal(readJSON("ayar.json"), &cfg)
	if _, ok := hotkeys[cfg.Hotkey]; !ok {
		cfg.Hotkey = "Ctrl+Shift+E"
	}
	rb := make([]byte, 24)
	rand.Read(rb)
	token = hex.EncodeToString(rb)
	if tcSecret, err = os.ReadFile(filepath.Join(dir, "anahtar")); err != nil || len(tcSecret) != 32 {
		tcSecret = make([]byte, 32)
		rand.Read(tcSecret)
		if err := writeFile("anahtar", tcSecret); err != nil {
			msgBox("Kayıt klasörüne yazılamıyor: " + err.Error())
			return
		}
	}
	if !deneme {
		go simgeYenile()
	}
	ready := make(chan bool, 1)
	go hotkeyLoop(ready)
	<-ready

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Surum", surumDamga)
		fmt.Fprintf(w, "ilactarif %d", surum)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		data := readJSON("kayitlar.json")
		if data == nil {
			data = []byte("null")
		}
		inst, auto := installState(), fileExists(startLink())
		mu.Lock()
		j, _ := json.Marshal(map[string]any{"token": token, "data": json.RawMessage(data), "cfg": cfg, "hotOK": hotOK, "inst": inst, "auto": auto, "surum": surum, "guncel": updated, "repo": repo, "kiosk": kiosk, "once": askOnce, "note": printNote, "hold": hold})
		hold, printNote = "", ""
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		io.WriteString(w, strings.Replace(sayfa(), "<!--NATIVE-->", "<script>window.NATIVE="+string(j)+"</script>", 1))
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != token {
			http.Error(w, "", 403)
			return
		}
		c := make(chan string, 8)
		mu.Lock()
		clients[c] = true
		seen = true
		mu.Unlock()
		defer func() { mu.Lock(); delete(clients, c); mu.Unlock() }()
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		io.WriteString(w, ": ok\n\n")
		fl.Flush()
		for {
			select {
			case s := <-c:
				fmt.Fprintf(w, "data: %s\n\n", s)
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	post := func(p string, f func(w http.ResponseWriter, b []byte)) {
		mux.HandleFunc("POST "+p, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Token") != token {
				http.Error(w, "", 403)
				return
			}
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 100<<20))
			if err != nil {
				http.Error(w, "", 400)
				return
			}
			f(w, b)
		})
	}
	var saveMu sync.Mutex
	post("/save", func(w http.ResponseWriter, b []byte) {
		saveMu.Lock()
		defer saveMu.Unlock()
		if !json.Valid(b) || writeFile("kayitlar.json", b) != nil {
			http.Error(w, "", 500)
		}
	})
	post("/iz", func(w http.ResponseWriter, _ []byte) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, olaylar())
	})
	post("/front", func(w http.ResponseWriter, _ []byte) { front() })
	post("/clip", func(w http.ResponseWriter, _ []byte) {
		s, _ := clipText()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, s)
	})
	post("/config", func(w http.ResponseWriter, b []byte) {
		saveMu.Lock()
		defer saveMu.Unlock()
		var n config
		if json.Unmarshal(b, &n) != nil {
			http.Error(w, "", 400)
			return
		}
		if _, ok := hotkeys[n.Hotkey]; !ok {
			http.Error(w, "", 400)
			return
		}
		mu.Lock()
		rs := n.Silent != cfg.Silent
		n.X, n.Y, n.Placed = cfg.X, cfg.Y, cfg.Placed
		if n.Printer != "" { // yazıcıyı yalnızca program kaydeder, sayfa ancak silebilir
			n.Printer = cfg.Printer
		} else if cfg.Printer != "" {
			printNote = "Şimdi bir etiket yazdırıp yeni yazıcıyı seçin, sonra “Yazıcıyı kaydet”e basın."
		}
		cfg = n
		restart = restart || rs
		mu.Unlock()
		refreshButton(-1)
		if saveCfg() != nil {
			http.Error(w, "", 500)
			return
		}
		pPostThr.Call(uintptr(hkThread), 0x8001, 0, 0)
		<-ready
		mu.Lock()
		defer mu.Unlock()
		json.NewEncoder(w).Encode(map[string]bool{"restart": rs, "hotOK": hotOK})
	})
	mux.HandleFunc("GET /list", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != token {
			http.Error(w, "", 403)
			return
		}
		b := readJSON("ilaclar.json")
		if b == nil {
			b = []byte(`{"date":"","items":[]}`)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
	reply := func(w http.ResponseWriter, d []drug, err error) {
		var b []byte
		if err == nil {
			b, err = saveList(d)
		}
		if err != nil {
			b, _ = json.Marshal(map[string]string{"error": err.Error()})
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}
	post("/list/download", func(w http.ResponseWriter, _ []byte) {
		saveMu.Lock()
		defer saveMu.Unlock()
		d, err := fetchList()
		reply(w, d, err)
	})
	post("/list/upload", func(w http.ResponseWriter, b []byte) {
		saveMu.Lock()
		defer saveMu.Unlock()
		d, err := parseXLSX(b)
		reply(w, d, err)
	})
	post("/probe", func(w http.ResponseWriter, _ []byte) {
		select {
		case probe <- true:
		default:
		}
	})
	post("/tanit", func(http.ResponseWriter, []byte) {
		select {
		case tanitCh <- true:
		default:
		}
	})
	result := func(w http.ResponseWriter, err error) {
		e := ""
		if err != nil {
			e = err.Error()
		}
		json.NewEncoder(w).Encode(map[string]string{"error": e})
	}
	post("/count", func(_ http.ResponseWriter, b []byte) {
		p := append(strings.Split(string(b), ","), "", "")
		n, _ := strconv.Atoi(p[0])
		w, _ := strconv.Atoi(p[1])
		rp, _ := strconv.Atoi(p[2])
		mu.Lock()
		btnWarn, btnRep = max(0, w), rp
		mu.Unlock()
		refreshButton(max(0, min(n, 99)))
	})
	post("/hold", func(w http.ResponseWriter, b []byte) {
		mu.Lock()
		hold = string(b)
		mu.Unlock()
	})
	reopen := func(f func()) func(http.ResponseWriter, []byte) {
		return func(w http.ResponseWriter, b []byte) {
			mu.Lock()
			hold = string(b)
			f()
			restart = true
			mu.Unlock()
			w.Write([]byte("{}"))
		}
	}
	post("/print/learn", reopen(func() { learn, askOnce = true, false }))
	post("/print/once", reopen(func() { askOnce = true }))
	post("/print/back", reopen(func() { askOnce = false }))
	post("/print/check", func(w http.ResponseWriter, _ []byte) {
		mu.Lock()
		p := cfg.Printer
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]bool{"ok": p == "" || printerOK(p)})
	})
	post("/install", func(w http.ResponseWriter, _ []byte) { result(w, install()) })
	post("/uninstall", func(w http.ResponseWriter, b []byte) {
		err := uninstall()
		if err == nil && string(b) == "1" {
			mu.Lock()
			wipe = true // kayıtlar, pencere kapanınca silinir
			mu.Unlock()
		}
		result(w, err)
	})
	post("/indirilen", func(w http.ResponseWriter, _ []byte) {
		err := errDeneme
		if !deneme {
			if err = indirileniKur(folder(&idIndir)); err == nil {
				err = yenidenAc()
			}
		}
		result(w, err)
	})
	post("/yenile", func(w http.ResponseWriter, _ []byte) { // indirilen güncellemeye geç
		err := errDeneme
		if !deneme {
			err = yenidenAc()
		}
		result(w, err)
	})
	post("/autostart", func(w http.ResponseWriter, b []byte) { result(w, setAutostart(string(b) == "1")) })
	post("/update", func(w http.ResponseWriter, _ []byte) {
		n, err := guncelle()
		o := map[string]any{"n": n}
		if err != nil {
			o["error"] = err.Error()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(o)
	})
	if !deneme {
		go updateLoop()
		go indirLoop()
	}
	go watchLoop()
	go buttonLoop()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr { // başka sitelerin yerel sunucuya erişimini keser
			http.Error(w, "", 403)
			return
		}
		mux.ServeHTTP(w, r)
	}))

	var done chan struct{}
	start := func() bool {
		if noBrowser {
			return true
		}
		if done, err = launch(); err != nil {
			msgBox("Program penceresi açılamadı. " + err.Error())
			return false
		}
		return true
	}
	if !start() {
		return
	}
	began, idle := time.Now(), 0
	for {
		time.Sleep(500 * time.Millisecond)
		mu.Lock()
		n, s, rs := len(clients), seen, restart
		mu.Unlock()
		if n > 0 {
			idle = 0
			continue
		}
		if !s {
			if time.Since(began) > 90*time.Second {
				msgBox("Program penceresi yanıt vermedi. Programı yeniden açın.")
				return
			}
			continue
		}
		idle++
		if rs && idle >= 2 {
			if done != nil {
				select {
				case <-done:
				case <-time.After(10 * time.Second):
				}
			}
			mu.Lock()
			restart, seen = false, false
			mu.Unlock()
			began, idle = time.Now(), 0
			if !start() {
				return
			}
		} else if !rs && idle >= 8 {
			mu.Lock()
			w := wipe
			mu.Unlock()
			if w {
				if done != nil {
					select {
					case <-done:
					case <-time.After(10 * time.Second):
					}
				}
				wipeData(dir)
			}
			return
		}
	}
}
