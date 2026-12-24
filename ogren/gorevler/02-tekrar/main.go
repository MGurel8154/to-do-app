package main

import (
	"fmt"
	"iter"
	"time"
)

// daily, start'tan başlayıp interval günde bir tarih üretir. count 0 ise hiç bitmez.
func daily(start time.Time, interval, count int) iter.Seq[string] {
	return func(yield func(string) bool) {
		// TODO: burayı sen yaz.
	}
}

func main() {
	start := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)

	fmt.Println("Beklenen: 2026-12-30 2027-01-01 2027-01-03")
	for d := range daily(start, 2, 3) {
		fmt.Print(d, " ")
	}

	fmt.Println("\nBeklenen: 2026-12-30 2026-12-31 (sonsuz seriden break ile çıkılır)")
	for d := range daily(start, 1, 0) {
		if d > "2026-12-31" {
			break
		}
		fmt.Print(d, " ")
	}
	fmt.Println()
}
