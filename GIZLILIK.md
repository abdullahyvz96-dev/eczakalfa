# Gizlilik

- Program Medula ve Botanik pencerelerindeki metni yalnızca bu bilgisayarda okur. Veri göndermez. Medula'da hiçbir düğmeye basmaz, hiçbir yere tıklamaz.
- Hasta adı ve T.C. kimlik numarası diske kaydedilmez. Ad yalnızca ekranda ve basılan etikette yer alır.
- Aynı hastanın raporunu hatırlamak için T.C. numarasından, bilgisayara özel gizli anahtarla üretilen bir kod saklanır. Yanında rapordaki etkin madde, doz, bitiş tarihi ve kontrol sonucu bulunur. Bu kayıt kişisel sağlık verisi sayılabilir, bilgisayarı buna göre koruyun.
- "Kontrol" sayfası için açılan reçetelerin numarası, tarihi ve ilaç satırları (ilaç, doz, kutu, rapor kodu) içinde bulunulan ay ile önceki ay boyunca bu bilgisayarda tutulur, sonra silinir. Hekimin branşı ve hastanın yaşı da ekranda yazıyorsa eklenir, doğum tarihi yazılmaz. İlaç geçmişi ekranından okunan yaş, T.C. numarasından üretilen kodla bir yıl tutulur. Aynı ekrandan yalnızca kutu sınırı veya önceki tedavi şartı olan ilaçların grubu, reçete numarası, alındığı gün ve kutu sayısı da bu kodla bir yıl tutulur; ad ve T.C. numarası yazılmaz. Süre veya kutu sınırı olan ilaçların tarih ve kutu sayısı, T.C. numarasından üretilen kodla bir yıl tutulur. Hasta adı ve T.C. numarası yazılmaz. **Ayarlar > Kontrol kayıtları** bölümünden kapatılabilir ve silinebilir.
- Kayıtlar `%APPDATA%\EczaKalfa` klasöründedir.
- Program internete iki iş için çıkar: TİTCK ilaç listesini indirmek ve GitHub'dan yeni sürüm denetlemek. Bu isteklerde hasta veya reçete bilgisi yoktur.
- Otomatik güncelleme Ayarlar'dan kapatılabilir. Program ve kayıtlar **Ayarlar > Programı kaldır** ile silinebilir.

## Privacy policy (English)

- EczaKalfa reads the text of the Medula and Botanik windows on this computer only. It sends no data and never clicks anything in Medula.
- Patient names and national ID numbers are not saved to disk. The name appears only on the screen and on the printed label.
- To remember a report result, the program stores a code derived from the ID number with a secret key unique to the computer, together with the active ingredient, dose, expiry date and result. This record may count as personal health data, so the computer should be protected accordingly.
- For the "Kontrol" page, the number, date and medicine rows of opened prescriptions are kept on this computer for the current and previous month, then deleted. The prescriber's specialty and the patient's age are added if shown on the screen; the birth date is not kept. An age read from the medicine history screen is kept for one year under a code derived from the ID number. From the same screen, only the drug group, prescription number, date and box count of medicines with a box limit or a prior-treatment rule are kept under that code for one year; no name or ID number is stored. For medicines with a time or box limit, dates and box counts are kept for one year under a code derived from the ID number. Names and national ID numbers are not included. This can be turned off and cleared under **Ayarlar > Kontrol kayıtları**.
- All records are kept in `%APPDATA%\EczaKalfa`.
- The program connects to the internet for two purposes only: downloading the public medicine list from the TİTCK website and checking GitHub for new versions. These requests contain no patient or prescription data.
- Automatic updates can be turned off in Settings. The program and its records can be deleted with **Ayarlar > Programı kaldır**.
