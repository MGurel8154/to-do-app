// Package ics, Apple Calendar'ın dışa aktardığı .ics dosyasını öğelere çevirir.
package ics

import (
	"bufio"
	"cmp"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"takvim/internal/planner"
)

var ErrFormat = errors.New("not_a_calendar")

// Skip aktarılamayan etkinliktir. Reason istemcide metne çevrilir.
type Skip struct {
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type property struct {
	params map[string]string
	value  string
}

type event map[string][]property

func (e event) first(name string) (property, bool) {
	if len(e[name]) == 0 {
		return property{}, false
	}
	return e[name][0], true
}

func (e event) text(name string) string {
	p, _ := e.first(name)
	return strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";").Replace(p.value)
}

// Parse dosyadaki etkinlikleri okur. Bölgesiz saatler Türkiye saati kabul edilir.
func Parse(r io.Reader, newID func() string) ([]planner.Item, []Skip, error) {
	events, err := readEvents(r)
	if err != nil {
		return nil, nil, err
	}
	items, skipped := []planner.Item{}, []Skip{}
	series := map[string]int{}
	seen := map[string]bool{}
	var zones []*time.Location // items ile aynı sırada, dosyadaki bölgeler
	var overrides []event

	add := func(e event, uid string) {
		it, zone, reason := convert(e, newID)
		if reason != "" {
			skipped = append(skipped, Skip{Title: e.text("SUMMARY"), Reason: reason})
			return
		}
		it.ICalUID = uid
		if uid != "" && seen[uid] {
			return
		}
		seen[uid] = true
		if it.Recurrence != nil {
			series[uid] = len(items)
		}
		items = append(items, it)
		zones = append(zones, zone)
	}

	for _, e := range events {
		if _, ok := e.first("RECURRENCE-ID"); ok {
			overrides = append(overrides, e)
		} else if e.text("STATUS") != "CANCELLED" {
			add(e, e.text("UID"))
		}
	}
	// Serinin değiştirilmiş günleri: seride o gün iptal edilir, yerine tek öğe eklenir.
	for _, e := range overrides {
		uid := e.text("UID")
		p, _ := e.first("RECURRENCE-ID")
		t, err := parseTime(p, local)
		if err != nil {
			skipped = append(skipped, Skip{Title: e.text("SUMMARY"), Reason: "bad_date"})
			continue
		}
		if i, ok := series[uid]; ok {
			cancel(&items[i], t, zones[i])
		}
		if e.text("STATUS") != "CANCELLED" {
			delete(e, "RRULE")
			add(e, uid+"#"+t.local)
		}
	}
	for i := range items {
		items[i] = planner.FromZone(items[i], zones[i])
	}
	return items, skipped, nil
}

func readEvents(r io.Reader) ([]event, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 4<<20)
	var lines []string
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if len(lines) > 0 && line != "" && (line[0] == ' ' || line[0] == '\t') {
			lines[len(lines)-1] += line[1:]
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	var events []event
	var current event
	var stack []string
	calendar := false
	for _, line := range lines {
		name, p, ok := parseLine(strings.TrimPrefix(line, "\ufeff"))
		if !ok {
			continue
		}
		value := strings.ToUpper(p.value)
		switch {
		case name == "BEGIN":
			stack = append(stack, value)
			calendar = calendar || value == "VCALENDAR"
			if value == "VEVENT" {
				current = event{}
			}
		case name == "END":
			if len(stack) == 0 || stack[len(stack)-1] != value {
				return nil, ErrFormat
			}
			stack = stack[:len(stack)-1]
			if value == "VEVENT" {
				events = append(events, current)
				current = nil
			}
		case current != nil && stack[len(stack)-1] == "VEVENT":
			current[name] = append(current[name], p)
		}
	}
	if !calendar || len(stack) != 0 {
		return nil, ErrFormat
	}
	return events, nil
}

// parseLine "DTSTART;TZID=Europe/Istanbul:20261224T100000" satırını ayırır. Tırnak içindeki : ve ; atlanır.
func parseLine(line string) (string, property, bool) {
	p := property{params: map[string]string{}}
	var parts []string
	quoted, from, colon := false, 0, -1
	for i := 0; i < len(line) && colon < 0; i++ {
		switch {
		case line[i] == '"':
			quoted = !quoted
		case quoted:
		case line[i] == ';' || line[i] == ':':
			parts = append(parts, line[from:i])
			from = i + 1
			if line[i] == ':' {
				colon = i
			}
		}
	}
	if colon < 0 {
		return "", p, false
	}
	for _, param := range parts[1:] {
		key, value, _ := strings.Cut(param, "=")
		p.params[strings.ToUpper(key)] = strings.Trim(value, `"`)
	}
	p.value = line[colon+1:]
	return strings.ToUpper(parts[0]), p, true
}

type moment struct {
	local  string // planner.LocalLayout
	zone   *time.Location
	allDay bool
}

func (m moment) in(zone *time.Location) string {
	if m.allDay {
		return m.local
	}
	return m.time().In(zone).Format(planner.LocalLayout)
}

func (m moment) time() time.Time {
	t, _ := time.ParseInLocation(planner.LocalLayout, m.local, m.zone)
	return t
}

// local bölgesi yazılmamış saatlerin bölgesidir.
var local = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		return planner.Zone
	}
	return loc
}()

func parseTime(p property, zone *time.Location) (moment, error) {
	if p.params["VALUE"] == "DATE" || len(p.value) == 8 {
		t, err := time.Parse("20060102", p.value)
		return moment{local: t.Format(planner.LocalLayout), zone: zone, allDay: true}, err
	}
	value, utc := strings.CutSuffix(p.value, "Z")
	if utc {
		zone = time.UTC
	} else if name := p.params["TZID"]; name != "" {
		var err error
		if zone, err = time.LoadLocation(name); err != nil {
			return moment{}, err
		}
	}
	t, err := time.Parse("20060102T150405", value)
	return moment{local: t.Format(planner.LocalLayout), zone: zone}, err
}

// convert öğeyi dosyadaki saatiyle ve o saatin bölgesiyle döndürür.
func convert(e event, newID func() string) (planner.Item, *time.Location, string) {
	p, _ := e.first("DTSTART")
	start, err := parseTime(p, local)
	if err != nil {
		return planner.Item{}, nil, "bad_date"
	}
	it := planner.Item{
		ID: newID(), Kind: planner.KindEvent, Title: cmp.Or(strings.TrimSpace(e.text("SUMMARY")), "(Başlıksız)"),
		Note: e.text("DESCRIPTION"), Start: start.local, AllDay: start.allDay,
		Reminders: planner.DefaultReminders(),
	}
	if place := e.text("LOCATION"); place != "" {
		it.Note = strings.TrimSpace("Konum: " + place + "\n" + it.Note)
	}

	minutes := 0
	if p, ok := e.first("DTEND"); ok {
		end, err := parseTime(p, local)
		if err != nil {
			return it, start.zone, "bad_date"
		}
		minutes = int(end.time().Sub(start.time()).Minutes())
	} else if p, ok := e.first("DURATION"); ok {
		if minutes, ok = parseDuration(p.value); !ok {
			return it, start.zone, "bad_date"
		}
	}
	it.Duration = max(minutes, 15)
	if start.allDay {
		it.Duration = max(minutes, 1440)
	}

	if len(e["RRULE"]) > 1 || len(e["RDATE"]) > 0 {
		return it, start.zone, "unsupported_repeat"
	}
	if rule, ok := e.first("RRULE"); ok {
		if it.Recurrence, ok = parseRule(rule.value, start); !ok {
			return it, start.zone, "unsupported_repeat"
		}
		if !start.allDay && !shiftable(it.Recurrence, start) {
			return it, start.zone, "unsupported_repeat"
		}
		for _, p := range e["EXDATE"] {
			for value := range strings.SplitSeq(p.value, ",") {
				t, err := parseTime(property{p.params, value}, local)
				if err != nil {
					return it, start.zone, "bad_date"
				}
				cancel(&it, t, start.zone)
			}
		}
	}
	if err := it.Normalize(); err != nil {
		return it, start.zone, "invalid_event"
	}
	return it, start.zone, ""
}

func cancel(it *planner.Item, t moment, zone *time.Location) {
	if it.Occurrences == nil {
		it.Occurrences = map[string]planner.Occurrence{}
	}
	it.Occurrences[t.in(zone)[:10]] = planner.Occurrence{Cancelled: true}
}

// shiftable, Türkiye saatine çevrilince günü değişen serinin aynı günleri verip vermeyeceğini söyler.
// Ay sonuna denk gelen aylık ve birden çok günlü iki haftada bir tekrarlar kaydırılınca bozulur.
func shiftable(r *planner.Recurrence, start moment) bool {
	if planner.Convert(start.local, start.zone)[:10] == start.local[:10] {
		return true
	}
	day, _ := strconv.Atoi(start.local[8:10])
	return !(r.Freq == "monthly" && (day < 2 || day > 27)) && !(r.Freq == "weekly" && r.Interval > 1 && len(r.Weekdays) > 1)
}

var weekdays = map[string]int{"MO": 0, "TU": 1, "WE": 2, "TH": 3, "FR": 4, "SA": 5, "SU": 6}

// parseRule yalnızca aynı sonucu üretebildiğimiz kuralları kabul eder; gerisi kullanıcıya bildirilir.
func parseRule(value string, start moment) (*planner.Recurrence, bool) {
	r := &planner.Recurrence{Interval: 1}
	day, _ := strconv.Atoi(start.local[8:10])
	month, _ := strconv.Atoi(start.local[5:7])
	weekStart := "MO"
	yearly, byMonth := false, false
	var err error
	for part := range strings.SplitSeq(strings.ToUpper(strings.TrimSuffix(value, ";")), ";") {
		key, v, _ := strings.Cut(part, "=")
		switch key {
		case "FREQ":
			r.Freq = strings.ToLower(v)
			if v == "YEARLY" {
				yearly, r.Freq = true, "monthly" // her yıl = 12 ayda bir
			}
		case "INTERVAL":
			if r.Interval, err = strconv.Atoi(v); err != nil || r.Interval < 1 {
				return nil, false
			}
		case "COUNT":
			if r.Count, err = strconv.Atoi(v); err != nil || r.Count < 1 {
				return nil, false
			}
		case "UNTIL":
			until, err := parseTime(property{value: v}, start.zone)
			if err != nil {
				return nil, false
			}
			untilAt := until.in(start.zone)
			r.Until = untilAt[:10]
			if !until.allDay && !start.allDay && untilAt[11:] < start.local[11:] {
				t, _ := time.Parse(planner.DateLayout, r.Until)
				r.Until = t.AddDate(0, 0, -1).Format(planner.DateLayout)
			}
		case "BYDAY":
			for d := range strings.SplitSeq(v, ",") {
				n, ok := weekdays[d]
				if !ok {
					return nil, false
				}
				r.Weekdays = append(r.Weekdays, n)
			}
		case "BYMONTHDAY":
			if v != strconv.Itoa(day) {
				return nil, false
			}
		case "BYMONTH":
			if byMonth = true; v != strconv.Itoa(month) {
				return nil, false
			}
		case "WKST":
			weekStart = v
		default:
			return nil, false
		}
	}
	if yearly {
		r.Interval *= 12
	}
	if r.Freq != "daily" && r.Freq != "weekly" && r.Freq != "monthly" ||
		r.Freq != "weekly" && r.Weekdays != nil || byMonth && !yearly ||
		weekStart != "MO" && r.Freq == "weekly" && r.Interval > 1 && len(r.Weekdays) > 1 {
		return nil, false
	}
	return r, true
}

var durationPattern = regexp.MustCompile(`^\+?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:\d+S)?)?$`)

func parseDuration(value string) (int, bool) {
	m := durationPattern.FindStringSubmatch(value)
	if m == nil {
		return 0, false
	}
	total := 0
	for i, unit := range []int{7 * 1440, 1440, 60, 1} {
		n, _ := strconv.Atoi(m[i+1])
		total += n * unit
	}
	return total, true
}
