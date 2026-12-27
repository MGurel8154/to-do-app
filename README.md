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

## Geliştirme
`./takvim serve` açıkken `cd web && npm run dev` arayüzü anında yenilenen biçimde `http://localhost:5173` adresinde açar.

`make test` birim testlerini, `make e2e` Chrome'daki uçtan uca testleri koşturur. Uçtan uca testler geçici bir veritabanı kullanır.

## Klasörler
- `cmd/takvim`: komut satırı ve sunucunun başlangıcı
- `internal/planner`: tekrar, düzenleme kapsamı, gecikme kuralları
- `internal/store`: SQLite ve geri alma geçmişi
- `internal/server`: giriş ve HTTP API
- `internal/notify`: zamanı gelen hatırlatmaları telefona ve tarayıcıya gönderme (Web Push)
- `internal/ics`: `.ics` okuma
- `web`: React arayüzü
- `ogren`: uygulamadan bağımsız Go görevleri
