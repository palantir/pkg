// Copyright (c) 2016 Palantir Technologies. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package flag

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestDurationDefaultReportsFlagName(t *testing.T) {
	tests := []struct {
		name string
		flag DurationFlag
	}{
		{"empty default", DurationFlag{Name: "timeout"}},
		{"invalid default", DurationFlag{Name: "timeout", Value: "invalid"}},
		{"invalid environment", DurationFlag{Name: "timeout", Value: "1s", EnvVar: "DURATION_FLAG_TEST"}},
	}
	t.Setenv("DURATION_FLAG_TEST", "not-a-duration")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				got := recover()
				if got == nil || !strings.Contains(fmt.Sprint(got), `duration flag "timeout"`) {
					t.Errorf("panic = %v, want flag name in diagnostic", got)
				}
			}()
			tt.flag.Default()
		})
	}
}

func TestDurationDefaultValid(t *testing.T) {
	t.Setenv("DURATION_FLAG_TEST", "2m")
	tests := []struct {
		flag DurationFlag
		want time.Duration
	}{
		{DurationFlag{Name: "timeout", Value: "3"}, 3 * time.Second},
		{DurationFlag{Name: "timeout", Value: "1s", EnvVar: "DURATION_FLAG_TEST"}, 2 * time.Minute},
	}
	for _, tt := range tests {
		if got := tt.flag.Default(); got != tt.want {
			t.Errorf("Default() = %v, want %v", got, tt.want)
		}
	}
}
