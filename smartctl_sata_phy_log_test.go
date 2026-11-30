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
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

const sataPhyMetric = "smartctl_device_sata_phy_events_total"

const sataPhyHeader = `
# HELP smartctl_device_sata_phy_events_total SATA Phy Event Counters of an ATA device, by counter id, read with --smartctl.sata-phy-log. A device counter stops at its maximum value instead of wrapping around.
# TYPE smartctl_device_sata_phy_events_total counter
`

// sataPhyCollector runs the real SMARTctl.Collect(), so the protocol gate is
// part of what is tested. Tests only look at sataPhyMetric.
type sataPhyCollector struct {
	json string
	dev  Device
}

func (c sataPhyCollector) Describe(_ chan<- *prometheus.Desc) {}

func (c sataPhyCollector) Collect(ch chan<- prometheus.Metric) {
	smart := NewSMARTctl(slog.New(slog.DiscardHandler), parseJSON(c.json), ch, c.dev)
	smart.Collect()
}

func sataPhyJSON(protocol, devType string, rows ...string) string {
	return fmt.Sprintf(`{"device":{"protocol":%q,"type":%q},"model_name":"TEST","sata_phy_event_counters":{"reset":false,"table":[%s]}}`,
		protocol, devType, strings.Join(rows, ","))
}

func sataPhyRow(id int, name string, value int, overflow bool) string {
	return fmt.Sprintf(`{"id":%d,"name":%q,"overflow":%t,"size":4,"value":%d}`, id, name, overflow, value)
}

func sataPhyLine(device string, id int, event string, value int) string {
	return fmt.Sprintf("%s{device=%q,event=%q,id=\"%d\"} %d\n", sataPhyMetric, device, event, id, value)
}

func TestSataPhyEventsFixture(t *testing.T) {
	b, err := os.ReadFile("testdata/sat-Toshiba_3.5_MG03ACAxxxY_Enterprise_HDD-TOSHIBA_MG03ACA100-sdc.json")
	if err != nil {
		t.Fatal(err)
	}
	want := sataPhyHeader +
		sataPhyLine("sdc", 1, "Command failed due to ICRC error", 0) +
		sataPhyLine("sdc", 8, "Device-to-host non-data FIS retries", 0) +
		sataPhyLine("sdc", 10, "Device-to-host register FISes sent due to a COMRESET", 5) +
		sataPhyLine("sdc", 11, "CRC errors within host-to-device FIS", 0) +
		sataPhyLine("sdc", 13, "Non-CRC errors within host-to-device FIS", 0)
	c := sataPhyCollector{json: string(b), dev: Device{Name: "/dev/sdc", Type: "sat", Label: "sdc"}}
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), sataPhyMetric); err != nil {
		t.Error(err)
	}
}

// smartctl labels every vendor specific counter "Vendor specific" and every
// unlisted one "Unknown", so names are not unique. Series must stay unique
// (the registry rejects duplicates and fails the whole scrape), the first
// entry of a repeated id wins, and overflowed counters are still exported.
func TestSataPhyEventsDuplicateNames(t *testing.T) {
	c := sataPhyCollector{
		json: sataPhyJSON("ATA", "sat",
			sataPhyRow(1, "Command failed due to ICRC error", 7, false),
			sataPhyRow(0x8001, "Vendor specific", 21, false),
			sataPhyRow(0x8002, "Vendor specific", 22, false),
			sataPhyRow(0x0123, "Unknown", 31, false),
			sataPhyRow(0x0124, "Unknown", 65535, true),
			sataPhyRow(0x8002, "Vendor specific", 99, false),
		),
		dev: Device{Name: "/dev/sdb", Type: "sat", Label: "sdb"},
	}
	want := sataPhyHeader +
		sataPhyLine("sdb", 1, "Command failed due to ICRC error", 7) +
		sataPhyLine("sdb", 0x8001, "Vendor specific", 21) +
		sataPhyLine("sdb", 0x8002, "Vendor specific", 22) +
		sataPhyLine("sdb", 0x0123, "Unknown", 31) +
		sataPhyLine("sdb", 0x0124, "Unknown", 65535)
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), sataPhyMetric); err != nil {
		t.Error(err)
	}
}

func TestSataPhyEventsGate(t *testing.T) {
	row := sataPhyRow(10, "Device-to-host register FISes sent due to a COMRESET", 3, false)
	tests := []struct {
		name     string
		json     string
		wantRows int
	}{
		{"ata", sataPhyJSON("ATA", "sat", row), 1},
		{"ata behind megaraid", sataPhyJSON("ATA", "sat+megaraid,1", row), 1},
		{"scsi", sataPhyJSON("SCSI", "scsi", row), 0},
		{"nvme", sataPhyJSON("NVMe", "nvme", row), 0},
		{"ata without the log", `{"device":{"protocol":"ATA","type":"sat"},"model_name":"TEST"}`, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := sataPhyCollector{json: tc.json, dev: Device{Name: "/dev/sdx", Type: "auto", Label: "sdx"}}
			if got := testutil.CollectAndCount(c, sataPhyMetric); got != tc.wantRows {
				t.Errorf("got %d %s series, want %d", got, sataPhyMetric, tc.wantRows)
			}
		})
	}
}

func TestSataPhyEventsDescribed(t *testing.T) {
	ch := make(chan *prometheus.Desc, 128)
	(&SMARTctlManagerCollector{}).Describe(ch)
	close(ch)
	for d := range ch {
		if d == metricDeviceSataPhyEvents {
			return
		}
	}
	t.Error("metricDeviceSataPhyEvents is not sent by SMARTctlManagerCollector.Describe")
}

// fakeSmartctlArgs runs readSMARTctl against a stand-in smartctl that records
// its arguments, and returns them.
func fakeSmartctlArgs(t *testing.T, sataPhyLog bool) []string {
	t.Helper()
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	script := filepath.Join(dir, "smartctl")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + argsFile + "'\necho '{\"smartctl\":{\"exit_status\":0}}'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	oldPath, oldFlag := *smartctlPath, *smartctlSataPhyLog
	t.Cleanup(func() { *smartctlPath, *smartctlSataPhyLog = oldPath, oldFlag })
	*smartctlPath, *smartctlSataPhyLog = script, sataPhyLog

	var wg sync.WaitGroup
	wg.Add(1)
	readSMARTctl(slog.New(slog.DiscardHandler), Device{Name: "/dev/x", Type: "auto", Label: "x"}, &wg)
	wg.Wait()

	out, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

func TestSataPhyLogArgument(t *testing.T) {
	args := fakeSmartctlArgs(t, true)
	log, dev := slices.Index(args, "--log=sataphy"), slices.Index(args, "--device=auto")
	if log < 0 {
		t.Fatalf("--log=sataphy missing from %v", args)
	}
	if dev < 0 || log > dev {
		t.Errorf("--log=sataphy must come before --device=auto: %v", args)
	}
	if args[len(args)-1] != "/dev/x" {
		t.Errorf("device name must be last: %v", args)
	}

	args = fakeSmartctlArgs(t, false)
	if slices.Contains(args, "--log=sataphy") {
		t.Errorf("--log=sataphy must be absent by default: %v", args)
	}
	if !slices.Contains(args, "--log=error") {
		t.Errorf("existing --log=error lost: %v", args)
	}
}
