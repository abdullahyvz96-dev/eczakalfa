// Botanik içindeki Internet Explorer sayfasını (Medula) doğrudan belge metninden okur. Hiçbir şey değiştirmez.
package main

import (
	"html"
	"strings"
	"syscall"
	"unsafe"
)

var (
	oleacc    = syscall.NewLazyDLL("oleacc.dll")
	pObjFromL = oleacc.NewProc("ObjectFromLresult")
	pRegMsg   = u32.NewProc("RegisterWindowMessageW")
	iidDoc2   = syscall.GUID{Data1: 0x332c4425, Data2: 0x26cb, Data3: 0x11d0, Data4: [8]byte{0xb4, 0x83, 0x00, 0xc0, 0x4f, 0xd9, 0x01, 0x19}}
	getObj    uintptr
)

// ieHTML: "Internet Explorer_Server" penceresindeki belgenin HTML metni.
func ieHTML(h uintptr) string {
	if pObjFromL.Find() != nil {
		return ""
	}
	if getObj == 0 {
		n, _ := syscall.UTF16PtrFromString("WM_HTML_GETOBJECT")
		getObj, _, _ = pRegMsg.Call(uintptr(unsafe.Pointer(n)))
	}
	var l uintptr
	if r, _, _ := pSendTmo.Call(h, getObj, 0, 0, 2, 1000, uintptr(unsafe.Pointer(&l))); r == 0 || l == 0 {
		return ""
	}
	var doc, body com
	if r, _, _ := pObjFromL.Call(l, uintptr(unsafe.Pointer(&iidDoc2)), 0, uintptr(unsafe.Pointer(&doc))); failed(r) || doc == 0 {
		return ""
	}
	defer doc.release()
	if r := doc.call(9, uintptr(unsafe.Pointer(&body))); failed(r) || body == 0 { // IHTMLDocument2.get_body
		return ""
	}
	defer body.release()
	var b uintptr
	if r := body.call(58, uintptr(unsafe.Pointer(&b))); failed(r) || b == 0 { // IHTMLElement.get_innerHTML
		return ""
	}
	defer pSysFree.Call(b)
	n, _, _ := pSysLen.Call(b)
	if n == 0 || n > 4<<20 {
		return ""
	}
	u := make([]uint16, n)
	pCopyMem.Call(uintptr(unsafe.Pointer(&u[0])), b, n*2)
	return syscall.UTF16ToString(u)
}

func attr(tag, name string) (string, bool) {
	low := asciiLow(tag)
	for p := 0; ; {
		i := strings.Index(low[p:], name)
		if i < 0 {
			return "", false
		}
		i += p
		p = i + len(name)
		if i == 0 || !strings.ContainsRune(" \t\r\n\"'", rune(low[i-1])) {
			continue
		}
		v := strings.TrimLeft(tag[p:], " \t\r\n")
		if !strings.HasPrefix(v, "=") {
			if v == "" || strings.HasPrefix(tag[p:], " ") || v[0] == '/' {
				return "", true
			}
			continue
		}
		v = strings.TrimLeft(v[1:], " \t\r\n")
		if v == "" {
			return "", true
		}
		if v[0] == '"' || v[0] == '\'' {
			if e := strings.IndexByte(v[1:], v[0]); e >= 0 {
				return html.UnescapeString(v[1 : 1+e]), true
			}
			return "", true
		}
		return html.UnescapeString(strings.Fields(v)[0]), true
	}
}

// asciiLow: bayt uzunluğunu değiştirmeden küçültür (Türkçe İ konumları kaydırmasın).
func asciiLow(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// htmlLeaves: görünen metin parçalarını, kutu değerlerini ve seçili liste öğelerini sayfa sırasıyla verir.
func htmlLeaves(s string) []leaf {
	var out []leaf
	low := asciiLow(s)
	put := func(typ int32, t string) {
		if t = strings.Join(strings.Fields(strings.ReplaceAll(html.UnescapeString(t), "\u00a0", " ")), " "); t != "" {
			out = append(out, leaf{typ: typ, s: t})
		}
	}
	hide, depth := "", 0 // display:none olan öğe ve iç içe sayısı
	inSel, opts, pick := false, []string{}, -1
	inOpt := false
	for i := 0; i < len(s); {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			j = len(s) - i
		}
		if t := s[i : i+j]; strings.TrimSpace(t) != "" && hide == "" {
			if inSel {
				if inOpt {
					opts[len(opts)-1] += t
				}
			} else {
				put(50020, t)
			}
		}
		i += j
		if i >= len(s) {
			break
		}
		if strings.HasPrefix(s[i:], "<!--") {
			e := strings.Index(s[i:], "-->")
			if e < 0 {
				break
			}
			i += e + 3
			continue
		}
		e, q := i+1, byte(0) // etiketin sonu; tırnak içindeki > sayılmaz
		for ; e < len(s); e++ {
			if c := s[e]; q != 0 {
				if c == q {
					q = 0
				}
			} else if c == '>' {
				break
			} else if (c == '"' || c == '\'') && s[e-1] == '=' {
				q = c
			}
		}
		if e >= len(s) {
			break
		}
		tag := s[i+1 : e]
		i = e + 1
		n := asciiLow(tag)
		if k := strings.IndexAny(n, " \t\r\n"); k >= 0 {
			n = n[:k]
		}
		shut := strings.HasPrefix(n, "/")
		n = strings.Trim(n, "/")
		if !shut && (n == "script" || n == "style" || n == "noscript" || n == "textarea") {
			k := strings.Index(low[i:], "</"+n)
			if k < 0 {
				break
			}
			if n == "textarea" && hide == "" {
				put(50004, s[i:i+k])
			}
			i += k
			continue
		}
		if hide != "" {
			if n == hide {
				if shut {
					depth--
				} else {
					depth++
				}
				if depth == 0 {
					hide = ""
				}
			}
			continue
		}
		if !shut && !strings.HasSuffix(tag, "/") && n != "input" && n != "br" && n != "img" && n != "hr" && n != "option" {
			if v, ok := attr(tag, "style"); ok && strings.Contains(strings.ReplaceAll(strings.ToLower(v), " ", ""), "display:none") {
				hide, depth = n, 1
				continue
			}
		}
		switch n {
		case "input":
			typ, _ := attr(tag, "type")
			if typ = strings.ToLower(typ); typ == "" || typ == "text" || typ == "number" {
				v, _ := attr(tag, "value")
				put(50004, v)
			}
		case "select":
			if !shut {
				inSel, opts, pick, inOpt = true, nil, -1, false
			} else {
				if inSel && len(opts) > 0 {
					put(50003, opts[max(pick, 0)])
				}
				inSel, inOpt = false, false
			}
		case "option":
			if inSel {
				inOpt = !shut
				if !shut {
					opts = append(opts, "")
					if _, ok := attr(tag, "selected"); ok {
						pick = len(opts) - 1
					}
				}
			}
		}
	}
	return out
}
