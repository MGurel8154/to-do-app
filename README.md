# Takvim

Kendi sunucunda çalışan kişisel takvim ve yapılacaklar uygulaması. Aynı veriye bilgisayardan, telefondan, terminalden ve Claude gibi yapay zekalardan ulaşırsın.

- **Takvim:** ay, hafta ve gün görünümü, sürükleyerek taşıma, tekrarlanan öğeler, renkli kategoriler
- **Görevler:** gecikenler, bugün, yarın, saatsizler ve tümü; alt görev, öncelik ve son teslim tarihi (deadline)
- **Bildirim:** iPhone, Android ve bilgisayara hatırlatma
- **Çevrimdışı:** internet yokken son görülen takvim salt okunur açılır
- **Geri alma:** her değişiklik geri alınır, silinenler 30 gün saklanır
- **Yapay zeka:** Claude, ChatGPT, Grok ve başka MCP istemcileri takvimi okuyup değiştirebilir

Arayüz Türkçedir ve saatler her yerde Türkiye saatidir (UTC+3). Her şey tek bir program dosyası ile tek bir SQLite veritabanından oluşur. Tasarım kararları [TASARIM.md](TASARIM.md) dosyasındadır.

## İçindekiler
1. [Bilgisayarında çalıştırma](#bilgisayarında-çalıştırma)
2. [Kullanım](#kullanım)
3. [Terminalden kullanım](#terminalden-kullanım)
4. [Yapay zekadan kullanım](#yapay-zekadan-kullanım)
5. [Sunucuya kurma](#sunucuya-kurma)
6. [Sunucuyu güncelleme](#sunucuyu-güncelleme)
7. [Yedek ve geri yükleme](#yedek-ve-geri-yükleme)
8. [Sorun giderme](#sorun-giderme)
9. [Geliştirme](#geliştirme)

## Bilgisayarında çalıştırma
Gerekenler: Go 1.27, Node 26 ve `make`.

```sh
git clone https://github.com/MGurel8154/to-do-app.git
cd to-do-app
make build                                 # arayüzü ve programı derler, ./takvim dosyasını üretir
./takvim user add -email sen@example.com   # ilk hesabı açar, parolayı sorar (en az 6 karakter)
./takvim serve                             # sunucuyu başlatır
```

Tarayıcıda `http://localhost:8080` adresini aç ve giriş yap. Durdurmak için terminalde `Ctrl+C`'ye bas.

| Seçenek | Ne yapar? |
|---|---|
| `-db dosya` | Veritabanının yeri. Verilmezse `~/.local/share/takvim/takvim.db` |
| `-addr adres:port` | Dinlenen adres. Verilmezse `127.0.0.1:8080`, yani yalnızca bu bilgisayar |

`-db` bütün komutlarda (`serve`, `user add`, `passwd`), `-addr` yalnızca `serve` ile kullanılır.

## Kullanım

### Görev mi, etkinlik mi?
**Görev** yapılacak iştir, tamamlanır ve tarihi olmayabilir. **Etkinlik** belirli bir zamanda olur (sınav, toplantı), tamamlanmaz ve yalnızca takvimde görünür.

### Telefona kurma ve bildirimler
1. Siteyi telefonda aç. iPhone'da bunun için Safari kullan.
2. iPhone'da **Paylaş > Ana Ekrana Ekle**, Android'de tarayıcı menüsünden **Ana ekrana ekle** de.
3. Uygulamayı ana ekrandan aç, sağ üstteki hesap menüsünden **Bildirimler**'e gir ve **Bildirimleri aç**'a bas.

iPhone bildirime yalnızca ana ekrana eklenmiş uygulamada izin verir. Bildirimler her cihazda ayrı açılır ve HTTPS ister; `localhost` dışında `http://` adresinde çalışmaz.

### Telefonda hareketler
| Hareket | Sonuç |
|---|---|
| Takvimde öğeye dokunma | Seçer. Ay görünümünde adının tamamını da açar |
| Takvimde öğeye basılı tutma | Taşır |
| Ay görünümünde güne iki kez dokunma | O güne yeni öğe açar |
| Görevler'de göreve basılı tutma | Takvimi açar, görevi istediğin güne bırakırsın |
| Saatsiz görevin sağındaki iki çizgiyi sürükleme | Sırasını değiştirir |

Görev elindeyken Ay, Hafta, Gün ve ileri/geri düğmelerinin üzerinde yarım saniye beklersen ya da ikinci parmağınla dokunursan görünüm değişir.

### Klavye kısayolları
| Tuş | Sonuç |
|---|---|
| `Ctrl+K` | Arama |
| `Ctrl+Z` / `Ctrl+Shift+Z` | Geri al / ileri al |
| `Ctrl+C` / `Ctrl+V` | Seçili öğeyi kopyala / yapıştır |
| `Delete` | Seçili öğeyi sil |
| `Esc` | Seçimi kaldır |

### Hesaplar
Sunucudaki ilk hesap sahiptir. Başkasının hesap açması için sahip, hesap menüsündeki **Davet et**'ten bir kod üretir. Kod bir kez kullanılır ve 7 gün geçerlidir. Hesaplar birbirinin takvimini göremez.

Uygulama e-posta göndermez. Unutulan parola sunucuda yenilenir:

```sh
./takvim passwd -email sen@example.com                                              # kendi bilgisayarında
sudo -u takvim takvim passwd -db /var/lib/takvim/takvim.db -email sen@example.com   # sunucuda
```

Parola değişince erişim anahtarları ve bağlı uygulamalar iptal olur, öbür cihazlardaki oturumlar kapanır.

### Başka takvimden geçiş
Eski takvimini `.ics` dosyası olarak dışa aktar, sonra hesap menüsünden **.ics aktar**'ı seç. Kaydetmeden önce ne ekleneceğini gösterir. Aynı dosyayı yeniden vermek öğeleri çoğaltmaz.

## Terminalden kullanım
`make build` ile çıkan `takvim` dosyası aynı zamanda terminal istemcisidir. Her klasörden çalışması için `PATH` içindeki bir yere kopyala:

```sh
install -D takvim ~/.local/bin/takvim
```

1. Sitede **Hesap ayarları > Erişim anahtarları**'ndan bir anahtar üret. Anahtar yalnızca o an görünür.
2. Bağlan. Komut anahtarı sorar ve `~/.config/takvim/baglanti.json` dosyasına kaydeder:

```sh
takvim baglan -url https://takvim.example.com
```

| Komut | Ne yapar? |
|---|---|
| `takvim liste` | Bugünden başlayarak 7 günü gösterir. `-gun 30` ile süre değişir |
| `takvim ekle "Başlık"` | Görev ekler |
| `takvim ara kelime` | Başlık, not ve alt görevlerde arar |
| `takvim tamamla 2` | Son listedeki 2 numaralı görevi tamamlar |
| `takvim ac 2` | Tamamlanan görevi yeniden açar |
| `takvim sil 2` | Siler. Tekrarlanan öğenin bütün günleri için `-hepsi` ekle |
| `takvim geri` | Terminalden yapılan son değişikliği geri alır |

`ekle` komutunun seçenekleri:

| Seçenek | Örnek |
|---|---|
| `-tarih` | `yarın`, `cuma`, `28.12`, `2026-12-28` |
| `-saat`, `-sure` | `14:00`, `45` (dakika) |
| `-deadline` | `2026-12-31` |
| `-kategori`, `-not` | `Okul`, `"Kimlik götür"` |
| `-oncelik` | `0` yok, `1` düşük, `2` orta, `3` yüksek |
| `-hatirlat` | `60` (dakika önce) |
| `-etkinlik` | Görev yerine etkinlik ekler |

```sh
takvim ekle "Diş hekimi" -tarih cuma -saat 14:00 -sure 45 -hatirlat 60
```

## Yapay zekadan kullanım
Takvim aynı zamanda bir MCP sunucusudur. MCP, yapay zekaların başka uygulamaları kullanmasını sağlayan ortak standarttır. Bağlanan yapay zeka öğeleri listeler, arar, ekler, düzenler, tamamlar, siler ve yaptığını geri alabilir.

Her yerde aynı adres kullanılır: `https://takvim.example.com/mcp`

- **claude.ai, ChatGPT, Grok, Gemini:** Ayarlarda özel bağlayıcı (custom connector veya MCP server) ekleme bölümünü bul ve adresi ver. Takvim açılıp izin ister. Bu bölümün bulunması uygulamaya, plana ve ülkeye göre değişir.
- **Claude Code:**

```sh
claude mcp add --scope user --transport http takvim https://takvim.example.com/mcp
claude mcp login takvim
```

Tarayıcı açılamayan yerde izin yerine erişim anahtarı kullanılabilir. `claude mcp add` komutunun sonuna `--header "Authorization: Bearer takvim_..."` ekle.

İzin ekranında erişimin verileceği adres yazar. Bağlanmayı sen başlatmadıysan **Reddet**'e bas. Verilen izinleri **Hesap ayarları > Bağlı uygulamalar**'dan kesebilirsin.

Yapay zekaya giden kullanım ve gösterim talimatı `internal/server/mcp.go` içindeki `mcpInstructions` metnidir.

## Sunucuya kurma
Bu adımlar Debian 13 içindir. Bir sunucu, ona yönlendirilmiş bir alan adı ve `sudo` yetkisi olan bir kullanıcı gerekir. Örneklerdeki `SUNUCU` yerine `kullanici@sunucu-adresi`, `takvim.example.com` yerine kendi alan adını yaz.

**1. Kendi bilgisayarında** derle ve dosyaları gönder:

```sh
make server
ssh SUNUCU mkdir -p takvim-kurulum
scp deploy/takvim deploy/guncelle deploy/guncelle-kur deploy/takvim-yedek deploy/*.service deploy/*.timer SUNUCU:takvim-kurulum/
```

**2. Sunucuda** programı, servisleri ve onları çalıştıracak yetkisiz kullanıcıyı kur:

```sh
sudo apt install caddy sqlite3
sudo adduser --system --group --home /var/lib/takvim --no-create-home takvim
cd ~/takvim-kurulum
sudo install -m 755 takvim takvim-yedek /usr/local/bin/
sudo install -m 644 takvim.service takvim-yedek.service takvim-yedek.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now takvim takvim-yedek.timer
```

**3.** İlk hesabı aç:

```sh
sudo -u takvim takvim user add -db /var/lib/takvim/takvim.db -email sen@example.com
```

**4.** `/etc/caddy/Caddyfile` dosyasının içeriğini şununla değiştir. Caddy, HTTPS sertifikasını kendisi alır ve yeniler:

```
takvim.example.com {
	encode gzip
	reverse_proxy 127.0.0.1:8080
}
```

```sh
sudo systemctl reload caddy
```

Güvenlik duvarında 80 ve 443 açık olmalı. 8080'i açma; program yalnızca sunucunun içinden dinler.

**5.** Güncelleme komutunu bir kez kur:

```sh
sudo ~/takvim-kurulum/guncelle-kur
```

Bu komut `takvim-guncelle`'yi kurar ve yalnızca onun için `sudo` parolasını kaldırır. Sunucudaki hesabına girebilen biri bu durumda parola bilmeden takvimin programını değiştirebilir. İstemiyorsan bu adımı atla ve güncellerken `sudo ~/takvim-kurulum/guncelle` çalıştır.

## Sunucuyu güncelleme
Kendi bilgisayarında:

```sh
make server
scp deploy/takvim SUNUCU:takvim-kurulum/
ssh SUNUCU takvim-guncelle
```

`takvim-guncelle` takvimi durdurur, veritabanını kopyalar, yeni sürümü kurar ve sitenin cevap verdiğini denetler. Site açılmazsa eski programa ve güncelleme öncesindeki veriye kendiliğinden döner.

`deploy/guncelle` betiğinin kendisi değiştiyse sunucudaki kopyasını da yenile:

```sh
scp deploy/guncelle deploy/guncelle-kur SUNUCU:takvim-kurulum/
ssh -t SUNUCU sudo takvim-kurulum/guncelle-kur
```

## Yedek ve geri yükleme
Yedek her gece 04:00'te (Türkiye saati) `/var/lib/takvim-yedek` klasörüne alınır ve en yeni 30 tanesi saklanır. Yedekler sunucudadır: sunucu kaybolursa onlar da kaybolur. Arada bir kendi bilgisayarına da kopyala.

```sh
sudo systemctl start takvim-yedek          # hemen yedek al
sudo ls /var/lib/takvim-yedek              # yedekleri gör
```

Bir yedeğe dönmek, o yedekten sonra yapılan bütün değişiklikleri siler. Önce yukarıdaki komutla şimdiki halin yedeğini al, sonra `YEDEK` yerine dönmek istediğin dosyanın adını yaz:

```sh
sudo systemctl stop takvim
sudo rm -f /var/lib/takvim/takvim.db-wal /var/lib/takvim/takvim.db-shm
sudo install -o takvim -g takvim -m 600 /var/lib/takvim-yedek/YEDEK /var/lib/takvim/takvim.db
sudo systemctl start takvim
```

Kendi bilgisayarında çalıştırırken gece yedeği yoktur. Yine de yeni sürüm veritabanının yapısını değiştirecekse önce yanına `.yedek` uzantılı bir kopya bırakır.

## Sorun giderme
| Belirti | Bakılacak yer |
|---|---|
| Site açılmıyor | `sudo systemctl status takvim caddy` |
| Hatanın nedeni | `sudo journalctl -u takvim -n 50 --no-pager` |
| `address already in use` | O portta başka bir program çalışıyor. `-addr 127.0.0.1:8090` gibi başka bir port ver |
| Telefonda eski sürüm görünüyor | Uygulamayı tamamen kapatıp aç, gerekirse bir kez daha |
| Bildirim gelmiyor | **Bildirimler > Deneme bildirimi gönder**. iPhone'da uygulamanın ana ekrandan açıldığına bak |
| Bir görev kayboldu | Kategorisi gizlenmiş olabilir. Telefonda üstteki süzgeç düğmesine, bilgisayarda soldaki panele bak. Sonra hesap menüsünden **Silinenler**'e bak |
| "Çok fazla deneme" uyarısı | 15 dakika bekle |

## Geliştirme
İki terminal aç:

```sh
./takvim serve               # 1. terminal: API
cd web && npm run dev        # 2. terminal: arayüz, http://localhost:5173
```

5173'teki arayüz, dosyaları değiştirdikçe kendiliğinden yenilenir. Go kodu değişince sunucuyu yeniden derleyip başlat.

| Komut | Ne yapar? |
|---|---|
| `make build` | Arayüzü ve programı derler |
| `make run` | Derler ve başlatır |
| `make test` | Go ve arayüz birim testleri |
| `make e2e` | Tarayıcıda uçtan uca testler. Google Chrome gerekir, geçici veritabanı kullanır |
| `make server` | Sunucuya gidecek `deploy/takvim` dosyasını derler (Linux, x86-64) |
| `deploy/deneme.sh` | Güncelleme betiğini ve geri dönüşünü bu bilgisayarda sınar |

### Klasörler
| Klasör | İçinde ne var? |
|---|---|
| `cmd/takvim` | Programın başlangıcı ve komutları |
| `internal/planner` | Takvim kuralları: tekrar, düzenleme kapsamı, gecikme, hatırlatma zamanı |
| `internal/store` | SQLite veritabanı, geri alma geçmişi, yapı yükseltmeleri |
| `internal/server` | Giriş, HTTP API, MCP ve OAuth |
| `internal/notify` | Hatırlatmaları gönderme (Web Push) |
| `internal/cli` | Terminal komutları |
| `internal/ics` | `.ics` dosyası okuma |
| `web` | React arayüzü (`src`), tarayıcı testleri (`e2e`) |
| `deploy` | Sunucu servisleri, yedek ve güncelleme betikleri |
| `ogren` | Uygulamadan bağımsız Go alıştırmaları |
