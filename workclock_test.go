// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

package workclock

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	officeRules = `{"type":"rules","zone":"UTC","workdays":[{"start":"09:00","end":"17:00","days":["mon","tue","wed","thu","fri"]}]}`
	office      = `{"spec":1,"schedule":` + officeRules + `}`
)

var monday = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)

func parse(t *testing.T, document string) *Schedule {
	t.Helper()
	s, err := ParseSchedule([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func wantError(t *testing.T, name string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: got %v, want %v", name, err, want)
	}
}

func TestErrorCodes(t *testing.T) {
	for _, want := range []Error{
		ErrInvalidArgument, ErrInvalidJSON, ErrUnsupportedVersion, ErrInvalidValue, ErrLimitExceeded,
		ErrUnsupportedOperation, ErrUnknownZone, ErrInvalidHolidayRule, ErrNoWorkingTime, ErrOutOfRange, ErrInternal,
	} {
		_, err := decode(fmt.Sprintf(`{"error":%q}`, string(want)))
		wantError(t, string(want), err, want)
		var code Error
		if !errors.As(err, &code) || code != want {
			t.Errorf("%s: errors.As gave %q", want, code)
		}
	}
	_, err := decode("")
	wantError(t, "null result", err, ErrInternal)
}

func TestABIVersion(t *testing.T) {
	if err := checkABI(1); err != nil {
		t.Error(err)
	}
	if err := checkABI(2); err == nil || !strings.Contains(err.Error(), "version 2; expected 1") {
		t.Errorf("got %v", err)
	}
}

func TestParseErrors(t *testing.T) {
	for _, test := range []struct {
		name, document string
		want           error
	}{
		{"empty", "", ErrInvalidJSON},
		{"malformed", "{", ErrInvalidJSON},
		{"spec 2", strings.Replace(office, `"spec":1`, `"spec":2`, 1), ErrUnsupportedVersion},
		{"reversed range", strings.Replace(office, `"UTC",`, `"UTC","holidays":[{"ranges":[["2026-01-02","2026-01-01"]]}],`, 1), ErrInvalidValue},
		{"zone", strings.Replace(office, "UTC", "Mars/Olympus", 1), ErrUnknownZone},
		{"no rules", `{"spec":1,"schedule":{"type":"rules","zone":"UTC"}}`, ErrNoWorkingTime},
		{"document limit", strings.Repeat(" ", 65_537), ErrLimitExceeded},
	} {
		s, err := ParseSchedule([]byte(test.document))
		wantError(t, test.name, err, test.want)
		if s != nil {
			t.Errorf("%s: got a schedule", test.name)
		}
	}
}

func TestOperationErrors(t *testing.T) {
	s := parse(t, office)
	_, err := s.Periods(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC))
	wantError(t, "period limit", err, ErrLimitExceeded)
	_, err = s.Add(time.Date(9999, 12, 30, 16, 0, 0, 0, time.UTC), 2*time.Hour)
	wantError(t, "engine range", err, ErrOutOfRange)
	for _, year := range []int{-10_000, 10_000} {
		_, err = s.IsWorking(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC))
		wantError(t, "input range", err, ErrOutOfRange)
	}
	lastFraction := time.Date(9999, 12, 30, 22, 0, 0, 500_000_000, time.UTC)
	_, err = s.IsWorking(lastFraction)
	wantError(t, "fraction of the last second", err, nil)
	_, err = s.IsWorking(lastFraction.Add(500 * time.Millisecond))
	wantError(t, "after the last instant", err, ErrOutOfRange)
	_, err = s.AddBusinessDays(Date{2026, 1, 5}, 1, "sideways")
	wantError(t, "roll", err, ErrInvalidValue)
	_, err = s.HoursOn(Date{2026, 2, 30})
	wantError(t, "date", err, ErrInvalidValue)
	for _, year := range []int{-10_000, 10_000} {
		_, err = s.IsBusinessDay(Date{year, 1, 1})
		wantError(t, "date range", err, ErrOutOfRange)
	}
	_, err = s.BusinessDateOf(monday, "25:00")
	wantError(t, "cutoff", err, ErrInvalidValue)

	combined := parse(t, `{"spec":1,"schedule":{"type":"combined","op":"union","left":`+officeRules+`,"right":`+officeRules+`}}`)
	_, err = combined.HoursOn(Date{2026, 1, 5})
	wantError(t, "combined", err, ErrUnsupportedOperation)

	_, err = ExpandHolidays([]byte(`{"years":[2026,2026],"holidays":[{"type":"fixed","month":13,"day":1}]}`))
	wantError(t, "month 13", err, ErrInvalidHolidayRule)
	_, err = ExpandHolidays(nil)
	wantError(t, "empty group", err, ErrInvalidJSON)
}

func TestBetweenDurationLimit(t *testing.T) {
	s := parse(t, `{"spec":1,"schedule":{"type":"rules","zone":"UTC","workdays":[
		{"start":"00:00","end":"00:00","days":["mon","tue","wed","thu","fri","sat","sun"]}]}}`)
	const limit = 9_223_372_036
	end := time.Unix(monday.Unix()+limit, 0)
	for _, sign := range []time.Duration{1, -1} {
		a, b := monday, end
		if sign < 0 {
			a, b = b, a
		}
		got, err := s.Between(a, b)
		if err != nil || got != sign*limit*time.Second {
			t.Errorf("longest duration: got %v, %v", got, err)
		}
	}
	_, err := s.Between(monday, end.Add(time.Second))
	wantError(t, "one second more", err, ErrOutOfRange)
	_, err = s.Between(end.Add(time.Second), monday)
	wantError(t, "one second less", err, ErrOutOfRange)

	// The fraction decides at the two ends of time.Duration.
	const longest = time.Duration(math.MaxInt64)
	last := monday.Add(longest)
	if got, err := s.Between(monday, last); err != nil || got != longest {
		t.Errorf("longest duration: got %v, %v", got, err)
	}
	_, err = s.Between(monday, last.Add(1))
	wantError(t, "one nanosecond more", err, ErrOutOfRange)
	if got, err := s.Between(last.Add(1), monday); err != nil || got != math.MinInt64 {
		t.Errorf("most negative duration: got %v, %v", got, err)
	}
	_, err = s.Between(last.Add(2), monday)
	wantError(t, "one nanosecond less", err, ErrOutOfRange)
}

func TestPrecision(t *testing.T) {
	s := parse(t, office)
	for _, d := range []time.Duration{1500 * time.Millisecond, 500 * time.Millisecond, 1} {
		end := monday.Add(d)
		if got, err := s.Between(monday, end); err != nil || got != d {
			t.Errorf("between %v: got %v, %v", d, got, err)
		}
		if got, err := s.Between(end, monday); err != nil || got != -d {
			t.Errorf("between -%v: got %v, %v", d, got, err)
		}
		if got, err := s.Add(monday, d); err != nil || !got.Equal(end) {
			t.Errorf("add %v: got %v, %v", d, got, err)
		}
		if got, err := s.Sub(end, d); err != nil || !got.Equal(monday) {
			t.Errorf("sub %v: got %v, %v", d, got, err)
		}
	}
	nanosecond := monday.Add(1)
	if got, err := s.Add(nanosecond, 0); err != nil || !got.Equal(nanosecond) {
		t.Errorf("nanosecond: got %v, %v", got, err)
	}
	status, err := s.Status(monday.In(time.FixedZone("", 3600)))
	if err != nil || !status.Open || status.OpensAt != nil || status.ClosesAt == nil ||
		!status.ClosesAt.Equal(monday.Add(8*time.Hour)) {
		t.Errorf("offset input: got %v, %v", status, err)
	}
	status, err = s.Status(monday.Add(-time.Hour))
	if err != nil || status.Open || status.ClosesAt != nil || status.OpensAt == nil || !status.OpensAt.Equal(monday) {
		t.Errorf("closed status: got %v, %v", status, err)
	}
}

func TestHolidayYearsAreARange(t *testing.T) {
	dates, err := ExpandHolidays([]byte(`{"years":[2026,2028],"holidays":[{"type":"fixed","month":1,"day":1}]}`))
	want := []Date{{2026, 1, 1}, {2027, 1, 1}, {2028, 1, 1}}
	if err != nil || !slices.Equal(dates, want) {
		t.Errorf("got %v, %v", dates, err)
	}
}

func TestNegativeYears(t *testing.T) {
	dates, err := ExpandHolidays([]byte(`{"years":[-4,-4],"holidays":[{"type":"fixed","month":2,"day":29}]}`))
	if err != nil || len(dates) != 1 || dates[0] != (Date{-4, 2, 29}) {
		t.Errorf("dates: got %v, %v", dates, err)
	}
	s := parse(t, office)
	start := time.Date(-4, 2, 29, 12, 0, 0, 5, time.UTC)
	period, err := s.NextPeriod(start)
	if err != nil || period.Start.Year() != -4 || period.Start.Before(start) {
		t.Fatalf("period: got %v, %v", period, err)
	}
	if working, err := s.IsWorking(period.Start); err != nil || !working {
		t.Errorf("round trip: got %v, %v", working, err)
	}
}

func TestDateText(t *testing.T) {
	for _, text := range []string{"2026-01-05", "0000-02-29", "-000004-02-29", "-009999-01-01"} {
		var date Date
		if err := date.UnmarshalText([]byte(text)); err != nil || date.String() != text {
			t.Errorf("%s: got %v, %v", text, date, err)
		}
	}
	for _, text := range []string{"", "-", "2026-1-5", "2026-02-30", "-000001-02-29", "-000000-01-01"} {
		var date Date
		if err := date.UnmarshalText([]byte(text)); err == nil {
			t.Errorf("%q: got %v", text, date)
		}
	}
}

func TestClose(t *testing.T) {
	s := parse(t, office)
	for range 2 {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}
	_, err := s.IsWorking(monday)
	wantError(t, "use after close", err, ErrClosed)
	_, err = new(Schedule).IsWorking(monday)
	wantError(t, "zero value", err, ErrClosed)
}

func TestCleanup(t *testing.T) {
	collected := make(chan struct{})
	func() {
		s, err := ParseSchedule([]byte(office))
		if err != nil {
			t.Fatal(err)
		}
		// Runs only if the schedule's own cleanup does not keep it reachable.
		runtime.AddCleanup(s, func(done chan struct{}) { close(done) }, collected)
	}()
	runtime.GC()
	select {
	case <-collected:
	case <-time.After(10 * time.Second):
		t.Error("an unclosed schedule was not collected")
	}
}

func TestConcurrentCalls(t *testing.T) {
	s := parse(t, office)
	want := time.Date(2026, 1, 6, 10, 0, 0, 0, time.UTC)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for range 1000 {
				if got, err := s.Add(monday, 9*time.Hour); err != nil || !got.Equal(want) {
					t.Errorf("got %v, %v", got, err)
					return
				}
			}
		})
	}
	group.Wait()
}

func TestCloseDuringCalls(t *testing.T) {
	s := parse(t, office)
	var group sync.WaitGroup
	for worker := range 8 {
		group.Go(func() {
			for i := range 1000 {
				if worker == 0 && i == 100 {
					s.Close()
				}
				working, err := s.IsWorking(monday)
				if errors.Is(err, ErrClosed) {
					return
				}
				if err != nil || !working {
					t.Errorf("got %v, %v", working, err)
					return
				}
			}
		})
	}
	group.Wait()
}
