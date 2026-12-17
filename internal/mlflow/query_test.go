package mlflow

import (
	"fmt"
	"testing"
	"time"
)

func TestParseQueryDateTokens(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 30, 0, 0, time.Local)
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.Local) }
	cases := []struct {
		in       string
		text     string
		from, to time.Time
	}{
		{"yolo", "yolo", time.Time{}, time.Time{}},
		{"7d", "", now.Add(-7 * 24 * time.Hour), time.Time{}},
		{"24h yolo", "yolo", now.Add(-24 * time.Hour), time.Time{}},
		{"2w", "", now.Add(-14 * 24 * time.Hour), time.Time{}},
		{"today", "", day(17), day(18)},
		{"Yesterday", "", day(16), day(17)},
		{"2026-12-05", "", day(5), day(6)},
		{">2026-12-05", "", day(6), time.Time{}},
		{">=2026-12-05", "", day(5), time.Time{}},
		{"<2026-12-10", "", time.Time{}, day(10)},
		{"<=2026-12-10", "", time.Time{}, day(11)},
		{"rf >=2026-12-01 <2026-12-10 det", "rf det", day(1), day(10)},
		{">=2026-12-01 >=2026-12-03", "", day(3), time.Time{}},       // tighter bound wins
		{"v8 2026-13-45", "v8 2026-13-45", time.Time{}, time.Time{}}, // invalid date is text
	}
	for _, c := range cases {
		q := ParseQuery(c.in, now)
		if q.Text != c.text || !q.From.Equal(c.from) || !q.To.Equal(c.to) {
			t.Errorf("ParseQuery(%q) = {%q %v %v}, want {%q %v %v}",
				c.in, q.Text, q.From, q.To, c.text, c.from, c.to)
		}
	}
}

func TestQueryFilterCombinesClauses(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 30, 0, 0, time.Local)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	to := time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local)
	got := RunFilter("ab >=2026-12-01 <2026-12-10", now)
	want := fmt.Sprintf("attributes.run_name ILIKE '%%a%%b%%' AND attributes.start_time >= %d"+
		" AND attributes.start_time < %d", from.UnixMilli(), to.UnixMilli())
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if RunFilter("7d", now) != fmt.Sprintf("attributes.start_time >= %d", now.Add(-7*24*time.Hour).UnixMilli()) {
		t.Fatalf("7d filter = %q", RunFilter("7d", now))
	}
}
