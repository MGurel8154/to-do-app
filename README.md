# Takvim

Kendim için yaptığım takvim ve yapılacaklar uygulaması. Kendi sunucumda çalışıyor, telefondan da bilgisayardan da aynı takvimi görüyorum. İstersen sen de kendi sunucuna kurabilirsin.

Ay, hafta ve gün görünümü var, öğeleri tutup sürükleyebiliyorsun. Görevlerin gecikenler, bugün, yarın diye ayrı listelerde duruyor. Hatırlatmalar telefona bildirim olarak geliyor. Yanlış bir şey yaparsan geri alıyorsun, sildiklerin de 30 gün bekliyor. İnternet yokken takvimine bakabiliyorsun ama değişiklik yapamıyorsun.

En sevdiğim tarafı da şu: Claude, ChatGPT ya da Grok'a bağlayıp "cumaya diş hekimi ekle" diyebiliyorsun.

Arayüz Türkçe, saatler de hep Türkiye saati. Neyi neden böyle yaptığımı merak edersen [TASARIM.md](TASARIM.md) dosyasında yazıyor.

**Nereye bakacaksın?** [Bilgisayarda çalıştırma](#bilgisayarda-çalıştırma) · [Kullanım](#kullanım) · [Terminal](#terminal) · [Yapay zeka](#yapay-zeka) · [Sunucuya kurma](#sunucuya-kurma) · [Güncelleme](#güncelleme) · [Yedekler](#yedekler) · [Bir şeyler ters giderse](#bir-şeyler-ters-giderse) · [Kodla uğraşacaklara](#kodla-uğraşacaklara)

## Bilgisayarda çalıştırma

Go 1.27, Node 26 ve `make` kurulu olsun. Sonra:

```sh
git clone https://github.com/MGurel8154/to-do-app.git
cd to-do-app
make build
./takvim user add -email sen@example.com   # hesabını açar, parolanı sorar (en az 6 karakter)
./takvim serve
```

Tarayıcıda `http://localhost:8080` adresini aç, giriş yap, bu kadar. Kapatmak için terminalde `Ctrl+C`.

Verilerin `~/.local/share/takvim/takvim.db` dosyasında duruyor. Başka yerde dursun istersen komutlara `-db dosya` ekle. 8080 doluysa `./takvim serve -addr 127.0.0.1:8090` gibi başka bir port ver.

## Kullanım

Önce ufak bir ayrım: **görev** yapıp bitirdiğin şey, tarihi olmasa da olur. **Etkinlik** ise sınav ya da toplantı gibi belli bir saatte olan şey. Etkinlikler sadece takvimde görünür, görev listelerine karışmaz.

### Telefona kurmak

Siteyi telefonda aç (iPhone'da Safari ile) ve **Ana Ekrana Ekle** de. iPhone'da bu seçenek Paylaş menüsünde, Android'de tarayıcının menüsünde.

Bildirim istiyorsan uygulamayı ana ekrandan aç, sağ üstteki hesap menüsünden **Bildirimler**'e girip aç. iPhone, ana ekrana eklenmemiş siteye bildirim izni vermiyor, o yüzden sıra önemli. Bir de sitenin HTTPS ile açılması gerekiyor.

### Telefonda işine yarayacak hareketler

- Takvimde bir öğeye dokununca seçilir, ay görünümünde adının tamamı da açılır.
- Basılı tutunca eline gelir, istediğin güne bırakırsın.
- Ay görünümünde bir güne iki kez dokununca o güne yeni öğe açılır.
- Görevler sayfasında bir göreve basılı tutunca takvim açılır, görevi oraya taşırsın. Görev elindeyken ileri/geri ya da Ay/Hafta/Gün düğmesinin üstünde yarım saniye beklersen o düğme çalışır. Diğer parmağınla da basabilirsin.
- Saatsiz görevleri sıralamak için sağdaki iki çizgiden tutup sürükle.

### Klavyeyle

`Ctrl+K` arar, `Ctrl+Z` geri alır, `Ctrl+Shift+Z` ileri alır. Seçtiğin öğeyi `Ctrl+C` ile kopyalayıp `Ctrl+V` ile yapıştırır, `Delete` ile silersin. `Esc` seçimi bırakır.

### Arkadaşını davet etmek

İlk açılan hesap sunucunun sahibi sayılır. Hesap menüsündeki **Davet et**'ten bir kod üretip arkadaşına gönderirsin, o da giriş sayfasından hesabını açar. Kod tek kullanımlık ve bir hafta geçerli. Kimse kimsenin takvimini görmez.

### Parolanı unuttuysan

Uygulama e-posta göndermiyor, o yüzden "parolamı unuttum" düğmesi yok. Parolayı programın çalıştığı yerde yenilersin:

```sh
./takvim passwd -email sen@example.com

# sunucuya kurduysan orada:
sudo -u takvim takvim passwd -db /var/lib/takvim/takvim.db -email sen@example.com
```

Parola değişince diğer cihazlardaki oturumların kapanır, erişim anahtarların ve bağladığın yapay zekalar da iptal olur.

### Eski takvimini getirmek

Eski takviminden bir `.ics` dosyası al, hesap menüsünden **.ics aktar** de. Eklemeden önce neler geleceğini gösterir. Aynı dosyayı yanlışlıkla iki kez verirsen öğeler ikiye katlanmaz.

## Terminal

Terminalden çıkmak istemediğin günler için. `make build` ile çıkan dosyayı her yerden çalışacak bir yere koy:

```sh
install -D takvim ~/.local/bin/takvim
```

Sitede **Hesap ayarları > Erişim anahtarları**'ndan bir anahtar üret. Bir kez gösteriliyor, hemen kopyala. Sonra bağlan, anahtarı kendisi soracak:

```sh
takvim baglan -url https://takvim.example.com
```

Artık şunları yapabilirsin:

```sh
takvim liste                  # önündeki 7 gün, daha fazlası için -gun 30
takvim ekle "Süt al"
takvim ekle "Diş hekimi" -tarih cuma -saat 14:00 -sure 45 -hatirlat 60
takvim ara diş
takvim tamamla 2              # listedeki 2 numara bitti
takvim ac 2                   # yok, bitmemiş
takvim sil 2                  # tekrar eden öğenin hepsini silmek için -hepsi ekle
takvim geri                   # terminalden yaptığın son şeyi geri alır
```

Tarihi `yarın`, `cuma`, `28.12` ya da `2026-12-28` diye yazabilirsin, hepsini anlar. Süre ve hatırlatma dakika cinsinden. `ekle` komutunda ayrıca `-deadline`, `-kategori`, `-not`, `-oncelik` (0-3) ve `-etkinlik` var. Aklında kalmazsa sadece `takvim` yaz, hepsini listeler.

## Yapay zeka

Takvimin bir MCP adresi var. MCP, yapay zekaların başka uygulamaları kullanabilmesi için ortak bir yol. Vereceğin adres hep aynı:

```
https://takvim.example.com/mcp
```

**claude.ai, ChatGPT, Grok ya da Gemini** kullanıyorsan ayarlarında "custom connector" veya "MCP server" ekleme yerini bul, bu adresi yapıştır. Takvim açılıp izin isteyecek. Bu ayar her planda ve her ülkede olmayabiliyor.

**Claude Code** için:

```sh
claude mcp add --scope user --transport http takvim https://takvim.example.com/mcp
claude mcp login takvim
```

İzin verdiğin yapay zeka takvimini okuyup değiştirebilir. İzin ekranında erişimin nereye gideceği yazar. Sen bir şey bağlamaya çalışmıyorken bu ekran çıkarsa **Reddet** de. Fikrini değiştirirsen **Hesap ayarları > Bağlı uygulamalar**'dan bağlantıyı kesersin.

Cevapların nasıl görüneceğini değiştirmek istersen `internal/server/mcp.go` dosyasındaki `mcpInstructions` metnini düzenle.

## Sunucuya kurma

Telefondan her yerde kullanmak istiyorsan bir sunucu ve ona yönlendirdiğin bir alan adı lazım. Ben Debian 13 kullanıyorum, adımlar da ona göre. `SUNUCU` gördüğün yere `kullanici@sunucu-adresi`, `takvim.example.com` gördüğün yere kendi alan adını yaz.

Önce kendi bilgisayarında programı derleyip sunucuya gönder:

```sh
make server
ssh SUNUCU mkdir -p takvim-kurulum
scp deploy/takvim deploy/guncelle deploy/guncelle-kur deploy/takvim-yedek deploy/*.service deploy/*.timer SUNUCU:takvim-kurulum/
```

Sonra sunucuya bağlan ve kur. Program, sunucuda başka hiçbir şeye karışamayan `takvim` adlı ayrı bir kullanıcıyla çalışacak:

```sh
sudo apt install caddy sqlite3
sudo adduser --system --group --home /var/lib/takvim --no-create-home takvim
cd ~/takvim-kurulum
sudo install -m 755 takvim takvim-yedek /usr/local/bin/
sudo install -m 644 takvim.service takvim-yedek.service takvim-yedek.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now takvim takvim-yedek.timer
```

Kendine bir hesap aç:

```sh
sudo -u takvim takvim user add -db /var/lib/takvim/takvim.db -email sen@example.com
```

Şimdi siteyi dışarıya açalım. `/etc/caddy/Caddyfile` dosyasının içini silip şunu yaz:

```
takvim.example.com {
	encode gzip
	reverse_proxy 127.0.0.1:8080
}
```

`sudo systemctl reload caddy` deyince siten açılır. HTTPS sertifikasıyla uğraşmana gerek yok, Caddy hallediyor. Güvenlik duvarın varsa 80 ve 443'e izin ver, 8080'i kapalı bırak.

Son olarak, güncellemeleri tek komuta indiren betiği kur:

```sh
sudo ~/takvim-kurulum/guncelle-kur
```

Bundan sonra `takvim-guncelle` yazman yetiyor, parola da sormuyor. Karşılığında şunu bil: sunucudaki hesabına giren biri, parolanı bilmeden takvim programını değiştirebilir. İçine sinmezse bu adımı atla, güncellerken `sudo ~/takvim-kurulum/guncelle` yaz.

## Güncelleme

```sh
make server
scp deploy/takvim SUNUCU:takvim-kurulum/
ssh SUNUCU takvim-guncelle
```

Yeni sürüm açılmazsa korkma, eski sürüme ve verine kendiliğinden dönüyor.

Nadiren `deploy/guncelle` dosyasının kendisi değişir. O zaman onu da yenile:

```sh
scp deploy/guncelle deploy/guncelle-kur SUNUCU:takvim-kurulum/
ssh -t SUNUCU sudo takvim-kurulum/guncelle-kur
```

## Yedekler

Sunucu her gece 04:00'te yedek alıyor ve son 30 tanesini `/var/lib/takvim-yedek` klasöründe tutuyor. Ama yedekler de aynı sunucuda, yani sunucu giderse onlar da gider. Arada bir kopyasını bilgisayarına almanı öneririm.

```sh
sudo systemctl start takvim-yedek     # hemen bir yedek al
sudo ls /var/lib/takvim-yedek         # neler var bak
```

**Eski bir yedeğe dönersen o günden sonra yaptığın her şey silinir.** O yüzden önce yukarıdaki komutla şimdiki halini yedekle. Sonra `YEDEK` yerine dönmek istediğin dosyanın adını yaz:

```sh
sudo systemctl stop takvim
sudo rm -f /var/lib/takvim/takvim.db-wal /var/lib/takvim/takvim.db-shm
sudo install -o takvim -g takvim -m 600 /var/lib/takvim-yedek/YEDEK /var/lib/takvim/takvim.db
sudo systemctl start takvim
```

Programı sadece bilgisayarında çalıştırıyorsan gece yedeği yok, `takvim.db` dosyasını arada kendin kopyala. Bunu program kapalıyken yap.

## Bir şeyler ters giderse

**Site açılmıyor.** Sunucuda `sudo systemctl status takvim caddy` ile ikisi de çalışıyor mu bak. Neden durduğunu `sudo journalctl -u takvim -n 50 --no-pager` söyler.

**Telefonda hâlâ eski sürüm var.** Uygulamayı tamamen kapatıp aç. Olmadıysa bir kez daha.

**Bildirim gelmiyor.** Bildirimler penceresinden deneme bildirimi gönder. iPhone'daysan uygulamayı Safari'den değil ana ekrandan açtığına emin ol.

**Görevim kayboldu.** Büyük ihtimalle kategorisi gizli. Telefonda üstteki süzgeç düğmesine, bilgisayarda soldaki kategorilere bak. Orada değilse hesap menüsündeki **Silinenler**'e bak.

**"Çok fazla deneme yapıldı" diyor.** Parolayı fazla yanlış girmişsin, 15 dakika bekle.

## Kodla uğraşacaklara

Sunucu Go, arayüz React, veritabanı SQLite. Bir terminalde `./takvim serve`, diğerinde `cd web && npm run dev` çalıştır. `http://localhost:5173` adresindeki arayüz, dosyaları kaydettikçe kendini yeniler.

`make test` birim testlerini, `make e2e` Chrome'da gerçek kullanıcı gibi gezen testleri koşturur. İkisi de senin takvimine dokunmaz. Güncelleme betiğini kurcalarsan `deploy/deneme.sh` ile dene.

Neyin nerede olduğu:

- `internal/planner`: takvimin kuralları. Tekrarlar, gecikmeler, hatırlatma saatleri burada.
- `internal/store`: veritabanı ve geri alma
- `internal/server`: giriş, API ve yapay zeka bağlantısı
- `internal/notify`: telefona giden bildirimler
- `internal/cli`: terminal komutları
- `internal/ics`: `.ics` dosyalarını okuyan kısım
- `cmd/takvim`: programın başladığı yer
- `web`: arayüz
- `deploy`: sunucuya giden dosyalar
- `ogren`: Go öğrenirken kullandığım alıştırmalar, uygulamayla ilgisi yok
