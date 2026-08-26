package main

import (
	"strings"
	"testing"
	"time"
)

func TestImportHostsCSV(t *testing.T) {
	dbPath = t.TempDir() + "/test.sqlite"
	if err := sqlInit(); err != nil {
		t.Fatal(err)
	}
	defer sqlClose()

	csv := "address,name,type\n192.168.1.1,router1,router\nexample.com,ap1,ap\n192.168.1.2,router2,router\n192.168.1.1,router1,router\n10.0.0.1,bad,switch\nonly-two-fields\n"
	added, skipped, err := importHostsCSV([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if added != 3 {
		t.Errorf("added = %d, want 3", added)
	}
	if skipped != 3 {
		t.Errorf("skipped = %d, want 3", skipped)
	}

	hosts, _ := getHosts()
	if len(hosts) != 3 {
		t.Errorf("hosts in db = %d, want 3", len(hosts))
	}

	h, err := getHostByName("ap1")
	if err != nil {
		t.Fatal(err)
	}
	if h.Addr != "example.com" || h.Type != "ap" || !h.Working {
		t.Errorf("unexpected host: %+v", h)
	}

	if n, _ := delHostByName("router1"); n != 1 {
		t.Errorf("del router1 affected %d rows", n)
	}
}

func TestExportCSV(t *testing.T) {
	hosts := []Host{
		{Addr: "192.168.1.1", Name: "router1", Type: "router", Working: true},
		{Addr: "example.com", Name: "ap1", Type: "ap", Working: false},
	}
	var sb strings.Builder
	// replicate csv writing used by handlerExport
	if err := writeHostsCSV(&sb, hosts); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	if !strings.Contains(out, "address,name,type") {
		t.Errorf("missing header: %q", out)
	}
	if !strings.Contains(out, "192.168.1.1,router1,router") {
		t.Errorf("missing row: %q", out)
	}
	if !strings.Contains(out, "example.com,ap1,ap") {
		t.Errorf("missing row: %q", out)
	}
}

func TestNextReportTime(t *testing.T) {
	// nextReportTime should return 08:00 or 16:00 in the future
	n := nextReportTime()
	if n.Hour() != 8 && n.Hour() != 16 {
		t.Errorf("unexpected hour %d", n.Hour())
	}
	if !n.After(timeNow()) {
		t.Errorf("report time %v is not in the future", n)
	}
}

func timeNow() time.Time { return time.Now() }
