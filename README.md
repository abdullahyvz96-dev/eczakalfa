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
3. **Ayarlar > Kur** ile bilgisayara kurun. Yeni sürümler bundan sonra kendiliğinden iner, isterseniz **Ayarlar > Güncelle** ile hemen alabilirsiniz.

Program henüz dijital imzalı değildir. Windows ilk açılışta "Windows kişisel bilgisayarınızı korudu" uyarısı gösterebilir: **Ek bilgi > Yine de çalıştır**. Dosyayı yalnızca bu sayfadan indirin.

**Kaldırma:** Ayarlar > Programı kaldır. İsterseniz kayıtlarınızı da siler.

## Sorumluluk

Program yardımcı bir araçtır, tıbbi cihaz değildir. Doz, açıklama ve SUT sonucu her reçetede eczacı tarafından kontrol edilmelidir. "Uygun" sonucu ödeme garantisi değildir. SUT ve EK-4 şartlarının tamamı denetlenmez. Azami doz tablosu yetişkinler içindir ve genel bilgiyle hazırlanmıştır, çocuk hastada geçerli değildir. Etiketteki açıklama ve aç/tok bilgilerinin bir kısmı henüz kullanma talimatlarıyla karşılaştırılmamıştır, yazdırmadan önce kontrol edin. Bu metinler prospektüsün yerini tutmaz. Programın SGK, Medula, TİTCK, TEB veya Botanik ile bağlantısı yoktur.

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
2. `main` dalına gönderin. GitHub testleri çalıştırır, testler geçerse programı **son sürüm** olarak yayımlar.
3. Bütün eczanelere en geç 6 saatte iner. Bu yüzden göndermeden önce kendi eczanenizde deneyin.

Hata bildirirken hasta adı, T.C. kimlik numarası veya bunların göründüğü ekran görüntüsü eklemeyin.

## English

EczaKalfa helps community pharmacies in Türkiye. It reads prescription lines from the Medula and Botanik windows on the same computer, prepares 40x60 mm labels with the medicine name, purpose, dose and a short warning, and checks the expiry date, physician specialty and dose of the patient's medical report. The pharmacist reviews and prints every label. It is a support tool, not a medical device.

- **Download:** [EczaKalfa.exe](https://github.com/abdullahyvz96-dev/eczakalfa/releases/latest/download/EczaKalfa.exe) (Windows 10 or later, 64-bit, free)
- **Install / uninstall:** Ayarlar > Kur / Ayarlar > Programı kaldır
- [Code signing policy](CODE_SIGNING_POLICY.md) · [Privacy policy](GIZLILIK.md#privacy-policy-english) · [MIT license](LICENSE)

Lisans: [MIT](LICENSE)
