// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

// Package workclock does business-time arithmetic over working hours, breaks,
// holidays and time zones, through the workclock C ABI.
package workclock

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"time"
	"unsafe"
)

const abiVersion = 1

// Error is a C ABI error code. Compare it with errors.Is, or get the code of
// any workclock failure with errors.As.
type Error string

func (e Error) Error() string { return "workclock: " + string(e) }

// The error codes of the C ABI.
const (
	ErrInvalidArgument      Error = "invalid_argument"
	ErrInvalidJSON          Error = "invalid_json"
	ErrUnsupportedVersion   Error = "unsupported_version"
	ErrInvalidValue         Error = "invalid_value"
	ErrLimitExceeded        Error = "limit_exceeded"
	ErrUnsupportedOperation Error = "unsupported_operation"
	ErrUnknownZone          Error = "unknown_zone"
	ErrInvalidHolidayRule   Error = "invalid_holiday_rule"
	ErrNoWorkingTime        Error = "no_working_time"
	ErrOutOfRange           Error = "out_of_range"
	ErrInternal             Error = "internal_error"
)

// ErrClosed is returned by every operation on a closed Schedule.
var ErrClosed = errors.New("workclock: schedule is closed")

// Roll says how AddBusinessDays adjusts a date that is not a business day.
type Roll string

// The roll conventions.
const (
	Following         Roll = "following"
	Preceding         Roll = "preceding"
	ModifiedFollowing Roll = "modified_following"
	ModifiedPreceding Roll = "modified_preceding"
)

// Period is a stretch of working time from Start up to, not including, End.
type Period struct {
	Start, End time.Time
}

// Status says whether a schedule is open and when that next changes. A time that
// does not apply, or a change that never comes, is nil.
type Status struct {
	Open     bool
	ClosesAt *time.Time
	OpensAt  *time.Time
}

// Schedule is an immutable schedule, safe for concurrent use. Create one with
// ParseSchedule. Returned times are in UTC. Operations on a Date, and
// BusinessDateOf, need a rule schedule. A call that needs more work than the C
// library does in one returns ErrLimitExceeded.
type Schedule struct {
	mu      sync.RWMutex
	handle  unsafe.Pointer // nil once closed
	cleanup runtime.Cleanup
}

// ParseSchedule builds a schedule from a schedule-v1 JSON document.
func ParseSchedule(document []byte) (*Schedule, error) {
	if err := ready(); err != nil {
		return nil, err
	}
	if len(document) == 0 {
		return nil, ErrInvalidJSON
	}
	handle, text := newSchedule(document)
	if _, err := decode(text); err != nil {
		return nil, err
	}
	s := &Schedule{handle: handle}
	s.cleanup = runtime.AddCleanup(s, freeSchedule, handle)
	return s, nil
}

// Close waits for running calls and frees the schedule. Later calls return
// ErrClosed. Close always returns nil and may be called more than once. A
// schedule that is never closed is freed after it becomes unreachable.
func (s *Schedule) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle != nil {
		s.cleanup.Stop()
		freeSchedule(s.handle)
		s.handle = nil
	}
	return nil
}

// Between returns the working time from a to b, exact to the nanosecond. It is
// negative if b is before a. A result that does not fit in a
// time.Duration, about 292 years, returns ErrOutOfRange.
func (s *Schedule) Between(a, b time.Time) (time.Duration, error) {
	r, err := s.call("between", map[string]any{"a": a, "b": b})
	if err != nil {
		return 0, err
	}
	const limit = int64(math.MaxInt64 / time.Second)
	d := time.Duration(r.Seconds)*time.Second + time.Duration(r.Nanoseconds)
	// Adding the nanoseconds to the last whole second can still wrap around.
	if r.Seconds > limit || r.Seconds < -limit || d/time.Second != time.Duration(r.Seconds) {
		return 0, fmt.Errorf("%w: %d seconds do not fit in a time.Duration", ErrOutOfRange, r.Seconds)
	}
	return d, nil
}

// Add moves t forward by d of working time.
func (s *Schedule) Add(t time.Time, d time.Duration) (time.Time, error) {
	return s.shift("add", t, d)
}

// Sub moves t back by d of working time.
func (s *Schedule) Sub(t time.Time, d time.Duration) (time.Time, error) {
	return s.shift("sub", t, d)
}

// IsWorking reports whether t is in working time.
func (s *Schedule) IsWorking(t time.Time) (bool, error) {
	r, err := s.call("is_working", map[string]any{"t": t})
	return r.Working, err
}

// Status reports whether the schedule is open at t and when that next changes.
func (s *Schedule) Status(t time.Time) (Status, error) {
	r, err := s.call("status", map[string]any{"t": t})
	status, change := Status{Open: r.Status.IsOpen}, (*time.Time)(r.Status.Change)
	if status.Open {
		status.ClosesAt = change
	} else {
		status.OpensAt = change
	}
	return status, err
}

// NextPeriod returns the working period that contains t, starting at t, or else
// the first one after it.
func (s *Schedule) NextPeriod(t time.Time) (Period, error) {
	r, err := s.call("next_period", map[string]any{"t": t})
	return r.Period.period(), err
}

// PreviousPeriod returns the working period that contains the instant just before
// t, ending at t, or else the last one before it.
func (s *Schedule) PreviousPeriod(t time.Time) (Period, error) {
	r, err := s.call("previous_period", map[string]any{"t": t})
	return r.Period.period(), err
}

// NextChange returns the first opening or closing after t, or nil if there is none.
func (s *Schedule) NextChange(t time.Time) (*time.Time, error) {
	r, err := s.call("next_change", map[string]any{"t": t})
	return (*time.Time)(r.Change), err
}

// PreviousChange returns the last opening or closing at or before t, or nil if
// there is none.
func (s *Schedule) PreviousChange(t time.Time) (*time.Time, error) {
	r, err := s.call("previous_change", map[string]any{"t": t})
	return (*time.Time)(r.Change), err
}

// Periods returns the working periods from a to b. More than 8,192 of them
// return ErrLimitExceeded.
func (s *Schedule) Periods(a, b time.Time) ([]Period, error) {
	r, err := s.call("periods", map[string]any{"a": a, "b": b})
	return periods(r.Periods), err
}

// HoursOn returns the working time of the shifts that start on date. It can run
// past midnight.
func (s *Schedule) HoursOn(date Date) ([]Period, error) {
	r, err := s.call("hours_on", map[string]any{"date": date})
	return periods(r.Periods), err
}

// IsBusinessDay reports whether date is a business day.
func (s *Schedule) IsBusinessDay(date Date) (bool, error) {
	r, err := s.call("is_business_day", map[string]any{"date": date})
	return r.BusinessDay, err
}

// BusinessDays counts the business days from a up to, not including, b. The
// count is negative if b is before a.
func (s *Schedule) BusinessDays(a, b Date) (int, error) {
	r, err := s.call("business_days", map[string]any{"a": a, "b": b})
	return r.Count, err
}

// AddBusinessDays moves date by n business days. If n is 0, roll says which
// business day a date that is not one becomes.
func (s *Schedule) AddBusinessDays(date Date, n int, roll Roll) (Date, error) {
	switch roll {
	case Following, Preceding, ModifiedFollowing, ModifiedPreceding:
	default:
		return Date{}, fmt.Errorf("%w: unknown roll %q", ErrInvalidValue, roll)
	}
	r, err := s.call("add_business_days", map[string]any{"date": date, "n": n, "roll": roll})
	return r.Date, err
}

// BusinessDateOf returns the business day that t belongs to. The cutoff is an
// "HH:MM[:SS]" wall-clock time, or empty for none. From then on, t counts
// towards the next date.
func (s *Schedule) BusinessDateOf(t time.Time, cutoff string) (Date, error) {
	input := map[string]any{"t": t}
	if cutoff != "" {
		input["cutoff"] = cutoff
	}
	r, err := s.call("business_date_of", input)
	return r.Date, err
}

// ExpandHolidays expands a schedule-v1 recurring holiday group, a JSON object,
// into ascending dates.
//
// The group's "years" is an inclusive [first, last] range, not a list of years:
// [2026, 2030] means five years, and one year is [2026, 2026].
func ExpandHolidays(group []byte) ([]Date, error) {
	if err := ready(); err != nil {
		return nil, err
	}
	// The library rejects anything that is not exactly one group, so the text is embedded as is.
	request := slices.Concat([]byte(`{"op":"expand_holidays","input":`), group, []byte("}"))
	r, err := decode(callLibrary(nil, request))
	return r.Dates, err
}

func (s *Schedule) shift(op string, t time.Time, d time.Duration) (time.Time, error) {
	// Both parts have the sign of d, as the C ABI requires.
	r, err := s.call(op, map[string]any{"t": t, "seconds": int64(d / time.Second), "nanoseconds": int64(d % time.Second)})
	return time.Time(r.Instant), err
}

func (s *Schedule) call(op string, input map[string]any) (reply, error) {
	for name, value := range input {
		switch v := value.(type) {
		case time.Time:
			text, err := formatInstant(v)
			if err != nil {
				return reply{}, err
			}
			input[name] = text
		case Date:
			if v.Year < -9999 || v.Year > 9999 {
				return reply{}, fmt.Errorf("%w: %v is not a supported date", ErrOutOfRange, v)
			}
		}
	}
	request, err := json.Marshal(map[string]any{"op": op, "input": input})
	if err != nil {
		return reply{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.handle == nil {
		return reply{}, ErrClosed
	}
	return decode(callLibrary(s.handle, request))
}

var ready = sync.OnceValue(func() error {
	version, err := loadLibrary()
	if err != nil {
		return err
	}
	return checkABI(version)
})

func checkABI(version uint32) error {
	if version != abiVersion {
		return fmt.Errorf("workclock: the native library has ABI version %d; expected %d", version, abiVersion)
	}
	return nil
}
