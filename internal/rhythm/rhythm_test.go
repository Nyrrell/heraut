package rhythm

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	ok := map[string]Every{
		"90m": {D: 90 * time.Minute}, "12h": {D: 12 * time.Hour}, "1d": {D: 24 * time.Hour},
		"2w": {D: 14 * 24 * time.Hour}, "1mo": {Months: 1}, " 3mo ": {Months: 3},
	}
	for s, want := range ok {
		if got, err := Parse(s); err != nil || got != want {
			t.Errorf("Parse(%q) = %v, %v; want %v", s, got, err, want)
		}
	}
	for _, s := range []string{"", "1", "d", "0d", "-1d", "1y", "2m", "1.5d", "none"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q): no error", s)
		}
	}
	if err := Valid("none", "1d"); err == nil {
		t.Error("grace with none accepted")
	}
	if err := Valid("1d", "1mo"); err == nil {
		t.Error("grace in months accepted")
	}
	if err := Valid("", ""); err != nil {
		t.Error(err)
	}
}

func TestMargin(t *testing.T) {
	for every, want := range map[string]time.Duration{
		"1h": 30 * time.Minute, "1d": 12 * time.Hour, "1w": 24 * time.Hour, "1mo": 24 * time.Hour,
	} {
		e, _ := Parse(every)
		if got := Margin(e); got != want {
			t.Errorf("Margin(%s) = %v; want %v", every, got, want)
		}
	}
}

var base = time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)

// series: n messages, one every gap (with a jitter of up to ±jitter).
func series(n int, gap time.Duration, jitter ...time.Duration) []time.Time {
	var out []time.Time
	for i := range n {
		t := base.Add(time.Duration(i) * gap)
		if len(jitter) > 0 && i%2 == 1 {
			t = t.Add(jitter[0])
		}
		out = append(out, t)
	}
	return out
}

func TestLearn(t *testing.T) {
	day := 24 * time.Hour
	if e, ok := Learn(series(10, day, 40*time.Minute)); !ok || e.D != day && e.D != day+40*time.Minute && e.D != day-40*time.Minute {
		t.Errorf("daily: %v %v", e, ok)
	}
	if _, ok := Learn(series(5, day)); ok {
		t.Error("judged with 4 intervals")
	}
	// Alerts: no rhythm.
	irregular := []time.Time{base, base.Add(3 * time.Hour), base.Add(50 * time.Hour), base.Add(51 * time.Hour),
		base.Add(200 * time.Hour), base.Add(201 * time.Hour), base.Add(400 * time.Hour), base.Add(700 * time.Hour)}
	if e, ok := Learn(irregular); ok {
		t.Errorf("irregular judged: %v", e)
	}
	// Bursts count as one run.
	var bursty []time.Time
	for _, t0 := range series(8, day) {
		bursty = append(bursty, t0, t0.Add(time.Minute), t0.Add(2*time.Minute))
	}
	if e, ok := Learn(bursty); !ok || e.D != day {
		t.Errorf("bursts: %v %v", e, ok)
	}
	// About a month: a calendar month.
	var monthly []time.Time
	for i := range 8 {
		monthly = append(monthly, base.AddDate(0, i, 0))
	}
	if e, ok := Learn(monthly); !ok || e != (Every{Months: 1}) {
		t.Errorf("monthly: %v %v", e, ok)
	}
	if e, ok := Learn(series(8, 20*day)); !ok || e.D != 20*day {
		t.Errorf("20 days: %v %v", e, ok)
	}
}

func TestJudge(t *testing.T) {
	day := 24 * time.Hour
	daily := series(10, day)
	last := daily[len(daily)-1]
	cases := []struct {
		name  string
		times []time.Time
		exp   Expect
		now   time.Time
		quiet bool
		// problems among times (urgent, error, warning)
		problems int
	}{
		{"learned, on time", daily, Expect{}, last.Add(35 * time.Hour), false, 0},
		{"learned, late", daily, Expect{}, last.Add(37 * time.Hour), true, 0},
		{"learned, half problems", daily, Expect{}, last.Add(37 * time.Hour), true, 5},
		{"learned, mostly problems", daily, Expect{}, last.Add(37 * time.Hour), false, 6},
		{"declared, mostly problems", daily, Expect{Every: "1d"}, last.Add(37 * time.Hour), true, 10},
		{"none", daily, Expect{Every: None}, last.Add(100 * day), false, 0},
		{"declared monthly, within the margin", daily[:1], Expect{Every: "1mo"}, daily[0].AddDate(0, 1, 0).Add(23 * time.Hour), false, 0},
		{"declared monthly, late", daily[:1], Expect{Every: "1mo"}, daily[0].AddDate(0, 1, 0).Add(25 * time.Hour), true, 0},
		{"grace", daily, Expect{Every: "1d", Grace: "3d"}, last.Add(3 * day), false, 0},
		{"grace passed", daily, Expect{Every: "1d", Grace: "3d"}, last.Add(4*day + time.Minute), true, 0},
		{"empty", nil, Expect{Every: "1d"}, base, false, 0},
		{"never received, on time", nil, Expect{Every: "1mo", Since: base}, base.AddDate(0, 1, 0).Add(23 * time.Hour), false, 0},
		{"never received, late", nil, Expect{Every: "1mo", Since: base}, base.AddDate(0, 1, 0).Add(25 * time.Hour), true, 0},
		{"never received, learned", nil, Expect{Since: base}, base.AddDate(1, 0, 0), false, 0},
	}
	for _, c := range cases {
		st, quiet := Judge(c.times, c.problems, c.exp, c.now)
		if quiet != c.quiet {
			t.Errorf("%s: quiet = %v; want %v", c.name, quiet, c.quiet)
		}
		if quiet && st.Declared != (c.exp.Every != "") {
			t.Errorf("%s: declared = %v", c.name, st.Declared)
		}
		if quiet && st.Never != (len(c.times) == 0) {
			t.Errorf("%s: never = %v", c.name, st.Never)
		}
	}
}
