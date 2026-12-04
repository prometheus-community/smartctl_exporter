// Copyright 2024 The Prometheus Authors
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
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestBuildDeviceLabel(t *testing.T) {
	tests := []struct {
		deviceName    string
		deviceType    string
		expectedLabel string
	}{
		{"/dev/bus/0", "megaraid,1", "bus_0_megaraid_1"},
		{"/dev/sda", "auto", "sda"},
		{"/dev/disk/by-id/ata-CT500MX500SSD1_ABCDEFGHIJ", "auto", "ata-CT500MX500SSD1_ABCDEFGHIJ"},
		// Some cases extracted from smartctl docs. Are these the prettiest?
		// Probably not. Are they unique enough. Definitely.
		{"/dev/sg1", "cciss,1", "sg1_cciss_1"},
		{"/dev/bsg/sssraid0", "sssraid,0,1", "bsg_sssraid0_sssraid_0_1"},
		{"/dev/cciss/c0d0", "cciss,0", "cciss_c0d0_cciss_0"},
		{"/dev/sdb", "aacraid,1,0,4", "sdb_aacraid_1_0_4"},
		{"/dev/twl0", "3ware,1", "twl0_3ware_1"},
	}

	for _, test := range tests {
		result := buildDeviceLabel(test.deviceName, test.deviceType)
		if result != test.expectedLabel {
			t.Errorf("deviceName=%v deviceType=%v expected=%v result=%v", test.deviceName, test.deviceType, test.expectedLabel, result)
		}
	}
}

// minerCollector adapts a single SMARTctl mine function to prometheus.Collector.
type minerCollector struct {
	json  string
	descs []*prometheus.Desc
	mine  func(*SMARTctl)
}

func (c minerCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range c.descs {
		ch <- d
	}
}

func (c minerCollector) Collect(ch chan<- prometheus.Metric) {
	smart := SMARTctl{
		ch:     ch,
		json:   parseJSON(c.json),
		logger: slog.New(slog.DiscardHandler),
		device: SMARTDevice{device: "sdj", interfaceType: "scsi"},
	}
	c.mine(&smart)
}

var scsiBackgroundScanDescs = []*prometheus.Desc{
	metricSCSIBackgroundScanStatus,
	metricSCSIBackgroundScansTotal,
	metricSCSIBackgroundScanResults,
	metricSCSIBackgroundScanLatestResultPowerOnSeconds,
}

func TestMineSCSIBackgroundScan(t *testing.T) {
	data, err := os.ReadFile("testdata/scsi-null-SEAGATE_ST8000NM014A-sdj.json")
	if err != nil {
		t.Fatal(err)
	}
	c := minerCollector{
		json:  string(data),
		descs: scsiBackgroundScanDescs,
		mine:  (*SMARTctl).mineSCSIBackgroundScan,
	}

	// The log holds 13 standard results (sense key 0x1 = recovered error,
	// 0x3 = medium error; reassign status 1 = require write or reassign blocks,
	// 5 = recovered via rewrite in place) and 10 results with non-standard
	// parameter codes (49152-49161), which are not counted.
	expected := `
# HELP smartctl_scsi_background_scan_latest_result_power_on_seconds Accumulated power-on time when the most recent SCSI background scan result with this sense key and reassign status was logged, among the entries smartctl reads
# TYPE smartctl_scsi_background_scan_latest_result_power_on_seconds gauge
smartctl_scsi_background_scan_latest_result_power_on_seconds{device="sdj",reassign_status="1",sense_key="0x3"} 1.0031802e+08
smartctl_scsi_background_scan_latest_result_power_on_seconds{device="sdj",reassign_status="5",sense_key="0x1"} 9.999282e+07
smartctl_scsi_background_scan_latest_result_power_on_seconds{device="sdj",reassign_status="5",sense_key="0x3"} 1.0007994e+08
# HELP smartctl_scsi_background_scan_results Number of entries currently held in the SCSI background scan results log, by sense key, additional sense code (asc), qualifier (ascq), and reassign status. smartctl reads at most about 670 of the up to 2048 entries a device can hold
# TYPE smartctl_scsi_background_scan_results gauge
smartctl_scsi_background_scan_results{asc="0x11",ascq="0x00",device="sdj",reassign_status="1",sense_key="0x3"} 2
smartctl_scsi_background_scan_results{asc="0x11",ascq="0x00",device="sdj",reassign_status="5",sense_key="0x3"} 4
smartctl_scsi_background_scan_results{asc="0x18",ascq="0x04",device="sdj",reassign_status="5",sense_key="0x1"} 3
smartctl_scsi_background_scan_results{asc="0x18",ascq="0x08",device="sdj",reassign_status="5",sense_key="0x1"} 4
# HELP smartctl_scsi_background_scan_status SCSI background medium scan status code, as decoded by smartctl -l background (SBC-3 background scan status log parameter)
# TYPE smartctl_scsi_background_scan_status gauge
smartctl_scsi_background_scan_status{device="sdj"} 8
# HELP smartctl_scsi_background_scans_total Number of SCSI background scans performed (a 16-bit device counter)
# TYPE smartctl_scsi_background_scans_total counter
smartctl_scsi_background_scans_total{device="sdj"} 35
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(expected)); err != nil {
		t.Error(err)
	}
}

func TestMineSCSIBackgroundScanEdgeCases(t *testing.T) {
	const resultsHelp = `# HELP smartctl_scsi_background_scan_results Number of entries currently held in the SCSI background scan results log, by sense key, additional sense code (asc), qualifier (ascq), and reassign status. smartctl reads at most about 670 of the up to 2048 entries a device can hold
# TYPE smartctl_scsi_background_scan_results gauge
`
	const latestHelp = `# HELP smartctl_scsi_background_scan_latest_result_power_on_seconds Accumulated power-on time when the most recent SCSI background scan result with this sense key and reassign status was logged, among the entries smartctl reads
# TYPE smartctl_scsi_background_scan_latest_result_power_on_seconds gauge
`
	entry := func(code, minutes int) string {
		return fmt.Sprintf(`"result_%d": {"parameter_code": %d, "accumulated_power_on": {"minutes": %d}, "lba": 1, "sense_key": {"value": 3}, "asc": 17, "ascq": 0, "reassign_status": {"value": 1}}`, code, code, minutes)
	}
	tests := []struct {
		name     string
		json     string
		expected string
	}{
		{
			name:     "no background scan log",
			json:     `{}`,
			expected: "",
		},
		{
			name:     "status only, no results",
			json:     `{"scsi_background_scan": {"status": {"value": 0, "number_scans_performed": 2}}}`,
			expected: "# HELP smartctl_scsi_background_scan_status SCSI background medium scan status code, as decoded by smartctl -l background (SBC-3 background scan status log parameter)\n# TYPE smartctl_scsi_background_scan_status gauge\nsmartctl_scsi_background_scan_status{device=\"sdj\"} 0\n# HELP smartctl_scsi_background_scans_total Number of SCSI background scans performed (a 16-bit device counter)\n# TYPE smartctl_scsi_background_scans_total counter\nsmartctl_scsi_background_scans_total{device=\"sdj\"} 2\n",
		},
		{
			name: "parameter code range boundaries",
			json: "{\"scsi_background_scan\": {" + strings.Join([]string{
				entry(0x0001, 10), entry(0x0800, 20), entry(0x0801, 30), entry(0x8000, 40), entry(0xc000, 50),
			}, ", ") + "}}",
			expected: resultsHelp + `smartctl_scsi_background_scan_results{asc="0x11",ascq="0x00",device="sdj",reassign_status="1",sense_key="0x3"} 2
` + latestHelp + `smartctl_scsi_background_scan_latest_result_power_on_seconds{device="sdj",reassign_status="1",sense_key="0x3"} 1200
`,
		},
		{
			name:     "short entry without sense data is skipped",
			json:     `{"scsi_background_scan": {"result_1": {"parameter_code": 1}}}`,
			expected: "",
		},
		{
			name: "entry logged at zero power-on minutes",
			json: "{\"scsi_background_scan\": {" + entry(1, 0) + "}}",
			expected: resultsHelp + `smartctl_scsi_background_scan_results{asc="0x11",ascq="0x00",device="sdj",reassign_status="1",sense_key="0x3"} 1
` + latestHelp + `smartctl_scsi_background_scan_latest_result_power_on_seconds{device="sdj",reassign_status="1",sense_key="0x3"} 0
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := minerCollector{
				json:  tc.json,
				descs: scsiBackgroundScanDescs,
				mine:  (*SMARTctl).mineSCSIBackgroundScan,
			}
			if err := testutil.CollectAndCompare(c, strings.NewReader(tc.expected)); err != nil {
				t.Error(err)
			}
			if tc.expected == "" {
				if n := testutil.CollectAndCount(c); n != 0 {
					t.Errorf("expected no metrics, got %d", n)
				}
			}
		})
	}
}

func TestDescribeIncludesSCSIBackgroundScan(t *testing.T) {
	ch := make(chan *prometheus.Desc)
	go func() {
		(&SMARTctlManagerCollector{}).Describe(ch)
		close(ch)
	}()
	described := make(map[*prometheus.Desc]bool)
	for d := range ch {
		described[d] = true
	}
	for _, d := range scsiBackgroundScanDescs {
		if !described[d] {
			t.Errorf("Describe() does not send %v", d)
		}
	}
}
