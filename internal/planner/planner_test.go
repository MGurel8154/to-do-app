package planner

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
)

func ids() func() string {
	n := 0
	return func() string { n++; return fmt.Sprintf("id%d", n) }
}

func ptr[T any](v T) *T { return &v }

func series(t *testing.T, start, rule string) Item {
	t.Helper()
	it, err := New(Patch{Title: ptr("Ders"), Start: &start, Recurrence: json.RawMessage(rule)}, nil, ids())
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func dates(it Item, through string) []string {
	var out []string
	for d := range it.Dates(through) {
		if !it.Occurrences[d].Cancelled {
			out = append(out, d)
		}
	}
	return out
}

func equal(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDates(t *testing.T) {
	cases := []struct {
		name, start, rule string
		want              []string
	}{
		{"günlük aralık", "2026-12-30T10:00", `{"freq":"daily","interval":2}`, []string{"2026-12-30", "2027-01-01", "2027-01-03"}},
		{"haftalık çok gün", "2026-12-24T10:00", `{"freq":"weekly","weekdays":[1,3]}`, []string{"2026-12-24", "2026-12-29", "2026-12-31"}},
		{"iki haftada bir", "2026-12-20T10:00", `{"freq":"weekly","interval":2}`, []string{"2026-12-20", "2027-01-03"}},
		{"adet sınırı", "2026-12-24T10:00", `{"freq":"daily","count":2}`, []string{"2026-12-24", "2026-12-25"}},
		{"bitiş dahil", "2026-12-24T10:00", `{"freq":"daily","until":"2026-12-25"}`, []string{"2026-12-24", "2026-12-25"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { equal(t, dates(series(t, c.start, c.rule), "2027-01-03"), c.want) })
	}
	t.Run("ayın 31'i olmayan ay atlanır", func(t *testing.T) {
		equal(t, dates(series(t, "2027-01-31T10:00", `{"freq":"monthly"}`), "2027-05-31"),
			[]string{"2027-01-31", "2027-03-31", "2027-05-31"})
	})
}

func TestFromZone(t *testing.T) {
	// Salı 22:30 UTC, Türkiye'de çarşamba 01:30'dur; seri de bir gün kayar.
	it := series(t, "2026-12-22T22:30", `{"freq":"weekly","weekdays":[1],"until":"2027-01-05"}`)
	it.setOccurrence("2026-12-29", Occurrence{Cancelled: true})
	it = FromZone(it, time.UTC)
	equal(t, []string{it.Start}, []string{"2026-12-23T01:30"})
	from := time.Date(2026, 12, 20, 0, 0, 0, 0, Zone)
	var got []string
	for _, e := range Entries([]Item{it}, from, from.AddDate(0, 0, 40), from) {
		got = append(got, e.Start)
	}
	equal(t, got, []string{"2026-12-23T01:30", "2027-01-06T01:30"})
	// 2016 öncesinin kış saati (UTC+2) dönüşümde korunur.
	equal(t, []string{Convert("2015-01-10T08:00", time.UTC)}, []string{"2015-01-10T10:00"})
}

func TestEditScopes(t *testing.T) {
	const rule = `{"freq":"weekly","weekdays":[1],"count":4}` // salı
	move := Patch{Start: ptr("2027-01-06T12:05")}             // 5 Ocak salıdan çarşambaya
	base := func() Item {
		it := series(t, "2026-12-29T10:00", rule)
		done, err := SetDone(it, "2027-01-12", true, time.Unix(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		return done[0]
	}

	t.Run("yalnızca bu", func(t *testing.T) {
		out, err := Edit(base(), move, ScopeThis, "2027-01-05", ids())
		if err != nil {
			t.Fatal(err)
		}
		equal(t, dates(out[0], "2027-12-31"), []string{"2026-12-29", "2027-01-12", "2027-01-19"})
		if out[1].Start != "2027-01-06T12:05" || out[1].Recurrence != nil {
			t.Fatalf("beklenmeyen tek öğe: %+v", out[1])
		}
	})
	t.Run("bu ve sonrakiler", func(t *testing.T) {
		out, err := Edit(base(), move, ScopeFollowing, "2027-01-05", ids())
		if err != nil {
			t.Fatal(err)
		}
		equal(t, dates(out[0], "2027-12-31"), []string{"2026-12-29"})
		equal(t, dates(out[1], "2027-12-31"), []string{"2027-01-06", "2027-01-13", "2027-01-20"})
		if out[1].Occurrences["2027-01-13"].DoneAt == 0 {
			t.Fatal("tamamlanma bilgisi yeni seriye taşınmadı")
		}
	})
	t.Run("hepsi", func(t *testing.T) {
		out, err := Edit(base(), move, ScopeAll, "2027-01-05", ids())
		if err != nil {
			t.Fatal(err)
		}
		equal(t, dates(out[0], "2027-12-31"), []string{"2026-12-30", "2027-01-06", "2027-01-13", "2027-01-20"})
		if out[0].Start != "2026-12-30T12:05" {
			t.Fatal(out[0].Start)
		}
	})
	t.Run("tekrar kaldırılınca bakılan gün kalır", func(t *testing.T) {
		out, err := Edit(base(), Patch{Recurrence: json.RawMessage("null")}, ScopeAll, "2027-01-12", ids())
		if err != nil {
			t.Fatal(err)
		}
		if out[0].Start != "2027-01-12T10:00" || out[0].DoneAt == 0 {
			t.Fatalf("%+v", out[0])
		}
	})
}

func TestDeleteScopes(t *testing.T) {
	it := series(t, "2026-12-24T10:00", `{"freq":"daily","count":4}`)
	one, _ := Delete(it, ScopeThis, "2026-12-25", time.Unix(1, 0))
	equal(t, dates(one[0], "2027-12-31"), []string{"2026-12-24", "2026-12-26", "2026-12-27"})
	rest, _ := Delete(it, ScopeFollowing, "2026-12-26", time.Unix(1, 0))
	equal(t, dates(rest[0], "2027-12-31"), []string{"2026-12-24", "2026-12-25"})
	first, _ := Delete(it, ScopeFollowing, "2026-12-24", time.Unix(1, 0))
	if first[0].DeletedAt == 0 {
		t.Fatal("ilk günden sonrası silinince seri silinmeli")
	}
}

func TestOverdue(t *testing.T) {
	now := instant("2026-12-24T12:00")
	cases := []struct {
		name  string
		patch Patch
		want  bool
	}{
		{"bugünkü saatsiz deadline", Patch{Deadline: ptr("2026-12-24")}, false},
		{"dünkü deadline", Patch{Deadline: ptr("2026-12-23")}, true},
		{"saati geçmiş plan", Patch{Start: ptr("2026-12-24T10:00")}, true},
		{"süren plan", Patch{Start: ptr("2026-12-24T11:30")}, false},
		{"geçmiş etkinlik", Patch{Kind: ptr(KindEvent), Start: ptr("2026-12-20T10:00")}, false},
	}
	for _, c := range cases {
		c.patch.Title = ptr("x")
		it, err := New(c.patch, nil, ids())
		if err != nil {
			t.Fatal(err)
		}
		if got := it.overdue(now); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestSameName(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"İş", "iş", true}, {"İş", "İŞ", true}, {"Kişisel", "KİŞİSEL", true}, {"Fitness", "FITNESS", true},
		{"Isı", "ISI", true}, {"İş", "Okul", false}, {"İş", "", false},
	} {
		if SameName(c.a, c.b) != c.same || SameName(c.b, c.a) != c.same {
			t.Errorf("%q %q: beklenen %v", c.a, c.b, c.same)
		}
	}
}
