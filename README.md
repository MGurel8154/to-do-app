# Takvim

Kişisel takvim ve to-do uygulaması. Kararlar: [TASARIM.md](TASARIM.md).

## Çalıştırma
Go 1.27 ve Node 26 gerekir.

```sh
make build
./takvim user add -email sen@example.com   # ilk hesap; parolayı terminalde sorar, en az 6 karakter
./takvim serve                             # http://localhost:8080
```

Veriler `~/.local/share/takvim/takvim.db` dosyasında durur. Yeni sürüm veritabanı yapısını değiştirecekse önce yanına `.yedek` uzantılı bir kopya bırakır. Başka yer için `-db dosya` kullan. Unutulan parolayı yenilemek için: `./takvim passwd -email ...`. Sonraki hesaplar, ilk hesabın menüden ürettiği davet koduyla sitede açılır.

## Terminalden kullanım
Sitede Hesap ayarları > Erişim anahtarları'ndan bir anahtar üret, sonra:

```sh
takvim baglan -url https://takvim.example.com   # anahtarı sorar, ~/.config/takvim içine kaydeder
takvim liste
takvim ekle "Diş hekimi" -tarih cuma -saat 14:00 -sure 45 -hatirlat 60
takvim tamamla 2                                # son listedeki numara
takvim geri                                     # son değişikliği geri alır
```

Bütün komutlar için seçeneksiz `takvim` yaz.

## Yapay zekadan kullanım (MCP)
Takvim, `/mcp` adresinde bir MCP sunucusudur. claude.ai, ChatGPT, Grok ve Gemini'de ayarlardan özel bağlayıcı (connector) olarak `https://takvim.example.com/mcp` adresini ekle; site açılıp izin ister. Claude Code'da:

```sh
claude mcp add --scope user --transport http takvim https://takvim.example.com/mcp
```

Sonra `/mcp` yazıp takvim'i seç ve giriş yap. Tarayıcı açılamayan yerde Hesap ayarları > Erişim anahtarları'ndan üretilen anahtar da olur: `--header "Authorization: Bearer takvim_..."`. Verilen izinler Hesap ayarları > Bağlı uygulamalar'dan kesilir.

Yapay zekanın öğeleri nasıl göstereceği `internal/server/mcp.go` içindeki `mcpInstructions` metninde yazar.

Listeleme, arama, ekleme, düzenleme, tamamlama, silme ve geri alma araçları vardır.

## Sunucuya kurma
`deploy/` klasöründe systemd servisi, gece yedeği ve `guncelle` betiği durur. Yeni sürüm için:

```sh
make server                                  # deploy/takvim: her Linux'ta çalışan tek dosya
scp deploy/takvim SUNUCU:takvim-kurulum/
ssh SUNUCU takvim-guncelle                   # açılmazsa eski sürüme ve veriye kendiliğinden döner
```

`takvim-guncelle` sunucuya bir kez kurulur; bundan sonra parola sormaz. `guncelle` betiği değişirse yinelenir:

```sh
scp deploy/guncelle deploy/guncelle-kur SUNUCU:takvim-kurulum/
ssh -t SUNUCU sudo takvim-kurulum/guncelle-kur
```

`deploy/deneme.sh` bu betiği yerelde sınar.

## Geliştirme
`./takvim serve` açıkken `cd web && npm run dev` arayüzü anında yenilenen biçimde `http://localhost:5173` adresinde açar.

`make test` birim testlerini, `make e2e` Chrome'daki uçtan uca testleri koşturur. Uçtan uca testler geçici bir veritabanı kullanır.

## Klasörler
- `cmd/takvim`: komut satırı ve sunucunun başlangıcı
- `internal/planner`: tekrar, düzenleme kapsamı, gecikme kuralları
- `internal/store`: SQLite ve geri alma geçmişi
- `internal/server`: giriş ve HTTP API
- `internal/notify`: zamanı gelen hatırlatmaları telefona ve tarayıcıya gönderme (Web Push)
- `internal/cli`: terminal komutları
- `internal/ics`: `.ics` okuma
- `web`: React arayüzü
- `ogren`: uygulamadan bağımsız Go görevleri
