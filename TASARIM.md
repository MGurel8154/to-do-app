# Tasarım

Kişisel takvim ve to-do uygulaması. Telefon, bilgisayar, terminal ve yapay zeka aynı veriye erişir.

## Ürün
- Ana takvim ve to-do listesi bu uygulamadır. Apple/Google ile sürekli senkron yoktur.
- Hesap yalnızca davet koduyla açılır. Kodu sunucudaki ilk hesap (sahip) üretir; tek kullanımlıktır ve 7 gün geçerlidir. Hesaplar birbirini görmez, ortak takvim yoktur.
- E-posta gönderilmez: adres doğrulanmaz, unutulan parolayı sunucuda `takvim passwd` yeniler.
- Hesap en çok 20.000 öğe ve 200 kategori tutar.
- Giriş e-posta ve parolayladır. Cihazlar uzun süre oturumda kalır. Terminal ve yapay zeka ayrı, iptal edilebilir erişim anahtarları kullanır.

## Öğeler
- **Görev:** başlık, not, deadline, planlanan başlangıç ve süre, öncelik, renkli kategori, hatırlatmalar, alt görevler.
- Saatsiz görev listede durur ve oradan tamamlanabilir. Takvime sürüklenince saat kazanır.
- Deadline ile planlanan saat ayrı alanlardır.
- **Etkinlik:** tamamlanmayan öğe türüdür (örneğin toplantı).
- **Alt görevler** tek seviyeli kontrol listesidir: başlık ve tamamlandı işareti. Hepsi bitince ana görev kendiliğinden kapanmaz.
- **Tekrar:** günlük, haftalık, aylık. Düzenleme seçenekleri: yalnızca bu, bu ve sonrakiler, hepsi. Her tekrar ayrı tamamlanır.
- **Gecikenler:** planlanan saati geçen görev yerinde kalır, ayrıca bu listede görünür. Kaçırılan tekrarlar listeye yığılmaz.
- Silinenler 30 gün çöp kutusunda kalır.

## Takvim
- Her cihazda ay görünümü varsayılandır; hafta ve gün yalnızca üstteki seçiciden açılır.
- Ay görünümünde güne tek tık bir şey yapmaz, çift tık yeni görev açar. Öğe başka güne sürüklenince saati değişmez; listeden bırakılan saatsiz görev tüm gün olur. Ctrl+V farenin üzerindeki güne yapıştırır.
- Solda kategoriler (tıklayınca gizlenir; panelin sığmadığı dar ekranda üstteki süzgeç düğmesiyle açılır; tercih cihaza özgüdür), sağda görev ekleme ile açılır kapanır Gecikenler ve Saatsiz listeleri durur. Sağ üstte hesabın e-postası yazar.
- Sağdaki Bugün listesi, takvimde hangi dönem açık olursa olsun bugünün görevlerini gösterir ve sıradakini vurgular; etkinlikler bu listelerde değil yalnızca takvimde görünür. Yarın listesi de böyledir. O gün teslim edilecek saatsiz görev Saatsiz'de değil bu listelerin başında durur, tamamlanınca Tamamlananlar'a geçer. Gecikmiş görev bu ikisinde değil, Gecikenler'de durur. Tümü listesi açık görevlerin hepsini tarih sırasıyla verir (seri bir kez); kapalı başlar ve yalnızca açıkken istenir.
- Saatsiz görevlerin sırası elle verilir (sürükleme, telefonda satırın sağındaki tutamak, klavyede Alt+ok). Öncelik bu sırayı değiştirmez; yeni görev en alta eklenir.
- Hafta ve gün görünümünde boş yerde fareyle sürüklemek o aralıkla yeni öğe açar.
- Ctrl+K başlık, not ve alt görevlerde arar; Türkçe işaretleri ve büyük/küçük harfi yok sayar, seçilen öğenin gününe gider.
- Silinenler penceresi hesap menüsündedir. Seriden tek gün silmek oraya düşmez.
- Yeni görev, son eklenen öğenin kategorisiyle gelir. Yeni hesapta hazır kategoriler vardır: Okul, İş, Kişisel, Sağlık, Acil.
- Kutucuğun bir üst, bir alt köşesindeki kare tutamaçlar süreyi değiştirir.
- **Mıknatıs:** 15 dakikalık çizgiler güçlü çeker. Aradaki 5 dakikalık noktalar yalnızca yavaş hareketle devreye girer ve zayıf çeker. Taşıma ve boyutlandırmada aynı kural geçerlidir.
- Çakışan kutucuklar yan yana durur.
- Ctrl+C kopyalar. Ctrl+V seçili kareden başlayan, aynı süreli ve tamamlanmamış bir kopya oluşturur. Ctrl+Z geri, Ctrl+Shift+Z ileri alır.
- Telefonda basılı tutunca taşıma başlar (ay, hafta ve gün), dokununca tutamaçlar çıkar. Seçilen öğenin düğmeleri takvimi kapatmaz; seçim sürerken alttaki sekmelerin yerine geçer, Kapat ile sekmeler döner.
- Telefonda Takvim, Ekle ve Görevler yan yana sayfalardır; sekmeye basınca biri kayıp yerini diğerine bırakır. Hızlı ekleme formu bilgisayarda listelerin üstünde, telefonda Ekle'dedir. Görevin tarihi isteğe bağlıdır; verilirse tüm gün başlar, istenirse saat de seçilir. Yazı kutuları en az 16 pikseldir, yoksa iPhone sayfayı yakınlaştırır.
- Telefonda listedeki göreve basılı tutunca takvim sekmesi açılır ve görev elde taşınır. Ay/Hafta/Gün, Bugün ve ileri/geri düğmeleri, görevle üzerinde yarım saniye durunca veya ikinci parmakla dokununca çalışır. Alt çubuğa ya da yerinde bırakmak vazgeçer.
- Telefonda ay görünümünde dokunulan kutucuk, seçili kaldıkça komşularının üstüne açılıp saatini ve bütün adını gösterir.
- Takvimde yazısı sığmayan kutucuk, üzerine gelince (dokunmatikte dokununca) bütün başlığı ve saatiyle büyür; hafta ve gün görünümünde tamamlama ve tutamaçlar büyümüş hâlinde de çalışır.
- Saatsiz deadline tüm gün şeridinde, saatli deadline o saatte ince çizgi olarak görünür. Görev bu işaretten tamamlanabilir. Gecikenler kırmızıdır.
- Türkçe arayüz, pazartesi başlangıç, 24 saat biçimi, sisteme uyan açık/koyu tema. Metinler ayrı dosyadadır.

## Bildirimler
- Hazır hatırlatma yoktur. Yeni öğe, en son eklenen öğenin hatırlatmalarıyla gelir; belirli bir ana bağlı olanlar kopyalanmaz. Her öğede değiştirilebilir.
- `.ics` ile gelenler hatırlatmasızdır ve "en son eklenen" sayılmaz.
- Bildirimler penceresinden sonraki öğeler için sıfırlanabilir veya bütün öğelerin hatırlatmaları tek seferde kaldırılabilir (geri alınabilir).
- Deadline saatliyse uyarı aynı saatte, saatsizse 09:00'da gelir. Tüm gün öğelerinde de süre 09:00'dan geriye sayılır.
- Bildirim her cihazda ayrı açılır (hesap menüsü). Çıkış yapılınca veya parola değişince o cihaza bildirim gitmez.
- Sunucu kapalı kaldıysa açılınca en çok son 6 saatin hatırlatmaları gönderilir.
- Takvimde yeri olmayan göreve de belirli bir an için hatırlatma konabilir.
- Görev tamamlanınca kalan bildirimleri iptal olur.

## Teknik
- Saat: uygulama yalnızca Türkiye saatini (sabit UTC+3) kullanır, yaz/kış saati yoktur. `.ics` aktarımında başka bölgenin saatleri Türkiye saatine çevrilir.
- Sunucu, CLI ve MCP: Go. Web: React ve TypeScript, PWA. Veritabanı: SQLite.
- Web, CLI ve MCP aynı API kurallarını kullanır.
- Yayın: domain üzerinden herkese açık HTTPS. Tailscale yalnızca sunucu yönetimi (SSH) içindir.
- Yapay zeka uygulamanın içinde değildir. Claude veya Gemini, MCP ile öğeleri okur, ekler, düzenler ve siler. Uygulamalar OAuth ile bağlanır: kendilerini kaydettirir, kullanıcı sitede izin verir (izin ekranı dönüş adresini gösterir). Verilen erişim yalnızca MCP'de geçerlidir, bir saatte bir yenilenir, parola değişince veya Bağlı uygulamalar'dan kesilir. Erişim anahtarı da kabul edilir.
- Erişim anahtarı yalnızca takvimi okuyup değiştirebilir; hesap, parola, davet ve bildirim ayarları tarayıcı oturumu ister. Parola değişince anahtarlar iptal olur.
- Çevrimdışı: şimdilik salt okunur. Cihaz son 14 ve sonraki 48 günün kopyasını tutar, çıkış yapınca siler. Sonra ekleme, tamamlama ve taşıma için kuyruk gelir; aynı öğede son yazılan kazanır.
- Yedek: her gece sunucuda alınır, en yeni 30 yedek saklanır. Bilgisayara gönderilmez; sunucu kaybolursa yedekler de kaybolur.

## Aşamalar
1. Takvim, görevler, tekrar, geri alma, giriş, en sonda `.ics` aktarımı
2. VDS, yedekleme, iPhone, bildirimler (ilk sürüm burada tamamlanır)
3. CLI ve MCP (tamamlandı)
4. Çevrimdışı kuyruk
5. Davetli kayıt (tamamlandı)

## Öğrenme
`ogren/`, uygulamadan bağımsız bir yerel sitedir ve depoya konmaz. Her aşamanın kodundan numaralı Go görevleri, ipuçları ve anlatımlı çözümler içerir.

## Kapsam dışı
Apple/Google senkronu, ortak takvim, dosya ekleri, TUI, Tauri, uygulama içi yapay zeka.
