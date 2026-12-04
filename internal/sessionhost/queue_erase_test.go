package sessionhost

import (
	"errors"
	"os"
	"testing"
)

func TestQueueFinalErasureIncludesOwnedPendingAndQuarantine(t *testing.T) {
	q := NewQueueStore(t.TempDir())
	defer q.Close()
	for _, name := range []string{q.path("selected"), q.path("selected") + ".pending", q.path("selected") + ".bad", q.path("other")} {
		if err := os.WriteFile(name, []byte("Invented retained data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	q.Forget("selected")
	if _, err := os.Stat(q.path("selected") + ".bad"); err != nil {
		t.Fatal("ordinary Forget changed quarantine retention", err)
	}
	if err := q.Erase("selected"); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", ".pending", ".bad"} {
		if _, err := os.Stat(q.path("selected") + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(suffix, err)
		}
	}
	if _, err := os.Stat(q.path("other")); err != nil {
		t.Fatal("unrelated queue was erased", err)
	}
}
