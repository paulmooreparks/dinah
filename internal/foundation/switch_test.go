package foundation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func switchFixture(t *testing.T) (*Store, Chat, SwitchHost, *[]string) {
	t.Helper()
	s, c := newTestStore(t)
	if _, err := s.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "opening", Role: "you", Text: strings.NewReader("Opening task with a stable identity")}); err != nil {
		t.Fatal(err)
	}
	c, err := s.Chat(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	events := []string{}
	var targetOrdinal int
	host := SwitchHost{
		EndTurn: func(ctx context.Context, chat Chat, cancel bool) (func(), error) {
			events = append(events, "end")
			if _, err := s.Chat(ctx, chat.ID); err != nil {
				return nil, err
			}
			return func() { events = append(events, "release") }, nil
		},
		WriteExport: func(ctx context.Context, chat Chat, n int64, w io.Writer) error {
			events = append(events, "export")
			return s.WalkMessages(ctx, chat.ID, n, func(m Message) error {
				if !m.Complete {
					if _, err := io.WriteString(w, "[Captured interrupted prefix]\n"); err != nil {
						return err
					}
				}
				if err := s.WriteText(ctx, m.MessageKey, "text", w); err != nil {
					return err
				}
				_, err := io.WriteString(w, "\n")
				return err
			})
		},
		Allocate: func(ctx context.Context, target SwitchTarget) (ProviderSession, error) {
			events = append(events, "allocate")
			if _, err := s.Chat(ctx, target.Chat.ID); err != nil {
				return ProviderSession{}, err
			}
			targetOrdinal++
			return ProviderSession{ID: fmt.Sprintf("target-%d", targetOrdinal), ChatID: target.Chat.ID, Provider: target.Provider, NativeID: fmt.Sprintf("native-%d", targetOrdinal), Model: target.Model, Options: target.Options}, nil
		},
		Activated: func(a SwitchAttachment) {
			events = append(events, "activated")
			got, err := s.Chat(t.Context(), a.Chat.ID)
			if err != nil || got.ActiveSessionID != a.Session.ID || got.Generation != a.Chat.Generation {
				t.Error("activation callback preceded commit", err)
			}
		},
		Send: func(ctx context.Context, d SwitchDelivery) (SwitchSendStatus, error) {
			events = append(events, "send")
			if _, err := s.Session(ctx, d.Attachment.Session.ID); err != nil {
				return SwitchSendUnknown, err
			}
			if handoffEncoded(d.Brief) > HandoffBriefBytes || d.Resource.Type != "resource_link" {
				t.Fatal("invalid delivery")
			}
			return SwitchSendAccepted, nil
		},
		Discard: func(ProviderSession) { events = append(events, "discard") },
	}
	return s, c, host, &events
}

func TestSwitchFourStepsStableIdentityAndNoSQLAcrossHost(t *testing.T) {
	s, c, host, events := switchFixture(t)
	s.db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result, err := s.Switch(ctx, SwitchRequest{ChatID: c.ID, Provider: "fixture-target", Model: "model", ExpectedGeneration: c.Generation}, host)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*events, []string{"end", "export", "allocate", "activated", "send", "release"}) {
		t.Fatal("step order", *events)
	}
	if result.Attachment.Chat.ID != c.ID || result.Attachment.Chat.Generation != c.Generation+1 || result.Attachment.Session.NativeID == result.Attachment.Chat.ID || result.Status != SwitchSendAccepted {
		t.Fatal("identity changed incorrectly")
	}
	page, err := s.ReadMessages(ctx, c.ID, 0, 64)
	if err != nil || len(page.Messages) != 1 {
		t.Fatal("switch copied or appended history", err)
	}
	data, err := os.ReadFile(result.ExportPath)
	if err != nil || !bytes.Contains(data, []byte("Opening task")) {
		t.Fatal("export missing", err)
	}
	hash := sha256.Sum256(data)
	if result.ExportBytes != int64(len(data)) || result.ExportSHA256 != hex.EncodeToString(hash[:]) {
		t.Fatal("export integrity metadata wrong")
	}
	status, err := s.SwitchOutcome(ctx, c.ID)
	if err != nil || status != SwitchSendAccepted {
		t.Fatal("outcome missing", err)
	}
}

func TestSwitchPreparationAndAllocationFailuresKeepSource(t *testing.T) {
	for _, phase := range []string{"end", "export", "allocate", "invalid-target", "changed-source"} {
		t.Run(phase, func(t *testing.T) {
			s, c, host, events := switchFixture(t)
			allocate := host.Allocate
			switch phase {
			case "end":
				host.EndTurn = func(context.Context, Chat, bool) (func(), error) {
					return func() { *events = append(*events, "release") }, errors.New("end failed")
				}
			case "export":
				host.WriteExport = func(context.Context, Chat, int64, io.Writer) error { return errors.New("export failed") }
			case "allocate":
				host.Allocate = func(context.Context, SwitchTarget) (ProviderSession, error) {
					return ProviderSession{}, errors.New("allocation unknown")
				}
			case "invalid-target":
				host.Allocate = func(ctx context.Context, target SwitchTarget) (ProviderSession, error) {
					p, err := allocate(ctx, target)
					p.ChatID = "another-chat"
					return p, err
				}
			case "changed-source":
				host.Allocate = func(ctx context.Context, target SwitchTarget) (ProviderSession, error) {
					p, err := allocate(ctx, target)
					if err == nil {
						_, err = s.AppendMessage(ctx, MessageInput{ChatID: c.ID, SessionID: c.ActiveSessionID, EventID: "out-of-band", Role: "you", Text: strings.NewReader("source changed")})
					}
					return p, err
				}
			}
			if _, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture-target"}, host); err == nil {
				t.Fatal("failure lost")
			}
			current, err := s.Chat(t.Context(), c.ID)
			if err != nil || current.ActiveSessionID != c.ActiveSessionID || current.Generation != c.Generation {
				t.Fatal("failure moved the source", err)
			}
			files, _ := filepath.Glob(filepath.Join(s.root, "history-exports", "*.md"))
			if len(files) != 0 {
				t.Fatal("failed operation left an unused export")
			}
			if !slicesContain(*events, "release") {
				t.Fatal("send gate not released")
			}
		})
	}
}

func slicesContain(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func TestSwitchFirstSendOutcomesAndRestartNeverResend(t *testing.T) {
	for _, status := range []SwitchSendStatus{SwitchSendAccepted, SwitchSendRejected, SwitchSendUnknown, ""} {
		t.Run(string(status), func(t *testing.T) {
			s, c, host, _ := switchFixture(t)
			calls := 0
			host.Send = func(context.Context, SwitchDelivery) (SwitchSendStatus, error) { calls++; return status, nil }
			result, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture-target"}, host)
			if (err == nil) != (status == SwitchSendAccepted) || calls != 1 {
				t.Fatal("submission classification or retry incorrect", err)
			}
			want := status
			if want == "" {
				want = SwitchSendUnknown
			}
			if result.Status != want {
				t.Fatal("ambiguous status was not unknown")
			}
			if _, err = os.Stat(result.ExportPath); err != nil {
				t.Fatal("committed export removed", err)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(t.Context(), s.root)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			got, err := reopened.SwitchOutcome(t.Context(), c.ID)
			if err != nil || got != want || calls != 1 {
				t.Fatal("restart changed outcome or resent", err)
			}
		})
	}
}

func TestSwitchInterruptedPrefixIsPreserved(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	key, _, err := s.StartMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: c.ActiveSessionID, EventID: "crash", Role: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AppendToMessage(t.Context(), key, "text", strings.NewReader("captured before crash")); err != nil {
		t.Fatal(err)
	}
	result, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture-target"}, host)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(result.ExportPath)
	if err != nil || !bytes.Contains(data, []byte("captured before crash")) || !bytes.Contains(data, []byte("interrupted")) {
		t.Fatal("interrupted history lost its disclosure", err)
	}
	page, err := s.ReadMessages(t.Context(), c.ID, 0, 64)
	if err != nil || len(page.Messages) != 2 || page.Messages[1].Complete {
		t.Fatal("switch repaired an interrupted row", err)
	}
}

func TestSwitchExplicitRetryAndStaleOutcome(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	first, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture-one"}, host)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture-two"}, host)
	if err != nil {
		t.Fatal(err)
	}
	if second.Attachment.Chat.Generation != c.Generation+2 {
		t.Fatal("generation did not advance once per activation")
	}
	if err = s.RecordSwitchOutcome(t.Context(), first.Attachment, SwitchSendRejected); !errors.Is(err, ErrSwitchChanged) {
		t.Fatal("stale result changed current state", err)
	}
	if err = s.RemoveHandoffExports(t.Context(), c.ID, first.Attachment.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(second.ExportPath); err != nil {
		t.Fatal("session erasure removed another export", err)
	}
	if err = s.RemoveHandoffExports(t.Context(), c.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(second.ExportPath); !os.IsNotExist(err) {
		t.Fatal("chat erasure retained exports", err)
	}
}

func TestHandoffBriefGiantFieldsEncodedBoundAndRanges(t *testing.T) {
	s, c, _, _ := switchFixture(t)
	for i, text := range []string{strings.Repeat("<>&\"α😀", 300000), "A newer task", strings.Repeat("output\n", 200000) + "LATEST-VERBATIM"} {
		role := "agent"
		if i == 1 {
			role = "you"
		}
		if _, err := s.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: c.ActiveSessionID, EventID: fmt.Sprint("giant", i), Role: role, Text: strings.NewReader(text)}); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.switchFence(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	exportPath := filepath.Join(t.TempDir(), "current-export.md")
	brief, err := s.HandoffBrief(t.Context(), c.ID, n, exportPath)
	if err != nil {
		t.Fatal(err)
	}
	ending, _ := handoffClosingInstruction(exportPath)
	if !utf8.ValidString(brief) || handoffEncoded(brief) > HandoffBriefBytes || !strings.HasSuffix(brief, ending) || !strings.Contains(brief, "verbatim bytes") || !strings.Contains(brief, "LATEST-VERBATIM") || !strings.Contains(brief, "A newer task") {
		t.Fatal("giant turn did not preserve bounded latest verbatim range")
	}
	var block map[string]any
	data, _ := json.Marshal(map[string]string{"brief": brief})
	if json.Unmarshal(data, &block) != nil {
		t.Fatal("invalid encoded brief")
	}
}

func TestSwitchSameChatSerializesUntilFirstSubmissionReturns(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	host.Send = func(context.Context, SwitchDelivery) (SwitchSendStatus, error) {
		close(entered)
		<-release
		return SwitchSendAccepted, nil
	}
	first := make(chan error, 1)
	go func() {
		_, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "first"}, host)
		first <- err
	}()
	<-entered
	secondEntered := make(chan struct{})
	secondHost := SwitchHost{EndTurn: func(context.Context, Chat, bool) (func(), error) {
		close(secondEntered)
		return nil, errors.New("second stopped")
	}, WriteExport: host.WriteExport, Allocate: host.Allocate, Activated: host.Activated, Send: host.Send}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "second"}, secondHost)
	}()
	select {
	case <-secondEntered:
		t.Fatal("second operation entered before first finished")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	select {
	case <-secondEntered:
	default:
		t.Fatal("second operation never entered")
	}
}

func TestSwitchConcurrentTitleChangeSurvivesActivation(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	allocate := host.Allocate
	host.Allocate = func(ctx context.Context, target SwitchTarget) (ProviderSession, error) {
		p, err := allocate(ctx, target)
		if err == nil {
			err = s.SetTitle(ctx, c.ID, "Renamed during allocation")
		}
		return p, err
	}
	result, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture-target"}, host)
	if err != nil {
		t.Fatal(err)
	}
	if result.Attachment.Chat.Title != "Renamed during allocation" {
		t.Fatal("activation published a stale title")
	}
}

func TestSwitchContractOffsetsUseDecimalStrings(t *testing.T) {
	const large = int64(1<<53 + 19)
	data, err := json.Marshal(SwitchResult{Attachment: SwitchAttachment{Through: large}, ExportBytes: large})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Attachment struct {
			Through any `json:"through"`
		}
		Bytes any `json:"exportBytes"`
	}
	if err = json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Attachment.Through != "9007199254741011" || result.Bytes != "9007199254741011" {
		t.Fatal("public offsets lost decimal string encoding")
	}
}
