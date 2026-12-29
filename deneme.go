// Geliştirme modu: go run . -gelistir
// Kurulu programdan ayrı kapı ve ayrı kayıt klasörü kullanır; kurma, kaldırma ve güncelleme kapalıdır.
// index.html diskten okunur: dosyayı kaydedip pencerede F5'e basmak yeterlidir.
package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var (
	deneme    bool
	errDeneme = errors.New("geliştirme modunda kapalı")
)

func denemeModu() {
	deneme = true
	addr = "127.0.0.1:48318"
	title = "EczaKalfa (deneme)"
	dir = filepath.Join(os.Getenv("APPDATA"), "EczaKalfa-deneme")
}

// sayfa: normalde exe'nin içindeki, geliştirme modunda klasördeki index.html.
func sayfa() string {
	if !deneme {
		return page
	}
	p := page
	if b, err := os.ReadFile("index.html"); err == nil {
		p = string(b)
	}
	return strings.Replace(p, "<title>EczaKalfa</title>", "<title>"+title+"</title>", 1)
}
