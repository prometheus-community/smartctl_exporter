// Copyright 2026 The Prometheus Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"reflect"
	"testing"
)

func TestBuildDevicesFromFlag(t *testing.T) {
	tests := []struct {
		name     string
		scanned  []Device
		flags    []string
		expected []Device
	}{
		{
			name:  "no scanned devices",
			flags: []string{"/dev/sda", "/dev/bus/0;megaraid,1"},
			expected: []Device{
				{Name: "/dev/sda", Type: "auto", Label: "sda"},
				{Name: "/dev/bus/0", Type: "megaraid,1", Label: "bus_0_megaraid_1"},
			},
		},
		{
			name:    "flag device already scanned",
			scanned: []Device{{Name: "/dev/sda", Type: "auto", Label: "sda"}},
			flags:   []string{"/dev/sda"},
			expected: []Device{
				{Name: "/dev/sda", Type: "auto", Label: "sda"},
			},
		},
		{
			name: "flag device overrides scanned type",
			scanned: []Device{
				{Name: "/dev/sda", Type: "auto", Label: "sda"},
				{Name: "/dev/sdb", Type: "auto", Label: "sdb"},
			},
			flags: []string{"/dev/sda;sat", "/dev/bus/0;megaraid,1"},
			expected: []Device{
				{Name: "/dev/sda", Type: "sat", Label: "sda"},
				{Name: "/dev/sdb", Type: "auto", Label: "sdb"},
				{Name: "/dev/bus/0", Type: "megaraid,1", Label: "bus_0_megaraid_1"},
			},
		},
		{
			name:  "same device repeated in flags",
			flags: []string{"/dev/sda", "/dev/sda"},
			expected: []Device{
				{Name: "/dev/sda", Type: "auto", Label: "sda"},
			},
		},
	}

	orig := *smartctlDevices
	defer func() { *smartctlDevices = orig }()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			*smartctlDevices = tt.flags
			got := buildDevicesFromFlag(tt.scanned)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("got %+v, want %+v", got, tt.expected)
			}
		})
	}
}
