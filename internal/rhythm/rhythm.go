// Package rhythm tells when a channel, or a thread of one, has gone quiet
// for longer than usual: a nightly backup report that stopped coming, a
// monthly restore test that no longer runs.
//
// The usual interval is declared (expect_every in the applied file, or the
// settings) or learned from the history, but only for a regular series:
// alert channels, which have no rhythm, are never judged, and neither is
// a series made mostly of problems (an error repeated every hour).
package rhythm

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Every is an expected interval: a duration, or calendar months.
type Every struct {
	D      time.Duration
	Months int
}

// None is the "never watched" declaration.
const None = "none"

var errEvery = errors.New(`expected a duration such as 90m, 12h, 1d, 1w or 1mo, or "none"`)

// Parse reads "90m", "12h", "1d", "2w", "1mo" (calendar months).
func Parse(s string) (Every, error) {
	s = strings.TrimSpace(s)
	units := []struct {
		suffix string
		d      time.Duration
	}{{"mo", 0}, {"m", time.Minute}, {"h", time.Hour}, {"d", 24 * time.Hour}, {"w", 7 * 24 * time.Hour}}
	for _, u := range units {
		num, ok := strings.CutSuffix(s, u.suffix)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(num)
		if err != nil || n <= 0 || n > 10000 {
			return Every{}, errEvery
		}
		if u.suffix == "mo" {
			return Every{Months: n}, nil
		}
		e := Every{D: time.Duration(n) * u.d}
		if e.D < 5*time.Minute {
			return Every{}, fmt.Errorf("%w (5 minutes at least)", errEvery)
		}
		return e, nil
	}
	return Every{}, errEvery
}

// Valid checks a declaration: a duration, "none", or "" (learned).
func Valid(every, grace string) error {
	if every != "" && every != None {
		if _, err := Parse(every); err != nil {
			return fmt.Errorf("expect_every: %w", err)
		}
	}
	if grace != "" {
		if every == None {
			return errors.New(`grace: not with expect_every "none"`)
		}
		g, err := Parse(grace)
		if err != nil {
			return fmt.Errorf("grace: %w", err)
		}
		if g.Months > 0 {
			return errors.New("grace: in minutes, hours, days or weeks")
		}
	}
	return nil
}

// next is when the following message is due after t.
func (e Every) next(t time.Time) time.Time {
	if e.Months > 0 {
		return t.AddDate(0, e.Months, 0)
	}
	return t.Add(e.D)
}

// approx is the interval as a duration (a month: 30 days).
func (e Every) approx() time.Duration {
	if e.Months > 0 {
		return time.Duration(e.Months) * 30 * 24 * time.Hour
	}
	return e.D
}

// Margin past the due time before a series counts as quiet: half the
// interval, at most a day, so a missed run shows the same day whatever
// the rhythm (1 h 30 for an hourly one, 36 h daily, 8 days weekly, a
// month and a day monthly).
func Margin(e Every) time.Duration {
	return min(e.approx()/2, 24*time.Hour)
}

// Expect is a declaration for one series: Every "" (learn it), "none", or
// an interval, and an optional Grace replacing Margin. Since is when the
// interval was declared: a declared series without any message is late
// from there.
type Expect struct {
	Every string
	Grace string
	Since time.Time
}

// Status of a quiet series. Never: no message at all, Last is the
// declaration.
type Status struct {
	Last     time.Time
	Every    Every
	Declared bool
	Never    bool
}

// month: a learned interval between these is a calendar month.
const monthMin, monthMax = 27 * 24 * time.Hour, 32 * 24 * time.Hour

// Learning: a series is judged after MinRuns intervals (bursts of
// messages count as one run), and only when it is regular.
const (
	MinRuns   = 5
	burst     = 10 * time.Minute
	maxRuns   = 20
	regularOK = 0.8 // share of intervals within [0.6, 1.6] × the median
)

// Learn finds the usual interval of a series (times oldest first), or
// false when there is not enough history or no regular rhythm.
func Learn(times []time.Time) (Every, bool) {
	var runs []time.Time
	for _, t := range times {
		if len(runs) == 0 || t.Sub(runs[len(runs)-1]) >= burst {
			runs = append(runs, t)
		} else {
			runs[len(runs)-1] = t // a burst: dated by its last message
		}
	}
	if len(runs) < MinRuns+1 {
		return Every{}, false
	}
	if len(runs) > maxRuns+1 {
		runs = runs[len(runs)-maxRuns-1:]
	}
	gaps := make([]time.Duration, 0, len(runs)-1)
	for i := 1; i < len(runs); i++ {
		gaps = append(gaps, runs[i].Sub(runs[i-1]))
	}
	sorted := slices.Clone(gaps)
	slices.Sort(sorted)
	median := sorted[len(sorted)/2]
	ok := 0
	for _, g := range gaps {
		if g >= median*6/10 && g <= median*16/10 {
			ok++
		}
	}
	if float64(ok) < regularOK*float64(len(gaps)) {
		return Every{}, false
	}
	if median >= monthMin && median <= monthMax {
		return Every{Months: 1}, true
	}
	return Every{D: median}, true
}

// Judge says whether a series (its message times, oldest first) is quiet
// at now, given its declaration. A series without any message is only
// when declared, counting from the declaration. problems is how many of
// the messages are problems (urgent, error, warning): when they are most
// of them, the rhythm is not learned, since an alert that stops repeating
// is good news.
func Judge(times []time.Time, problems int, exp Expect, now time.Time) (Status, bool) {
	declared := exp.Every != ""
	never := len(times) == 0
	if exp.Every == None || never && (!declared || exp.Since.IsZero()) {
		return Status{}, false
	}
	last := exp.Since
	if !never {
		last = times[len(times)-1]
	}
	var every Every
	if declared {
		var err error
		if every, err = Parse(exp.Every); err != nil {
			return Status{}, false
		}
	} else {
		if 2*problems > len(times) {
			return Status{}, false
		}
		var ok bool
		if every, ok = Learn(times); !ok {
			return Status{}, false
		}
	}
	margin := Margin(every)
	if exp.Grace != "" {
		if g, err := Parse(exp.Grace); err == nil {
			margin = g.D
		}
	}
	if !now.After(every.next(last).Add(margin)) {
		return Status{}, false
	}
	return Status{Last: last, Every: every, Declared: declared, Never: never}, true
}
