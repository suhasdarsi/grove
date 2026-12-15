package main

import (
	"os"
	"strings"
	"sync"
	"time"
)

// Go reads the system's time zone once, at launch: after travel, or a
// change in System Settings, time.Local is still the old zone, and Today
// would switch over at the old zone's midnight until a restart. localNow
// is the time in the system's zone as it is now, read again from
// /etc/localtime's link at most every 30 seconds. With TZ set, or no such
// link (some Linux systems), it is time.Now.

// zoneLink reads where the system's zone file points (tests replace it).
var zoneLink = func() (string, error) { return os.Readlink("/etc/localtime") }

var zone struct {
	mu      sync.Mutex
	checked time.Time
	link    string
	loc     *time.Location
}

func localNow() time.Time {
	now := time.Now()
	if _, set := os.LookupEnv("TZ"); set { // TZ="" is UTC, as Go reads it
		return now
	}
	zone.mu.Lock()
	defer zone.mu.Unlock()
	if zone.checked.IsZero() || now.Sub(zone.checked) > 30*time.Second || now.Before(zone.checked) {
		zone.checked = now
		if link, err := zoneLink(); err == nil && link != zone.link {
			if _, name, ok := strings.Cut(link, "zoneinfo/"); ok {
				if loc, err := time.LoadLocation(name); err == nil {
					zone.link, zone.loc = link, loc
				}
			}
		}
	}
	if zone.loc == nil {
		return now
	}
	return now.In(zone.loc)
}
