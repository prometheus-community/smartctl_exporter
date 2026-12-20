// Copyright 2022 The Prometheus Authors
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
	"testing"
)

func TestDeviceFilter(t *testing.T) {
	tests := []struct {
		ignore         string
		accept         string
		name           string
		expectedResult bool
	}{
		{"", "", "eth0", false},
		{"", "^💩0$", "💩0", false},
		{"", "^💩0$", "💩1", true},
		{"", "^💩0$", "veth0", true},
		{"^💩", "", "💩3", true},
		{"^💩", "", "veth0", false},
	}

	for _, test := range tests {
		filter := newDeviceFilter(test.ignore, test.accept)
		result := filter.ignored(test.name)

		if result != test.expectedResult {
			t.Errorf("ignorePattern=%v acceptPattern=%v ifname=%v expected=%v result=%v", test.ignore, test.accept, test.name, test.expectedResult, result)
		}
	}
}

func TestDeviceFilterPathAndLabel(t *testing.T) {
	tests := []struct {
		ignore         string
		accept         string
		deviceName     string
		deviceType     string
		expectedResult bool
	}{
		// Patterns written against the label keep working.
		{"^sda$", "", "/dev/sda", "auto", true},
		{"", "^sda$", "/dev/sda", "auto", false},
		{"", "^sda$", "/dev/sdb", "auto", true},
		// Patterns written against the device path as reported by smartctl --scan.
		{"^/dev/sda$", "", "/dev/sda", "auto", true},
		{"^/dev/sda$", "", "/dev/sdb", "auto", false},
		{"", "^/dev/sda$", "/dev/sda", "auto", false},
		{"", "^/dev/sda$", "/dev/sdb", "auto", true},
		{"^/dev/disk/by-id/ata-FOO", "", "/dev/disk/by-id/ata-FOO_123", "auto", true},
		{"^/dev/bus/0$", "", "/dev/bus/0", "megaraid,1", true},
	}

	for _, test := range tests {
		filter := newDeviceFilter(test.ignore, test.accept)
		label := buildDeviceLabel(test.deviceName, test.deviceType)
		result := filter.ignored(test.deviceName, label)

		if result != test.expectedResult {
			t.Errorf("ignorePattern=%v acceptPattern=%v name=%v label=%v expected=%v result=%v", test.ignore, test.accept, test.deviceName, label, test.expectedResult, result)
		}
	}
}
