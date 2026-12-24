package main

import (
	"fmt"
	"sync"
	"time"
)

// limiter her anahtara window süresi içinde en çok max deneme hakkı verir.
type limiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
	max      int
	window   time.Duration
}

// allow denemeyi kaydeder. Hak bittiyse kaydetmeden false döndürür.
func (l *limiter) allow(key string, now time.Time) bool {
	// TODO: burayı sen yaz.
	return false
}

func main() {
	l := &limiter{attempts: map[string][]time.Time{}, max: 3, window: time.Minute}
	now := time.Now()

	// 100 goroutine aynı anda dener. Yalnızca 3'ü geçmeli.
	var wg sync.WaitGroup
	var mu sync.Mutex
	passed := 0
	for range 100 {
		wg.Go(func() {
			if l.allow("ev", now) {
				mu.Lock()
				passed++
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	fmt.Println("aynı anda geçen:", passed, "  beklenen: 3")
	fmt.Println("başka adres:", l.allow("iş", now), "  beklenen: true")
	fmt.Println("30 sn sonra:", l.allow("ev", now.Add(30*time.Second)), "  beklenen: false")
	fmt.Println("61 sn sonra:", l.allow("ev", now.Add(61*time.Second)), "  beklenen: true")
}
