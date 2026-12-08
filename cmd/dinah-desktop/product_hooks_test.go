package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"studio/internal/foundation"
	"studio/internal/programs"
)

// A product's check before the state folder opens stops start-up with its
// error, and the folder is not taken; a product's words for a start-up failure
// replace the general ones on the page.
func TestAProductCanStopStartUpAndSayWhy(t *testing.T) {
	defer programs.ResetHooksForTest()()
	previous, previousRoot, previousSelected := configOverride, applicationStateDir, foundationProfileSelected
	configOverride = t.TempDir()
	t.Cleanup(func() {
		configOverride = previous
		applicationStateDir = previousRoot
		foundationProfileSelected = previousSelected
	})
	if err := foundation.InitFresh(context.Background(), configOverride); err != nil {
		t.Fatal(err)
	}
	var seen programs.StateInit
	programs.RegisterBeforeStateInit(func(s programs.StateInit) error {
		seen = s
		return errors.New("an invented runtime is missing")
	})
	applicationStateDir = ""
	err := initializeStateDirectory(programs.StartWindow)
	if err == nil || err.Error() != "an invented runtime is missing" || seen.Dir != configOverride || seen.Start != programs.StartWindow || applicationStateDir != "" {
		t.Fatalf("start-up went on: %v, hook saw %+v, folder %q", err, seen, applicationStateDir)
	}

	general := startupFailurePage("Invented Could Not Start", err)
	if !strings.Contains(general, "The reason is below.") || !strings.Contains(general, "an invented runtime is missing") {
		t.Fatalf("the general page is %q", general)
	}
	programs.RegisterStartupFailureText(func(failure error) (string, bool) {
		return "Install the invented runtime.\n\nThen open the program again.", true
	})
	own := startupFailurePage("Invented Could Not Start", err)
	if !strings.Contains(own, "<p>Install the invented runtime.</p><p>Then open the program again.</p>") || strings.Contains(own, "The reason is below.") {
		t.Fatalf("the product's words were not used: %q", own)
	}
}
