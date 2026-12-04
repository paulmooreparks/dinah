package bushost

import (
	"errors"
	"testing"
	"time"
)

func TestCapacityQueueDoesNotCountWaitingAsAConnectionAttempt(t *testing.T) {
	var scheduler Scheduler
	now := time.Now()
	scheduler.SetBackgroundLimit(1)
	scheduler.SetWindows(nil)
	scheduler.Expire(now)
	paths := map[string]string{"target": "invented folder"}
	scheduler.Consider("target", paths["target"], 7, false, false, now)
	if _, ok := scheduler.Next(paths, 1, now); ok {
		t.Fatal("occupied slot admitted target")
	}
	// A configured hold can temporarily remove the actionable wake. No
	// connection was attempted, so restoring eligibility must retry it.
	if _, ok := scheduler.Next(nil, 0, now); ok {
		t.Fatal("ineligible action was admitted")
	}
	scheduler.Consider("target", paths["target"], 7, false, false, now)
	decision, ok := scheduler.Next(paths, 0, now)
	if !ok || decision.Chat != "target" {
		t.Fatal("waiting was mistaken for a failed attempt", decision, ok)
	}
	scheduler.Complete("target", errors.New("invented connection failure"), now)
	scheduler.Consider("target", paths["target"], 7, false, false, now)
	if _, ok = scheduler.Next(paths, 0, now); ok {
		t.Fatal("failed connection automatically retried without a new action")
	}
	scheduler.Consider("target", paths["target"], 8, false, false, now)
	if _, ok = scheduler.Next(paths, 0, now); !ok {
		t.Fatal("new explicit action could not retry failed connection")
	}
}

func TestCapacityQueueCancellationCannotRetryAnOlderFailedConnection(t *testing.T) {
	var scheduler Scheduler
	now := time.Now()
	scheduler.SetBackgroundLimit(1)
	scheduler.SetWindows(nil)
	scheduler.Expire(now)
	paths := map[string]string{"target": "invented folder"}
	scheduler.Consider("target", paths["target"], 5, false, false, now)
	if _, ok := scheduler.Next(paths, 0, now); !ok {
		t.Fatal("first action not admitted")
	}
	scheduler.Complete("target", errors.New("invented failure"), now)
	scheduler.Consider("target", paths["target"], 7, false, false, now)
	if _, ok := scheduler.Next(paths, 1, now); ok {
		t.Fatal("occupied slot admitted new action")
	}
	// Cancelling message 7 leaves only already-attempted message 5 actionable.
	scheduler.Consider("target", paths["target"], 5, false, false, now)
	if _, ok := scheduler.Next(paths, 0, now); ok {
		t.Fatal("cancelled newer action retried an older failed connection")
	}
	scheduler.Consider("target", paths["target"], 8, false, false, now)
	if _, ok := scheduler.Next(paths, 0, now); !ok {
		t.Fatal("later explicit action could not retry")
	}
}

func TestCapacityQueuedWindowDoesNotRequireABackgroundSlot(t *testing.T) {
	var scheduler Scheduler
	now := time.Now()
	scheduler.SetBackgroundLimit(1)
	scheduler.SetWindows(nil)
	scheduler.Expire(now)
	paths := map[string]string{"target": "invented folder"}
	scheduler.Consider("target", paths["target"], 1, false, false, now)
	if _, ok := scheduler.Next(paths, 1, now); ok {
		t.Fatal("occupied background slot admitted target")
	}
	scheduler.SetWindows([]string{"target"})
	decision, ok := scheduler.Consider("target", paths["target"], 1, false, false, now)
	if !ok || decision.Chat != "target" || decision.Background {
		t.Fatal("window admission still needed a background slot", decision, ok)
	}
	if len(scheduler.Waiting(paths)) != 0 || scheduler.BackgroundPending() != 0 {
		t.Fatal("window left a duplicate background queue entry")
	}
}
