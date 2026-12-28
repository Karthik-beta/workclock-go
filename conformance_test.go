// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

package workclock

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type record struct {
	ID       string
	Schedule json.RawMessage
	Op       string
	Input    json.RawMessage
}

// TestConformance replays every *.jsonl stream in CONFORMANCE_DIR and writes a
// transcript next to it for workclock's conformance.py to check.
func TestConformance(t *testing.T) {
	directory := os.Getenv("CONFORMANCE_DIR")
	if directory == "" {
		t.Skip("CONFORMANCE_DIR is not set")
	}
	streams, err := filepath.Glob(filepath.Join(directory, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(streams) == 0 {
		t.Fatalf("no streams in %s", directory)
	}
	for _, stream := range streams {
		t.Run(filepath.Base(stream), func(t *testing.T) { replay(t, stream, stream+".transcript") })
	}
}

func replay(t *testing.T, source, target string) {
	input, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	output, err := os.Create(target)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()

	records, transcript := json.NewDecoder(input), json.NewEncoder(output)
	cases := 0
	for ; ; cases++ {
		var r record
		if err := records.Decode(&r); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		result, err := run(r)
		if code := Error(""); errors.As(err, &code) {
			result = map[string]any{"error": string(code)}
		} else if err != nil {
			t.Fatalf("%s: %v", r.ID, err)
		}
		// encoding/json writes map keys in the lexicographic order the transcript requires.
		if err := transcript.Encode(map[string]any{"id": r.ID, "result": result}); err != nil {
			t.Fatal(err)
		}
	}
	if cases == 0 {
		t.Error("no cases")
	}
	t.Logf("replayed %d cases", cases)
}

func run(r record) (map[string]any, error) {
	if r.Op == "expand_holidays" {
		dates, err := ExpandHolidays(r.Input)
		return map[string]any{"dates": dates}, err
	}
	s, err := ParseSchedule(r.Schedule)
	if err != nil {
		return nil, err
	}
	defer s.Close()

	var in struct {
		T, A, B, Date, Cutoff string
		Seconds, Nanoseconds  int64
		N                     int
		Roll                  Roll
	}
	if len(r.Input) > 0 {
		if err := json.Unmarshal(r.Input, &in); err != nil {
			return nil, err
		}
	}
	at := func(text string) time.Time {
		t, parseErr := time.Parse(time.RFC3339, text)
		err = errors.Join(err, parseErr)
		return t
	}
	on := func(text string) (date Date) {
		err = errors.Join(err, date.UnmarshalText([]byte(text)))
		return date
	}
	result := map[string]any{}
	var opErr error
	switch r.Op {
	case "build":
		result["built"] = true
	case "between":
		var d time.Duration
		d, opErr = s.Between(at(in.A), at(in.B))
		result["seconds"] = int64(d / time.Second)
		if fraction := d % time.Second; fraction != 0 {
			result["nanoseconds"] = int64(fraction)
		}
	case "add", "sub":
		shift := s.Add
		if r.Op == "sub" {
			shift = s.Sub
		}
		var moved time.Time
		moved, opErr = shift(at(in.T), time.Duration(in.Seconds)*time.Second+time.Duration(in.Nanoseconds))
		result["instant"] = stamp(&moved)
	case "is_working":
		result["working"], opErr = s.IsWorking(at(in.T))
	case "status":
		var status Status
		status, opErr = s.Status(at(in.T))
		change := status.OpensAt
		if status.Open {
			change = status.ClosesAt
		}
		result["status"] = map[string]any{"is_open": status.Open, "change": stamp(change)}
	case "next_period", "previous_period":
		search := s.NextPeriod
		if r.Op == "previous_period" {
			search = s.PreviousPeriod
		}
		var period Period
		period, opErr = search(at(in.T))
		result["period"] = stamps([]Period{period})[0]
	case "next_change", "previous_change":
		search := s.NextChange
		if r.Op == "previous_change" {
			search = s.PreviousChange
		}
		var change *time.Time
		change, opErr = search(at(in.T))
		result["change"] = stamp(change)
	case "periods":
		var periods []Period
		periods, opErr = s.Periods(at(in.A), at(in.B))
		result["periods"] = stamps(periods)
	case "hours_on":
		var periods []Period
		periods, opErr = s.HoursOn(on(in.Date))
		result["periods"] = stamps(periods)
	case "is_business_day":
		result["business_day"], opErr = s.IsBusinessDay(on(in.Date))
	case "business_days":
		result["count"], opErr = s.BusinessDays(on(in.A), on(in.B))
	case "add_business_days":
		if in.Roll == "" {
			in.Roll = Following
		}
		result["date"], opErr = s.AddBusinessDays(on(in.Date), in.N, in.Roll)
	case "business_date_of":
		result["date"], opErr = s.BusinessDateOf(at(in.T), in.Cutoff)
	default:
		return nil, fmt.Errorf("unknown operation %q", r.Op)
	}
	// A case that the test cannot read must fail, whatever the library made of it.
	if err != nil {
		return nil, err
	}
	return result, opErr
}

func stamp(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func stamps(periods []Period) [][2]any {
	result := make([][2]any, len(periods))
	for i, p := range periods {
		result[i] = [2]any{stamp(&p.Start), stamp(&p.End)}
	}
	return result
}
