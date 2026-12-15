package main

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// With automatic checks on, Grove asks twice a day: once a few seconds
// after launch, then not again before 12 hours, and again at 12 hours.
func TestUpdatesAreCheckedTwiceADay(t *testing.T) {
	f := serveRelease(t, "0.2.0") // up to date: the checks go on
	h := openPage(t, "- x\n")
	withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.tt.Advance(6 * time.Second)
	if f.hits.Load() != 1 {
		t.Fatalf("%d checks a few seconds after launch", f.hits.Load())
	}
	h.tt.Advance(updateEvery - time.Minute)
	if f.hits.Load() != 1 {
		t.Fatal("checked again within 12 hours")
	}
	h.tt.Advance(2 * time.Minute)
	if f.hits.Load() != 2 {
		t.Fatalf("%d checks at 12 hours, want 2", f.hits.Load())
	}
}

// The last check's time is kept: a launch 12 hours after it checks, one
// 11 hours after it waits until the 12 are up.
func TestALaunchChecksOnlyAfterTwelveHours(t *testing.T) {
	for _, c := range []struct {
		ago  time.Duration
		hits int32
	}{{12 * time.Hour, 1}, {11 * time.Hour, 0}} {
		f := serveRelease(t, "0.2.0")
		h := openPage(t, "- x\n")
		withUpdates(t, h, "0.2.0")
		h.tt.Frame()
		h.a.prefs.UpdateChecked = h.a.now.Add(-c.ago) // in an earlier run
		h.tt.Advance(10 * time.Second)
		if f.hits.Load() != c.hits {
			t.Fatalf("checked %v ago: %d checks at launch, want %d", c.ago, f.hits.Load(), c.hits)
		}
		if c.hits == 0 {
			h.tt.Advance(time.Hour)
			if f.hits.Load() != 1 {
				t.Fatalf("checked 11 h ago: %d checks an hour later, want 1", f.hits.Load())
			}
		}
	}
}

// A check that cannot reach GitHub is tried again in an hour, not in 12.
func TestAFailedCheckIsRetriedInAnHour(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("GROVE_UPDATE_URL", srv.URL)
	h := openPage(t, "- x\n")
	withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.tt.Advance(6 * time.Second)
	if hits.Load() != 1 || !h.a.prefs.UpdateChecked.IsZero() {
		t.Fatalf("%d checks, last checked %v", hits.Load(), h.a.prefs.UpdateChecked)
	}
	h.tt.Advance(updateRetry - time.Minute)
	if hits.Load() != 1 {
		t.Fatal("retried within the hour")
	}
	h.tt.Advance(2 * time.Minute)
	if hits.Load() != 2 {
		t.Fatalf("%d checks an hour after a failure, want 2", hits.Load())
	}
	if h.a.notice != "" {
		t.Fatalf("a background check said %q", h.a.notice)
	}
}

// Never more than one check at a time, whatever asks.
func TestOneCheckAtATime(t *testing.T) {
	serveRelease(t, "0.2.0")
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	var queued []func()
	r.run = func(fn func()) { queued = append(queued, fn) }
	h.a.checkUpdate(false)
	h.a.checkUpdate(true)
	h.a.checkUpdate(false)
	if len(queued) != 1 {
		t.Fatalf("%d checks in flight", len(queued))
	}
	queued[0]()
	h.a.checkUpdate(true)
	if len(queued) != 2 {
		t.Fatal("no check once the first ended")
	}
}

// A last check in the future (the clock set back, a hand edit) never puts
// checks off: the launch checks.
func TestALastCheckInTheFutureDoesNotStopChecks(t *testing.T) {
	f := serveRelease(t, "0.2.0")
	h := openPage(t, "- x\n")
	withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.a.prefs.UpdateChecked = h.a.now.AddDate(1, 0, 0)
	h.tt.Advance(10 * time.Second)
	if f.hits.Load() != 1 {
		t.Fatalf("%d checks, want 1", f.hits.Load())
	}
}
