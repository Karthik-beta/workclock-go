// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

package workclock_test

import (
	"fmt"
	"log"
	"time"

	workclock "github.com/Karthik-beta/workclock-go"
)

func Example() {
	schedule, err := workclock.ParseSchedule([]byte(`{"spec":1,"schedule":{"type":"rules","zone":"Europe/London",
		"workdays":[{"start":"09:00","end":"17:00","days":["mon","tue","wed","thu","fri"]}]}}`))
	if err != nil {
		log.Fatal(err)
	}
	defer schedule.Close()

	friday := time.Date(2026, 1, 9, 16, 0, 0, 0, time.UTC)
	due, err := schedule.Add(friday, 4*time.Hour)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(due)
	// Output: 2026-01-12 12:00:00 +0000 UTC
}
