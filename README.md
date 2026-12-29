# EczaKalfa

*Free, open source Windows application for pharmacies in Türkiye. It reads the prescription shown on the screen, prepares medication instruction labels for thermal printers and checks medical reports against reimbursement rules. [English summary](#english)*

Eczaneler için ücretsiz, açık kaynak ilaç kullanım etiketi programı (Windows).

- Medula reçetesini ve Botanik perakende satışını ekrandan okur, etiketleri hazırlar.
- Etikete ilacın adını, ne ilacı olduğunu, dozunu, aç/tok bilgisini ve kısa bir uyarıyı yazar.
- Açılan raporun süresini, branşını, dozunu ve programda tanımlı SUT şartlarını kontrol eder.
- 40x60 mm termal etikete basar. Ölçü ve kaydırma ayarlanabilir.

## Kurulum

1. [EczaKalfa.exe dosyasını indirin](https://github.com/abdullahyvz96-dev/eczakalfa/releases/latest/download/EczaKalfa.exe) ve açın.
2. Eczanenizin adını yazın.
3. **Ayarlar > Kur** ile bilgisayara kurun. Yeni sürümler bundan sonra kendiliğinden iner.

Program henüz dijital imzalı değildir. Windows ilk açılışta "Windows kişisel bilgisayarınızı korudu" uyarısı gösterebilir: **Ek bilgi > Yine de çalıştır**. Dosyayı yalnızca bu sayfadan indirin.

**Kaldırma:** Ayarlar > Programı kaldır. İsterseniz kayıtlarınızı da siler.

## Sorumluluk

Program yardımcı bir araçtır, tıbbi cihaz değildir. Doz, açıklama ve SUT sonucu her reçetede eczacı tarafından kontrol edilmelidir. "Uygun" sonucu ödeme garantisi değildir. EK-4/D, E ve F listelerindeki şartlar denetlenmez. Azami doz tablosu yetişkinler içindir ve genel bilgiyle hazırlanmıştır, çocuk hastada geçerli değildir. Açıklama metinleri prospektüsün yerini tutmaz. Programın SGK, Medula, TİTCK, TEB veya Botanik ile bağlantısı yoktur.

## Gizlilik

Bkz. [GIZLILIK.md](GIZLILIK.md).

## Code signing policy

EczaKalfa, [SignPath Foundation](https://signpath.org/) açık kaynak imza programına başvuru hazırlığındadır. Sürümler henüz imzalı değildir. Ayrıntılar: [Code signing policy](CODE_SIGNING_POLICY.md).

## Geliştirme

VS Code ile adım adım anlatım: [GELISTIRME.md](GELISTIRME.md)

Go ile yazılmıştır, dış bağımlılığı yoktur.

    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui" -o EczaKalfa.exe .

| Dosya | İçerik |
|---|---|
| `index.html` | Arayüz, açıklama metinleri (`METIN`, `METIN2`), SUT kuralları (`SUT`, `RK`) |
| `watch.go`, `ie.go`, `hizli.go` | Medula ve Botanik ekranını okuma |
| `list.go` | TİTCK ilaç listesi |
| `guncel.go` | Otomatik güncelleme |
| `desk.go`, `main.go` | Pencere, kısayol, kayıtlar |

### Yeni sürüm yayımlama

1. Değişikliği yapın ve `main.go` içindeki `surum` sayısını bir artırın.
2. GitHub testleri çalıştırır ve programı **ön sürüm** (Pre-release) olarak yayımlar. Bu aşamada kimseye inmez.
3. Ön sürümü kendi eczanenizde deneyin.
4. Releases sayfasında sürümü düzenleyin, **Release label** altında **Latest** seçip **Update release** düğmesine basın (Latest görünmüyorsa önce **None** ile kaydedip sayfayı yeniden açın). Bütün eczanelere en geç 6 saatte iner, program bir sonraki açılışta yenilenir.

Hata bildirirken hasta adı, T.C. kimlik numarası veya bunların göründüğü ekran görüntüsü eklemeyin.

## English

EczaKalfa helps community pharmacies in Türkiye. It reads prescription lines from the Medula and Botanik windows on the same computer, prepares 40x60 mm labels with the medicine name, purpose, dose and a short warning, and checks the expiry date, physician specialty and dose of the patient's medical report. The pharmacist reviews and prints every label. It is a support tool, not a medical device.

- **Download:** [EczaKalfa.exe](https://github.com/abdullahyvz96-dev/eczakalfa/releases/latest/download/EczaKalfa.exe) (Windows 10 or later, 64-bit, free)
- **Install / uninstall:** Ayarlar > Kur / Ayarlar > Programı kaldır
- [Code signing policy](CODE_SIGNING_POLICY.md) · [Privacy policy](GIZLILIK.md#privacy-policy-english) · [MIT license](LICENSE)

Lisans: [MIT](LICENSE)
