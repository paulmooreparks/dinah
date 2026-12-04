package foundation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func committedHandoffFixture(t *testing.T) (*Store, SwitchResult, SwitchHost) {
	t.Helper()
	s, c, host, _ := switchFixture(t)
	result, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "target", ExpectedGeneration: c.Generation}, host)
	if err != nil {
		t.Fatal(err)
	}
	return s, result, host
}

func TestActiveHandoffMetadataCommittedBeforeSendAndReopen(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	s.db.SetMaxOpenConns(1)
	called := false
	host.Send = func(ctx context.Context, d SwitchDelivery) (SwitchSendStatus, error) {
		path := filepath.Join(s.root, "history-exports", handoffPrefix(c.ID, d.Attachment.Session.ID)+fmt.Sprint(d.Attachment.Through)+".md")
		file, meta, err := s.OpenActiveHandoff(ctx, c.ID, d.Attachment.Session.ID, d.Attachment.Chat.Generation, path)
		if err != nil {
			return SwitchSendRejected, err
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil || int64(len(data)) != meta.Bytes || !bytes.Contains(data, []byte("Opening task")) {
			return SwitchSendRejected, errors.New("committed export was not readable at offset zero")
		}
		called = true
		return SwitchSendAccepted, nil
	}
	result, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "target", ExpectedGeneration: c.Generation}, host)
	if err != nil || !called {
		t.Fatal("active metadata unavailable during controlled send", err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), s.root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	file, meta, err := reopened.OpenActiveHandoff(t.Context(), c.ID, result.Attachment.Session.ID, result.Attachment.Chat.Generation, result.ExportPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if meta.Name != filepath.Base(result.ExportPath) || meta.Through != result.Attachment.Through || meta.Bytes != result.ExportBytes || meta.SHA256 != result.ExportSHA256 {
		t.Fatal("activation metadata changed across reopen")
	}
	if _, err = file.Write([]byte("forbidden fixture write")); err == nil {
		t.Fatal("export handle is writable")
	}
}

func TestActiveHandoffDeniesPublicationBeforeActivation(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	if err := os.MkdirAll(filepath.Join(s.root, "history-exports"), 0700); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(s.root, "history-exports", handoffPrefix(c.ID, c.ActiveSessionID)+"0.md")
	if err := os.WriteFile(orphan, []byte("Invented uncommitted history"), 0600); err != nil {
		t.Fatal(err)
	}
	if file, _, err := s.OpenActiveHandoff(t.Context(), c.ID, c.ActiveSessionID, c.Generation, orphan); file != nil || !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("file presence created read authority without activation metadata", err)
	}
	checked := false
	host.Phase = func(phase SwitchPhase) {
		if phase != SwitchActivateAndSend {
			return
		}
		path := filepath.Join(s.root, "history-exports", handoffPrefix(c.ID, "target-1")+"1.md")
		if _, err := os.Stat(path); err != nil {
			t.Error("published fixture missing", err)
		}
		file, _, err := s.OpenActiveHandoff(t.Context(), c.ID, "target-1", c.Generation+1, path)
		if file != nil || !errors.Is(err, ErrSwitchChanged) {
			t.Error("uncommitted export was granted", err)
		}
		checked = true
	}
	if _, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "target", ExpectedGeneration: c.Generation}, host); err != nil || !checked {
		t.Fatal(err)
	}
}

func TestActiveHandoffBindingPathAndTombstoneDenials(t *testing.T) {
	s, result, _ := committedHandoffFixture(t)
	a := result.Attachment
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if file, _, err := s.OpenActiveHandoff(cancelled, a.Chat.ID, a.Session.ID, a.Chat.Generation, result.ExportPath); file != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled read granted", err)
	}
	for _, tc := range []struct {
		session    string
		generation int64
		path       string
	}{
		{"session-one", a.Chat.Generation, result.ExportPath},
		{a.Session.ID, a.Chat.Generation + 1, result.ExportPath},
		{a.Session.ID, a.Chat.Generation, filepath.Join(s.root, "settings.json")},
		{a.Session.ID, a.Chat.Generation, filepath.Join(s.root, "history-exports", "other.md")},
		{a.Session.ID, a.Chat.Generation, result.ExportPath + ":stream"},
		{a.Session.ID, a.Chat.Generation, filepath.Join(s.root, "history-exports", "..", "other.md")},
		{a.Session.ID, a.Chat.Generation, "relative.md"},
	} {
		file, _, err := s.OpenActiveHandoff(t.Context(), a.Chat.ID, tc.session, tc.generation, tc.path)
		if file != nil || err == nil {
			t.Fatal("unrelated/stale file granted")
		}
	}
	if _, err := s.db.Exec("UPDATE provider_sessions SET export_name='../neighbour.md' WHERE id=?", a.Session.ID); err != nil {
		t.Fatal(err)
	}
	if file, _, err := s.OpenActiveHandoff(t.Context(), a.Chat.ID, a.Session.ID, a.Chat.Generation, result.ExportPath); file != nil || !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("unconfined recorded name accepted", err)
	}
	if _, err := s.db.Exec("UPDATE provider_sessions SET export_name=? WHERE id=?", filepath.Base(result.ExportPath), a.Session.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.beginChatDelete(t.Context(), a.Chat.ID, a.Chat.Generation); err != nil {
		t.Fatal(err)
	}
	if file, _, err := s.OpenActiveHandoff(t.Context(), a.Chat.ID, a.Session.ID, a.Chat.Generation, result.ExportPath); file != nil || !errors.Is(err, ErrChatDeleting) {
		t.Fatal("tombstoned chat read granted", err)
	}
}

func TestActiveHandoffIntegrityAndConfinement(t *testing.T) {
	for _, kind := range []string{"size", "hash", "directory", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			s, result, _ := committedHandoffFixture(t)
			data, err := os.ReadFile(result.ExportPath)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "size":
				err = os.WriteFile(result.ExportPath, append(data, 'x'), 0600)
			case "hash":
				data[0] ^= 1
				err = os.WriteFile(result.ExportPath, data, 0600)
			case "directory":
				if err = os.Remove(result.ExportPath); err == nil {
					err = os.Mkdir(result.ExportPath, 0700)
				}
			case "symlink":
				outside := filepath.Join(t.TempDir(), "outside.md")
				if err = os.WriteFile(outside, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err = os.Remove(result.ExportPath); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(outside, result.ExportPath); err != nil {
					t.Skipf("symbolic links unavailable: %v", err)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			a := result.Attachment
			if file, _, err := s.OpenActiveHandoff(t.Context(), a.Chat.ID, a.Session.ID, a.Chat.Generation, result.ExportPath); file != nil || err == nil {
				t.Fatal("modified or escaping export granted")
			}
		})
	}
}

func TestActiveHandoffSwitchAndDeleteDrainIndependentHandles(t *testing.T) {
	for _, operation := range []string{"switch", "delete"} {
		t.Run(operation, func(t *testing.T) {
			s, result, host := committedHandoffFixture(t)
			other, err := Open(t.Context(), s.root)
			if err != nil {
				t.Fatal(err)
			}
			defer other.Close()
			a := result.Attachment
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			entered, readDone := make(chan struct{}), make(chan struct{})
			drain := func(ctx context.Context) error {
				close(entered)
				select {
				case <-readDone:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			done := make(chan error, 1)
			go func() {
				if operation == "delete" {
					done <- s.DeleteChatWithLifecycle(ctx, a.Chat.ID, a.Chat.Generation, false, drain)
					return
				}
				host.EndTurn = func(ctx context.Context, _ Chat, _ bool) (func(), error) { return nil, drain(ctx) }
				_, err := s.Switch(ctx, SwitchRequest{ChatID: a.Chat.ID, Provider: "target", ExpectedGeneration: a.Chat.Generation}, host)
				done <- err
			}()
			<-entered
			file, _, err := other.OpenActiveHandoff(ctx, a.Chat.ID, a.Session.ID, a.Chat.Generation, result.ExportPath)
			if err == nil {
				var data []byte
				data, err = io.ReadAll(file)
				if len(data) == 0 && err == nil {
					err = errors.New("empty fixture read")
				}
				err = errors.Join(err, file.Close())
			}
			close(readDone)
			if err != nil {
				t.Error("read blocked behind lifecycle serializer", err)
			}
			if err = <-done; err != nil {
				t.Fatal("lifecycle drain did not finish", err)
			}
			file, _, err = other.OpenActiveHandoff(t.Context(), a.Chat.ID, a.Session.ID, a.Chat.Generation, result.ExportPath)
			if file != nil || err == nil {
				t.Fatal("later open retained old authority")
			}
		})
	}
}

func TestActiveHandoffSQLEndsBeforeBodyUse(t *testing.T) {
	s, result, _ := committedHandoffFixture(t)
	other, err := Open(t.Context(), s.root)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	a := result.Attachment
	file, _, err := s.openRecordedHandoff(t.Context(), a.Chat.ID, a.Session.ID, a.Chat.Generation, result.ExportPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err = other.SetTitle(ctx, a.Chat.ID, "Invented concurrent title"); err != nil {
		t.Fatal("SQL lock survived the open boundary", err)
	}
	if data, err := io.ReadAll(file); err != nil || len(data) == 0 {
		t.Fatal("opened file did not survive SQL completion", err)
	}
}

func TestFormatFiveRefusesVersionThreeWithoutConversion(t *testing.T) {
	root := t.TempDir()
	old := []byte("{\"format\":\"dinah-foundation\",\"version\":3}\n")
	if err := os.WriteFile(filepath.Join(root, MarkerName), old, 0600); err != nil {
		t.Fatal(err)
	}
	sentinel := []byte("invented version-three database preservation control")
	if err := os.WriteFile(filepath.Join(root, "foundation.db"), sentinel, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), root); !errors.Is(err, ErrProfileFormat) {
		t.Fatal(err)
	}
	if err := InitFresh(t.Context(), root); !errors.Is(err, ErrProfileFormat) {
		t.Fatal(err)
	}
	for name, want := range map[string][]byte{MarkerName: old, "foundation.db": sentinel} {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("old profile mutated", err)
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 2 {
		t.Fatal("old profile gained files", err)
	}
	fresh := t.TempDir()
	if err := InitFresh(t.Context(), fresh); err != nil {
		t.Fatal(err)
	}
	marker, err := os.ReadFile(filepath.Join(fresh, MarkerName))
	if err != nil || string(marker) != "{\"format\":\"dinah-foundation\",\"version\":5}\n" {
		t.Fatal("format-five marker mismatch", err)
	}
	s, err := Open(t.Context(), fresh)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version int
	if err = s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 5 {
		t.Fatal("schema mismatch", err)
	}
	if file, _, err := s.OpenActiveHandoff(t.Context(), "missing", "missing", 1, filepath.Join(fresh, "history-exports", "missing.md")); file != nil || !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("missing export accepted", err)
	}
}
