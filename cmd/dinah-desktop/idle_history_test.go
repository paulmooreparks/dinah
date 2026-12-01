package main

import (
	"testing"
	"time"
)

func TestReleasedHistoryStaysReleasedAfterTitleQueries(t *testing.T) {
	a, _ := providerTestApp(t)
	s := continuationSource(t, a)
	if reason := s.ReleaseIdleHistoryReport(time.Now().Add(6 * time.Minute)); reason != "released" {
		t.Fatalf("release refused: %s", reason)
	}
	if got := a.agentTitle(s.ID(), "dinah-applet-v1:INVENTED"); got != "Create a report." {
		t.Fatalf("title=%q", got)
	}
	if !a.hasEarlierPerson(s) {
		t.Fatal("saved first-person message was missed")
	}
	if reason := s.ReleaseIdleHistoryReport(time.Now().Add(6 * time.Minute)); reason != "already_released" {
		t.Fatalf("title query made history resident: %s", reason)
	}
}
