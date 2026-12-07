package main

import (
	"encoding/json"
	"os"
	"testing"
)

// An awaiting record whose chats have all been handled is finished. One from a
// restart on 3 December 2026 stayed on disk with no chats, and every later
// restart refused its paused chats with "an earlier restart outcome still needs
// review", leaving them unresumed behind a card. A finished record no longer
// holds the next restart.
func TestAFinishedRestartRecordDoesNotHoldTheNextRestart(t *testing.T) {
	providerTestApp(t)
	if err := writeRestartAwaiting(pausedRecord{Run: "20261203T133939.789219900", Chats: []pausedChat{}}); err != nil {
		t.Fatal(err)
	}
	next := pausedRecord{Run: "20261206T160931.903415300"}
	entry := pausedChat{Chat: "window-paused", Title: "Paused Chat"}
	if err := keepFoundationRestartAwaiting(next, entry); err != nil {
		t.Fatalf("a finished earlier record held the next restart: %v", err)
	}
	data, err := os.ReadFile(restartAwaitingPath())
	if err != nil {
		t.Fatal(err)
	}
	var kept pausedRecord
	if json.Unmarshal(data, &kept) != nil || kept.Run != next.Run || len(kept.Chats) != 1 || kept.Chats[0].Chat != entry.Chat {
		t.Fatalf("the next restart's chat was not kept awaiting: %s", data)
	}

	// An earlier record that still has a chat awaiting its first open is not finished,
	// and is not overwritten by another restart.
	if err := writeRestartAwaiting(pausedRecord{Run: "older", Chats: []pausedChat{{Chat: "window-unresolved"}}}); err != nil {
		t.Fatal(err)
	}
	if err := keepFoundationRestartAwaiting(next, entry); err == nil {
		t.Fatal("an unresolved earlier record was overwritten")
	}
}

// The card for a paused chat that was not resumed says so plainly, with its chat
// (Paul's wording, approved 7 December 2026).
func TestTheNotResumedCardSaysWhatHappenedPlainly(t *testing.T) {
	a, _ := providerTestApp(t)
	if err := a.keepFoundationRestartRefusal("20261206T160931.903415300", pausedChat{Chat: "window-paused", Title: "Paused Chat", Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	store, err := readNotifications()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range store.Items {
		if len(n.Chats) == 1 && n.Chats[0].ID == "window-paused" {
			want := "This chat was working when " + product.Name + " restarted and was not told to carry on."
			if n.Title != "Not Resumed After Restart" || n.Body != want || n.Chats[0].Title != "Paused Chat" {
				t.Fatalf("card %q / %q, want %q / %q", n.Title, n.Body, "Not Resumed After Restart", want)
			}
			return
		}
	}
	t.Fatal("no card for the chat that was not resumed")
}
