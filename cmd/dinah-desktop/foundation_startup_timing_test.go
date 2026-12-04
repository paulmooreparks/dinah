package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStartupServiceTimingGateCapturedOnce(t *testing.T) {
	oldOverride, oldSelected := configOverride, foundationProfileSelected
	t.Cleanup(func() { configOverride = oldOverride; foundationProfileSelected = oldSelected })
	configOverride = t.TempDir()
	foundationProfileSelected = true
	t.Setenv(product.EnvPrefix+"HOME", configOverride)
	t.Setenv(product.EnvPrefix+"NATIVE_STARTUP_PROBE", "1")
	for _, flag := range []string{"", "0", "1"} {
		t.Run("flag-"+flag, func(t *testing.T) {
			t.Setenv(product.EnvPrefix+"STARTUP_SERVICE_TIMINGS", flag)
			entry := filepath.Join(t.TempDir(), "receipt.json")
			now := time.Now()
			probe, err := prepareNativeStartupProbe(entry, now, now, now)
			if err != nil {
				t.Fatal(err)
			}
			defer probe.close()
			if probe.serviceTimings != (flag == "1") {
				t.Fatal("launch gate changed")
			}
			t.Setenv(product.EnvPrefix+"STARTUP_SERVICE_TIMINGS", "changed-after-construction")
			a := &App{nativeStartup: probe}
			called := 0
			a.traceFoundationStorageWork("storageResume", func() { called++ })
			finish := a.timeFoundationService("Fixture")
			finish()
			if called != 1 {
				t.Fatal("timing gate changed service execution")
			}
			_, err = os.Stat(entry)
			if flag != "1" {
				if !os.IsNotExist(err) || len(probe.phases) != 2 {
					t.Fatal("disabled gate published service receipts or phases")
				}
			} else {
				if err != nil || probe.phases["storageResumeCompleted"] < probe.phases["storageResumeStarted"] {
					t.Fatal("enabled gate did not publish matched phases")
				}
			}
		})
	}
}
