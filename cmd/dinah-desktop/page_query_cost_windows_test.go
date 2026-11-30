package main

import (
	"context"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"studio/internal/bus"
	"testing"
	"time"
)

// This fixture contains invented records only. Keep its population and read
// schedule unchanged between before and after profiling runs.
func TestPageQueryCostFixture(t *testing.T) {
	if os.Getenv("DINAH_PAGE_QUERY_COST") != "1" {
		t.Skip("opt-in query cost fixture")
	}
	a, _ := providerTestApp(t)
	orgChartForbidProviderStarts(t, a)
	ws := t.TempDir()
	for i := 0; i < 128; i++ {
		cleanupFixtureChat(t, a, fmt.Sprintf("codex:cost-%03d", i), "codex", ws, fmt.Sprintf("cost-recipient-%03d", i))
	}
	var room string
	if err := a.busHost().With(func(b *bus.Bus) error {
		ctx := context.Background()
		first, err := b.Session(ctx, "cost-recipient-000")
		if err != nil {
			return err
		}
		second, err := b.Session(ctx, "cost-recipient-001")
		if err != nil {
			return err
		}
		r, err := b.CreateGroup(ctx, bus.Sender{}, "Invented cost room", []string{first.Address(), second.Address()})
		if err != nil {
			return err
		}
		room = r.Name
		for i := 0; i < 300; i++ {
			if _, err = b.SendMentioning(ctx, bus.Sender{Session: &first}, "#"+room, fmt.Sprintf("Invented message %03d", i), nil, 0, []string{second.ID}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	type measurement struct {
		Name          string
		Calls         int
		CPUNSPerCall  uint64
		WallNSPerCall int64
		BytesPerCall  uint64
		AllocsPerCall uint64
		Rows          int
	}
	var results []measurement
	processCPU := func() uint64 {
		var created, exited, kernel, user windows.Filetime
		if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
			t.Fatal(err)
		}
		return ((uint64(kernel.HighDateTime)<<32 | uint64(kernel.LowDateTime)) + (uint64(user.HighDateTime)<<32 | uint64(user.LowDateTime))) * 100
	}
	reads := []struct {
		name string
		read func() (int, error)
	}{
		{"OrgChart", func() (int, error) { v, e := a.OrgChart(); return len(v.Chats), e }},
		{"BusGroupMessages", func() (int, error) { v, e := a.BusGroupMessages(room); return len(v), e }},
	}
	for _, r := range reads {
		if _, err := r.read(); err != nil {
			t.Fatal(err)
		}
		const calls = 32
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		cpu := processCPU()
		start := time.Now()
		rows := 0
		for i := 0; i < calls; i++ {
			var err error
			rows, err = r.read()
			if err != nil {
				t.Fatal(err)
			}
		}
		wall := time.Since(start)
		cpu = processCPU() - cpu
		runtime.ReadMemStats(&after)
		results = append(results, measurement{r.name, calls, cpu / calls, wall.Nanoseconds() / calls, (after.TotalAlloc - before.TotalAlloc) / calls, (after.Mallocs - before.Mallocs) / calls, rows})
	}
	encoded, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(string(encoded))
	if out := os.Getenv("DINAH_PAGE_QUERY_OUT"); out != "" {
		if err := os.WriteFile(filepath.Join(out, "app-query-cost.json"), encoded, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
