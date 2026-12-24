#!/bin/sh
# Testler için boş veritabanı ve tek hesapla sunucuyu açar.
set -e
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go build -o "$work/takvim" ../cmd/takvim
echo 'yalnızca test parolası' | "$work/takvim" user add -db "$work/test.db" -email test@example.com
"$work/takvim" serve -db "$work/test.db" -addr 127.0.0.1:${1:-5199} &
trap 'kill $! 2>/dev/null; rm -rf "$work"' EXIT INT TERM
wait $!
