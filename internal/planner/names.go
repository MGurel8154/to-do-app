package planner

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

var (
	months   = [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}
	weekdays = [...]string{"Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"}
)

// SameName iki adı büyük/küçük harfe bakmadan karşılaştırır. Türkçe kural "İş" ile "iş"i,
// genel kural "FITNESS" ile "fitness"ı eşler; tek başına ikisi de yetmez.
func SameName(a, b string) bool {
	lower := func(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }
	return lower(a) == lower(b) || strings.EqualFold(a, b)
}

// DayName tarihi "28 Aralık Pazartesi" biçiminde yazar.
func DayName(date string) string {
	t, err := time.Parse(DateLayout, date)
	if err != nil {
		return date
	}
	return fmt.Sprintf("%d %s %s", t.Day(), months[t.Month()-1], weekdays[t.Weekday()])
}
