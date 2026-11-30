// Copyright The Prometheus Authors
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
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// tempTimeCollector runs the real NewSMARTctl(...).Collect() path and
// passes through only the temperature time metrics.
type tempTimeCollector struct {
	json string
}

func (c tempTimeCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- metricDeviceWarningTemperature
	ch <- metricDeviceCriticalTemperature
}

func (c tempTimeCollector) Collect(out chan<- prometheus.Metric) {
	in := make(chan prometheus.Metric)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for m := range in {
			d := m.Desc()
			if d == metricDeviceWarningTemperature || d == metricDeviceCriticalTemperature {
				out <- m
			}
		}
	}()
	smart := NewSMARTctl(slog.New(slog.DiscardHandler), parseJSON(c.json), in, Device{Name: "/dev/x", Label: "x"})
	smart.Collect()
	close(in)
	<-done
}

const (
	warningHelp  = "# HELP smartctl_device_warning_temperature_seconds_total Cumulative time the device composite temperature has been at or above its warning threshold, as reported by the device in whole minutes\n# TYPE smartctl_device_warning_temperature_seconds_total counter\n"
	criticalHelp = "# HELP smartctl_device_critical_temperature_seconds_total Cumulative time the device composite temperature has been at or above its critical threshold, as reported by the device in whole minutes\n# TYPE smartctl_device_critical_temperature_seconds_total counter\n"
)

func TestNvmeTemperatureTimes(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	synthetic := func(devType, protocol string) string {
		return `{"device":{"type":"` + devType + `","protocol":"` + protocol + `"},` +
			`"nvme_smart_health_information_log":{"warning_temp_time":12,"critical_comp_time":3}}`
	}

	tests := []struct {
		name     string
		json     string
		expected string
	}{
		{
			name: "existing nvme fixture with fields",
			json: read("nvme-null-INTEL_SSDPF2KX038T1-nvme5.json"),
			expected: criticalHelp + "smartctl_device_critical_temperature_seconds_total{device=\"x\"} 0\n" +
				warningHelp + "smartctl_device_warning_temperature_seconds_total{device=\"x\"} 0\n",
		},
		{
			name:     "existing nvme fixture without fields",
			json:     read("nvme-null-INTEL_SSDPEDMD016T4-nvme0.json"),
			expected: "",
		},
		{
			name: "nvme minutes converted to seconds, fields not swapped",
			json: synthetic("nvme", "NVMe"),
			expected: criticalHelp + "smartctl_device_critical_temperature_seconds_total{device=\"x\"} 180\n" +
				warningHelp + "smartctl_device_warning_temperature_seconds_total{device=\"x\"} 720\n",
		},
		{
			name:     "non-nvme device with nvme log is skipped",
			json:     synthetic("sat", "ATA"),
			expected: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := tempTimeCollector{json: test.json}
			if err := testutil.CollectAndCompare(c, strings.NewReader(test.expected)); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestNvmeTemperatureTimeDescribed(t *testing.T) {
	ch := make(chan *prometheus.Desc)
	go func() {
		(&SMARTctlManagerCollector{}).Describe(ch)
		close(ch)
	}()

	sent := map[*prometheus.Desc]bool{}
	for d := range ch {
		sent[d] = true
	}
	for name, d := range map[string]*prometheus.Desc{
		"warning":  metricDeviceWarningTemperature,
		"critical": metricDeviceCriticalTemperature,
	} {
		if !sent[d] {
			t.Errorf("%s temperature descriptor is not sent by Describe()", name)
		}
	}
}
