package ics

import (
	"slices"
	"strings"
	"testing"

	"takvim/internal/planner"
)

func parse(t *testing.T, body string) ([]planner.Item, []Skip) {
	t.Helper()
	text := "BEGIN:VCALENDAR\nVERSION:2.0\n" + body + "\nEND:VCALENDAR\n"
	items, skipped, err := Parse(strings.NewReader(strings.ReplaceAll(text, "\n", "\r\n")), "Europe/Istanbul", func() string { return "id" })
	if err != nil {
		t.Fatal(err)
	}
	return items, skipped
}

func occurrences(it planner.Item, through string) []string {
	var out []string
	for d := range it.Dates(through) {
		if !it.Occurrences[d].Cancelled {
			out = append(out, d)
		}
	}
	return out
}

func TestSingleEvents(t *testing.T) {
	items, skipped := parse(t, `BEGIN:VEVENT
UID:a
SUMMARY:Uzun ba
 şlık\, virgüllü
LOCATION:Ofis
DESCRIPTION:Bir\nİki
DTSTART;TZID="Europe/Istanbul":20261224T100500
DTEND;TZID=Europe/Istanbul:20261224T113000
BEGIN:VALARM
SUMMARY:Alarm başlığı karışmamalı
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:b
SUMMARY:Tatil
DTSTART;VALUE=DATE:20261230
DTEND;VALUE=DATE:20270102
END:VEVENT
BEGIN:VEVENT
UID:c
SUMMARY:UTC
DTSTART:20261224T070000Z
DURATION:PT1H30M
END:VEVENT`)
	if len(skipped) != 0 || len(items) != 3 {
		t.Fatalf("%v %v", items, skipped)
	}
	a, b, c := items[0], items[1], items[2]
	if a.Title != "Uzun başlık, virgüllü" || a.Note != "Konum: Ofis\nBir\nİki" || a.Start != "2026-12-24T10:05" || a.Duration != 85 {
		t.Errorf("%+v", a)
	}
	if !b.AllDay || b.Duration != 3*1440 {
		t.Errorf("%+v", b)
	}
	if c.TZ != "UTC" || c.Duration != 90 {
		t.Errorf("%+v", c)
	}
}

func TestSeriesWithExceptions(t *testing.T) {
	items, skipped := parse(t, `BEGIN:VEVENT
UID:s
SUMMARY:Ders
DTSTART;TZID=Europe/Istanbul:20261201T100000
DTEND;TZID=Europe/Istanbul:20261201T110000
RRULE:FREQ=WEEKLY;BYDAY=TU,TH;UNTIL=20261217T065959Z
EXDATE;TZID=Europe/Istanbul:20261203T100000
END:VEVENT
BEGIN:VEVENT
UID:s
RECURRENCE-ID;TZID=Europe/Istanbul:20261210T100000
SUMMARY:Ders (kaydı)
DTSTART;TZID=Europe/Istanbul:20261211T140000
DTEND;TZID=Europe/Istanbul:20261211T150000
END:VEVENT`)
	if len(skipped) != 0 || len(items) != 2 {
		t.Fatalf("%v %v", items, skipped)
	}
	// 17 Aralık 09:59'da biten kural, o günkü 10:00 dersini içermez.
	if got, want := occurrences(items[0], "2027-01-01"), []string{"2026-12-01", "2026-12-08", "2026-12-15"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if items[1].Start != "2026-12-11T14:00" || items[1].ICalUID == items[0].ICalUID {
		t.Errorf("%+v", items[1])
	}
}

func TestRules(t *testing.T) {
	cases := map[string]bool{
		"FREQ=YEARLY":                         true,
		"FREQ=MONTHLY;BYMONTHDAY=1":           true,
		"FREQ=MONTHLY;BYDAY=1TU":              false,
		"FREQ=MONTHLY;BYMONTHDAY=-1":          false,
		"FREQ=DAILY;BYDAY=MO":                 false,
		"FREQ=HOURLY":                         false,
		"FREQ=WEEKLY;INTERVAL=2;WKST=SU":      true,
		"FREQ=WEEKLY;BYDAY=TU;BYSETPOS=1":     false,
		"FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=1": true,
	}
	for rule, ok := range cases {
		items, skipped := parse(t, "BEGIN:VEVENT\nUID:x\nSUMMARY:X\nDTSTART;VALUE=DATE:20261201\nRRULE:"+rule+"\nEND:VEVENT")
		if (len(items) == 1) != ok || (len(skipped) == 0) != ok {
			t.Errorf("%s: %v %v", rule, items, skipped)
		}
	}
}

func TestRejectsOtherFiles(t *testing.T) {
	for _, text := range []string{"", "merhaba", "BEGIN:VCALENDAR\nBEGIN:VEVENT\nEND:VCALENDAR"} {
		if _, _, err := Parse(strings.NewReader(text), "UTC", func() string { return "" }); err == nil {
			t.Errorf("%q kabul edildi", text)
		}
	}
}
