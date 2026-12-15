package main

import (
	"os"
	"testing"
	"time"
)

// Today follows a change of the system's time zone without a restart.
func TestTheClockFollowsATimeZoneChange(t *testing.T) {
	if tz, set := os.LookupEnv("TZ"); set { // the system's zone is read only with TZ unset
		os.Unsetenv("TZ")
		t.Cleanup(func() { os.Setenv("TZ", tz) })
	}
	link := "/var/db/timezone/zoneinfo/Asia/Tokyo"
	old := zoneLink
	zoneLink = func() (string, error) { return link, nil }
	t.Cleanup(func() {
		zoneLink = old
		zone.mu.Lock()
		zone.checked, zone.link, zone.loc = time.Time{}, "", nil
		zone.mu.Unlock()
	})
	reset := func() {
		zone.mu.Lock()
		zone.checked = time.Time{}
		zone.mu.Unlock()
	}
	reset()
	if got := localNow().Location().String(); got != "Asia/Tokyo" {
		t.Fatalf("zone %s", got)
	}
	link = "/var/db/timezone/zoneinfo/America/New_York"
	reset()
	if got := localNow().Location().String(); got != "America/New_York" {
		t.Fatalf("zone %s", got)
	}
}
