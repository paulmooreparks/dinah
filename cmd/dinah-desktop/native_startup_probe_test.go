package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestNativeStartupProbeRequiresExplicitIsolatedHook(t *testing.T) {
	oldOverride, oldSelected := configOverride, foundationProfileSelected
	t.Cleanup(func() { configOverride = oldOverride; foundationProfileSelected = oldSelected })
	configOverride = t.TempDir()
	foundationProfileSelected = true
	t.Setenv(product.EnvPrefix+"NATIVE_STARTUP_PROBE", "")
	now := time.Now()
	if probe, err := prepareNativeStartupProbe("", now, now, now); err != nil || probe != nil {
		t.Fatal("probe enabled by default")
	}
	t.Setenv(product.EnvPrefix+"NATIVE_STARTUP_PROBE", "1")
	if _, err := prepareNativeStartupProbe("", now, now, now); err == nil {
		t.Fatal("probe accepted missing hidden hook")
	}
	t.Setenv(product.EnvPrefix+"HOME", configOverride)
	if _, err := prepareNativeStartupProbe(filepath.Join(configOverride, "receipt.json"), now, now, now); err == nil {
		t.Fatal("probe writes receipt into selected profile")
	}
	entry := filepath.Join(t.TempDir(), "receipt.json")
	probe, err := prepareNativeStartupProbe(entry, now, now, now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(probe.close)
	probe.mark("shellListening")
	if err = probe.write(); err != nil {
		t.Fatal(err)
	}
	app := &App{nativeStartup: probe}
	if err = app.ReportNativeStartup(NativeStartupReport{}); err == nil {
		t.Fatal("probe accepted an unsettled page")
	}
	done := probe.observe("DeclaredProviders")
	done()
	report := NativeStartupReport{UIStateReady: true, LayoutSettled: true, StartScreenHidden: true, Visibility: "hidden", TimeOriginMS: float64(now.UnixMilli()), FrontendPhases: map[string]float64{"viewsSettled": 10}}
	early := report
	early.LayoutSettled, early.ShellDirectoryReady = false, true
	if err = app.ReportNativeStartup(early); err == nil {
		t.Fatal("shell report accepted a missing directory")
	}
	early.DirectoryReady = true
	if err = app.ReportNativeStartup(early); err != nil {
		t.Fatal(err)
	}
	firstReady := probe.phases["nativeShellReady"]
	if err = app.ReportNativeStartup(report); err != nil {
		t.Fatal(err)
	}
	if probe.phases["nativeShellReady"] != firstReady {
		t.Fatal("restored-view completion moved the first shell readiness endpoint")
	}
	raw, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	var receipt struct {
		Ready *NativeStartupReport         `json:"ready"`
		Calls map[string]nativeStartupCall `json:"calls"`
	}
	if err = json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Ready == nil || !receipt.Ready.UIStateReady || receipt.Calls["DeclaredProviders"].Completed != 1 {
		t.Fatal("native readiness or content-free call timing absent")
	}
	for _, a := range []*App{{}, {nativeStartup: probe}} {
		bridge, err := newPageBridge(a, pageMethods)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(bridge.Methods(), "ReportNativeStartup") != (a.nativeStartup != nil) {
			t.Fatal("native report bridge exposure does not follow opt-in")
		}
		if a.nativeStartup == nil {
			if _, err = bridge.Call(context.Background(), "ReportNativeStartup", nil); err == nil {
				t.Fatal("disabled native probe callable")
			}
		}
	}
}
