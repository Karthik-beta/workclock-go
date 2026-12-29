// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

package workclock

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The engine's first and last instants, -009999-01-02T01:59:59Z and 9999-12-30T22:00:00Z.
const (
	firstSecond = -377705023201
	lastSecond  = 253402207200
)

// Date is a day in the proleptic Gregorian calendar, without a time zone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// String formats the date as YYYY-MM-DD, or -YYYYYY-MM-DD for negative years.
func (d Date) String() string {
	return fmt.Sprintf("%s-%02d-%02d", formatYear(d.Year), int(d.Month), d.Day)
}

// MarshalText formats the date like String.
func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText reads the format that String writes.
func (d *Date) UnmarshalText(text []byte) error {
	t, err := parseTime(time.DateOnly, string(text))
	if err != nil {
		return err
	}
	date := Date{t.Year(), t.Month(), t.Day()}
	if date.String() != string(text) {
		return fmt.Errorf("workclock: invalid date %q", text)
	}
	*d = date
	return nil
}

// instant reads the library's instants, whose negative years package time cannot parse.
type instant time.Time

func (i *instant) UnmarshalText(text []byte) error {
	t, err := parseTime(time.RFC3339, string(text))
	*i = instant(t)
	return err
}

type span [2]instant

func (s span) period() Period {
	return Period{Start: time.Time(s[0]), End: time.Time(s[1])}
}

func periods(spans []span) []Period {
	var result []Period
	for _, s := range spans {
		result = append(result, s.period())
	}
	return result
}

type reply struct {
	Error       Error
	Seconds     int64
	Nanoseconds int64
	Instant     instant
	Working     bool
	Status      struct {
		IsOpen bool `json:"is_open"`
		Change *instant
	}
	Period      span
	Periods     []span
	Change      *instant
	BusinessDay bool `json:"business_day"`
	Count       int
	Date        Date
	Dates       []Date
}

// decode reads a result. The text is empty if the library returned a null pointer.
func decode(text string) (reply, error) {
	var r reply
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		return reply{}, fmt.Errorf("%w: %v", ErrInternal, err)
	}
	if r.Error != "" {
		return reply{}, r.Error
	}
	return r, nil
}

func formatInstant(t time.Time) (string, error) {
	t = t.UTC()
	if t.Unix() < firstSecond || t.Unix() > lastSecond {
		return "", fmt.Errorf("%w: %v is not a supported instant", ErrOutOfRange, t)
	}
	return formatYear(t.Year()) + t.Format("-01-02T15:04:05.999999999Z"), nil
}

func formatYear(year int) string {
	if year < 0 {
		return fmt.Sprintf("%07d", year)
	}
	return fmt.Sprintf("%04d", year)
}

func parseTime(layout, text string) (time.Time, error) {
	if !strings.HasPrefix(text, "-") || len(text) < 7 {
		return time.Parse(layout, text)
	}
	year, err := strconv.Atoi(text[:7])
	if err != nil {
		return time.Time{}, err
	}
	// 2000 is a leap year, so every month and day parses.
	t, err := time.Parse(layout, "2000"+text[7:])
	return t.AddDate(year-2000, 0, 0), err
}
