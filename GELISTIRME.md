# VS Code ile geliştirme

## Bir kez yapılacaklar

1. [Go](https://go.dev/dl/) ve [Git](https://git-scm.com/download/win) kurun, VS Code'u kapatıp açın.
2. VS Code'da `Ctrl+Shift+P` > **Git: Clone** > `https://github.com/abdullahyvz96-dev/eczakalfa`
3. Açılan klasörde önerilen **Go** eklentisini kurun.

## Her değişiklikte

1. **Al:** Sol taraftaki Kaynak Denetimi > `...` > **Pull**.
2. **Değiştir:** Kodu düzenleyip `Ctrl+S`.
3. **Dene:** `Ctrl+Shift+B`. "EczaKalfa (deneme)" penceresi açılır. Kurulu programa ve gerçek kayıtlara dokunmaz. Yalnızca `index.html` değiştiyse pencerede `F5` yeter; `.go` dosyası değiştiyse pencereyi kapatıp yeniden `Ctrl+Shift+B`.
4. **Test et:** `Ctrl+Shift+P` > **Tasks: Run Test Task**. Sonunda `ok` yazmalı.
5. **Kaydet:** Kaynak Denetimi'nde kısa bir açıklama yazıp **Commit**, sonra **Sync Changes**.

## Yeni sürüm çıkarma

1. `main.go` içindeki `const surum` sayısını bir artırın. Artırmazsanız GitHub yeni sürüm çıkarmaz.
2. Commit ve Sync Changes. GitHub testleri çalıştırıp ön sürümü hazırlar (Actions sekmesi).
3. Ön sürümü eczanede deneyin.
4. Releases > sürüm > kalem > **Latest** > **Update release**. Bütün eczanelere iner.

## Ne nerede

| İstek | Dosya | Aranacak kelime |
|---|---|---|
| Etiketteki açıklama metni | `index.html` | `METIN`, `METIN2` |
| Etken madde eşleşmesi | `index.html` | `const ETK` |
| Azami doz | `index.html` | `const AZAMI` |
| SGK günlük tane sınırı | `index.html` | `const TANE` |
| Rapor kuralları (SUT) | `index.html` | `RK.push`, `repCheck` |
| Reçete uyarıları (SUT) | `index.html` | `const SUT`, `yalniz(` |
| Satışta günde 1 şablonu | `index.html` | `function sablon` |
| Ekran okuma | `watch.go`, `ie.go`, `hizli.go` | |
| Yazıcı | `yazici.go` | |
| Kurma, kaldırma, güncelleme | `desk.go`, `guncel.go` | |

SUT kuralı değişince `index.html` içindeki `KUR` satırının sonundaki sayıyı da bir artırın. Böylece hatırlanan eski rapor sonuçları yeniden denetlenir.

Depo herkese açıktır. Hasta bilgisi, ekran görüntüsü ve şifre eklemeyin.
