package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// BenchmarkSettingsPersistence uses only invented titles and a temporary directory.
func BenchmarkSettingsPersistence(b *testing.B) {
	for _, target := range []int{15 << 10, 263 << 10} {
		b.Run(fmt.Sprintf("bytes-%d", target), func(b *testing.B) {
			old := configOverride
			configOverride = b.TempDir()
			b.Cleanup(func() { configOverride = old })
			s := Settings{SessionTitles: map[string]string{}}
			for i := 0; i < 184; i++ {
				s.SessionTitles[fmt.Sprintf("invented-%03d", i)] = "Invented title"
			}
			data, _ := json.MarshalIndent(s, "", "  ")
			extra := (target - len(data)) / 184
			for id := range s.SessionTitles {
				s.SessionTitles[id] += strings.Repeat("x", extra)
			}
			data, _ = json.MarshalIndent(s, "", "  ")
			b.Logf("actual encoded settings bytes=%d", len(data))
			b.Run("clone", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, err := s.clone(); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("save", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if err := saveSettings(s); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
