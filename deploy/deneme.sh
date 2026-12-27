#!/bin/bash
# guncelle betiğini sahte systemctl ile, bu bilgisayarda ve geçici klasörde sınar. sudo gerekmez.
set -uo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
mkdir "$work/bin" "$work/data"
finish() { [ -f "$work/pid" ] && kill "$(cat "$work/pid")" 2>/dev/null; rm -rf "$work"; }
trap finish EXIT
export WORK=$work PORT=18123 NEW=$work/yeni PROGRAM=$work/takvim DATA=$work/data OWNER=$(id -un)

cat >"$work/bin/systemctl" <<'S'
#!/bin/bash
alive() { [ -f "$WORK/pid" ] && kill -0 "$(cat "$WORK/pid")" 2>/dev/null; }
case $1 in
start) "$PROGRAM" serve -db "$DATA/takvim.db" -addr "127.0.0.1:$PORT" >>"$WORK/log" 2>&1 & echo $! >"$WORK/pid" ;;
stop) alive && kill "$(cat "$WORK/pid")"; while alive; do sleep 0.1; done ;;
is-active) alive ;;
esac
S
printf '#!/bin/sh\n[ "$1" = -u ] && echo 0 || exec /usr/bin/id "$@"\n' >"$work/bin/id"
printf '#!/bin/sh\nexit 0\n' >"$work/bin/chown"
# install, sahibi değiştirmek için root ister; denemede o seçenekler atılır.
printf '#!/bin/bash\nargs=(); while [ $# -gt 0 ]; do case $1 in -o|-g) shift 2;; *) args+=("$1"); shift;; esac; done\nexec /usr/bin/install "${args[@]}"\n' >"$work/bin/install"
chmod +x "$work"/bin/*
export PATH=$work/bin:$PATH

fail() { echo "HATA: $1"; cat "$work/out" "$work/log"; exit 1; }
users() { sqlite3 -readonly "$DATA/takvim.db" 'SELECT count(*) FROM users'; }

go build -o "$PROGRAM" ./cmd/takvim || exit 1
echo parola1 | "$PROGRAM" user add -db "$DATA/takvim.db" -email a@example.com >/dev/null
systemctl start

# 1. Sağlam sürüm kurulur.
go build -ldflags '-X main.unused=1 -s' -o "$NEW" ./cmd/takvim
bash deploy/guncelle >"$work/out" 2>&1 || fail "sağlam sürüm kurulamadı"
cmp -s "$NEW" "$PROGRAM" && [ "$(users)" = 1 ] || fail "yeni sürüm yerinde değil"

# 2. Veritabanını bozup açılmayan sürüm geri alınır.
printf '#!/bin/sh\nsqlite3 "$3" "DELETE FROM users"\nexit 1\n' >"$NEW"
bash deploy/guncelle >"$work/out" 2>&1 && fail "bozuk sürüm başarılı sayıldı"
grep -q 'Eski sürüm çalışıyor' "$work/out" && [ "$(users)" = 1 ] || fail "eski sürüme dönülmedi"
systemctl stop
echo "guncelle betiği: tamam"
