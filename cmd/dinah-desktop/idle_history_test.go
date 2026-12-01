package main

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestMetadataTitleDoesNotReadReleasedHistory(t *testing.T) {
	a, _ := providerTestApp(t)
	s := continuationSource(t, a)
	s.UpdateDisplay(ptr("Create a report."), nil)
	if got := s.ReleaseStartupHistoryReport(); got != "released" {
		t.Fatal(got)
	}
	// Removing the file proves that a title notification uses cached metadata.
	if err := os.Remove(transcriptPath(s.ID())); err != nil {
		t.Fatal(err)
	}
	if got := a.metadataSessionTitle(s.ID(), "dinah-applet-v1:INVENTED"); got != "Create a report." {
		t.Fatalf("cached title lost: %q", got)
	}
	if got := s.ReleaseStartupHistoryReport(); got != "already_released" {
		t.Fatal(got)
	}
}

func TestStartupHistorySweepCancellationAndJoin(t *testing.T) {
	var cancelled startupHistoryRelease
	var calls atomic.Int32
	cancelled.start(context.Background(), time.Hour, func() { calls.Add(1) })
	cancelled.stop()
	cancelled.start(context.Background(), 0, func() { calls.Add(1) })
	if calls.Load() != 0 {
		t.Fatal("cancelled startup swept")
	}
	var running startupHistoryRelease
	entered, finish := make(chan struct{}), make(chan struct{})
	running.start(context.Background(), 0, func() { calls.Add(1); close(entered); <-finish })
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("sweep did not start")
	}
	running.start(context.Background(), 0, func() { t.Error("duplicate sweep") })
	stopped := make(chan struct{})
	go func() { running.stop(); close(stopped) }()
	select {
	case <-stopped:
		t.Fatal("shutdown did not join sweep")
	default:
	}
	close(finish)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not finish")
	}
	if calls.Load() != 1 {
		t.Fatal("startup swept more than once")
	}
}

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
