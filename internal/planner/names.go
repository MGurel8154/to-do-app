package planner

import (
	"fmt"
	"time"
)

var (
	months   = [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}
	weekdays = [...]string{"Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"}
)

// DayName tarihi "28 Aralık Pazartesi" biçiminde yazar.
func DayName(date string) string {
	t, err := time.Parse(DateLayout, date)
	if err != nil {
		return date
	}
	return fmt.Sprintf("%d %s %s", t.Day(), months[t.Month()-1], weekdays[t.Weekday()])
}
