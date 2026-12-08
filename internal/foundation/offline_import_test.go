package foundation

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func offlineFixtureStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	ctx := t.Context()
	if err := InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, root
}
func offlineExclude(context.Context) (func(), error) { return func() {}, nil }
func offlineChat(id, workspace, recipient string, head bool, count int64) OfflineChat {
	c := OfflineChat{Chat: Chat{ID: id, Title: "Invented " + id, Workspace: workspace, Generation: 1, Head: head, ActiveSessionID: id + "-attachment"}, Recipient: recipient, TranscriptWorkspace: workspace, MessageCount: count, Attachments: []OfflineAttachment{{Session: ProviderSession{ID: id + "-attachment", ChatID: id, Provider: "fixture", NativeID: "native-" + id, Options: json.RawMessage(`{"unknown" : true}`)}, Order: 1}}}
	c.ReadMessages = func(ctx context.Context, yield func(OfflineMessage) error) error {
		for i := int64(1); i <= count; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := yield(OfflineMessage{Seq: i, Complete: true, Input: MessageInput{ChatID: id, SessionID: id + "-attachment", EventID: fmt.Sprintf("event-%d", i), Role: "agent", Metadata: json.RawMessage(`{"unknown" : [1,2]}`), Text: strings.NewReader(fmt.Sprintf("%s row %d", id, i))}}); err != nil {
				return err
			}
		}
		return nil
	}
	return c
}
func offlineEdge(source, dest string, through int64) *WorkspaceContinuationLink {
	return &WorkspaceContinuationLink{Source: source, Destination: dest, Through: through}
}
func offlineRecycle(at time.Time) *OfflineRecycle {
	return &OfflineRecycle{RemovedAt: at, ExpiresAt: at.Add(30 * 24 * time.Hour), Phase: "retained", PinsKnown: true, SourceMetadata: []byte(`{"moved":["invented"]}`)}
}

func TestOfflineImportGraphRoundTrip(t *testing.T) {
	s, root := offlineFixtureStore(t)
	ctx := t.Context()
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	home := filepath.Join(t.TempDir(), "FirstWorkspace")
	move := t.TempDir()
	current := t.TempDir()
	recorded := t.TempDir()
	unknownHome := t.TempDir()
	recipient := "window-opaque-雪"
	unknownRecipient := "window-unknown"
	a := offlineChat("codex:old", home, recipient, false, 2)
	a.Finalized = true
	b := offlineChat("codex:middle", move, recipient, false, 1)
	b.Parent = offlineEdge(a.Chat.ID, b.Chat.ID, 2)
	b.Recycle = offlineRecycle(capture.Add(-30*24*time.Hour - time.Second))
	b.Attachments[0].Order = 2
	b.Attachments = append(b.Attachments, OfflineAttachment{Session: ProviderSession{ID: "unknown-older", ChatID: b.Chat.ID, Provider: "fixture"}, NativeMetadata: []byte(`{"opaque": ["raw"]}`)})
	b.Recycle.Pins = []RecyclePin{{WorkspaceID: "invented-workspace", Position: 1, Value: json.RawMessage(`{"kind":"chat","session":"codex:middle"}`)}}
	c := offlineChat("codex:head", current, recipient, true, 1)
	c.Parent = offlineEdge(b.Chat.ID, c.Chat.ID, 1)
	branch := offlineChat("codex:branch", t.TempDir(), recipient, false, 1)
	branch.Parent = offlineEdge(a.Chat.ID, branch.Chat.ID, 1)
	branch.Recycle = offlineRecycle(capture.Add(-30*24*time.Hour + time.Second))
	inline := offlineChat("codex:inline", recorded, unknownRecipient, true, 4)
	inline.TranscriptWorkspace = ""
	inline.InlineParentCount = 3
	inline.LegacyMetadata = []byte(`{"complete":false,"captureError":"invented","stagesElsewhere":true,"startedQueueIds":[42]}`)
	inline.Attachments[0].Session.NativeID = ""
	inline.Attachments[0].Order = 0
	inline.Attachments[0].NativeMetadata = []byte(`{"nativeUnknown":null}`)
	body := strings.Repeat("雪", ChunkBytes/3+17)
	picture := []byte("invented decoded picture bytes")
	inline.ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
		for i := int64(1); i <= 4; i++ {
			m := OfflineMessage{Seq: i, Complete: i != 4, Input: MessageInput{ChatID: inline.Chat.ID, SessionID: inline.Chat.ActiveSessionID, EventID: fmt.Sprint(i), Role: "agent", Metadata: json.RawMessage(`{"unknown" : [1,2]}`), Text: strings.NewReader(fmt.Sprintf("inline-%d", i))}}
			if i == 2 {
				m.Input.Text = strings.NewReader(body)
				m.Input.Content = map[string]io.Reader{"legacy.raw": strings.NewReader(`{"opaque": "preserved"}`)}
				m.Pictures = []OfflinePicture{{MediaType: "image/png", Reader: bytes.NewReader(picture)}, {MediaType: "image/png", Reader: bytes.NewReader(picture)}}
			}
			if err := yield(m); err != nil {
				return err
			}
		}
		return nil
	}
	standalone := offlineChat("unregistered", t.TempDir(), "", true, 0)
	plan := OfflineImportPlan{ID: "graph", CapturedAt: capture, Recipients: []OfflineRecipient{{recipient, home}, {unknownRecipient, unknownHome}}, Chats: []OfflineChat{c, branch, a, b, inline, standalone}, Tombstones: []string{"deleted-only"}}
	result, err := s.ImportOffline(ctx, plan, offlineExclude)
	if err != nil {
		t.Fatal(err)
	}
	if result.Repeated || !reflect.DeepEqual(result.ExpiredAtCapture, []string{b.Chat.ID}) {
		t.Fatal(result)
	}
	entry, err := s.RecycleEntry(ctx, b.Chat.ID)
	if err != nil || entry.RemovedAt != b.Recycle.RemovedAt.UnixNano() || entry.ExpiresAt != b.Recycle.ExpiresAt.UnixNano() || entry.Phase != "retained" {
		t.Fatal(entry, err)
	}
	branchEntry, err := s.RecycleEntry(ctx, branch.Chat.ID)
	if err != nil || branchEntry.ExpiresAt != branch.Recycle.ExpiresAt.UnixNano() {
		t.Fatal(branchEntry, err)
	}
	retry, err := s.ImportOffline(ctx, plan, offlineExclude)
	if err != nil || !retry.Repeated || !reflect.DeepEqual(retry.ExpiredAtCapture, result.ExpiredAtCapture) {
		t.Fatal(retry, err)
	}
	still, err := s.RecycleEntry(ctx, b.Chat.ID)
	if err != nil || still != entry {
		t.Fatal("retry changed bin entry", still, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	head, err := s.RecipientHead(ctx, recipient)
	if err != nil || head != c.Chat.ID {
		t.Fatal(head, err)
	}
	busHome, err := s.RecipientWorkspace(ctx, recipient)
	if err != nil || busHome != home {
		t.Fatal(busHome, err)
	}
	segments, err := s.HistorySegments(ctx, head, 0)
	if err != nil || !reflect.DeepEqual(segments, []HistorySegment{{a.Chat.ID, 2}, {b.Chat.ID, 1}, {c.Chat.ID, 1}}) {
		t.Fatal(segments, err)
	}
	parent, _, err := s.ContinuationLinks(ctx, head)
	if err != nil || parent != *c.Parent {
		t.Fatal(parent, err)
	}
	old, err := s.ReadHistoryTextAtFence(ctx, head, MessageKey{a.Chat.ID, 2}, 2, "text", 0)
	if err != nil || old.Text != a.Chat.ID+" row 2" {
		t.Fatal(old, err)
	}
	if _, err = s.Chat(ctx, a.Chat.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("finalized ancestor was visible", err)
	}
	for _, id := range []string{a.Chat.ID, "deleted-only"} {
		tomb, err := s.ChatTombstoned(ctx, id)
		if err != nil || !tomb {
			t.Fatal(id, tomb, err)
		}
		if _, err = s.CreateChat(ctx, Chat{ID: id, Workspace: home}); !errors.Is(err, ErrChatFinalized) {
			t.Fatal("tombstone reused", err)
		}
	}
	if _, err = s.Chat(ctx, b.Chat.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("recycle visible", err)
	}
	copies, err := s.RecycleAttachments(ctx, b.Chat.ID, entry.Token, "", 32)
	if err != nil || len(copies) != 2 {
		t.Fatal(copies, err)
	}
	for _, copy := range copies {
		if copy.SessionID == "unknown-older" && (copy.OrderKnown || copy.NativeID != "") {
			t.Fatal(copy)
		}
	}
	pins, err := s.RecyclePins(ctx, b.Chat.ID, entry.Token, "", 0, 32)
	if err != nil || len(pins) != 1 || !bytes.Equal(pins[0].Value, b.Recycle.Pins[0].Value) {
		t.Fatal(pins, err)
	}
	actual, err := s.Chat(ctx, inline.Chat.ID)
	if err != nil || actual.Workspace != recorded || actual.UpdatedAt != "" {
		t.Fatal(actual, err)
	}
	busHome, err = s.RecipientWorkspace(ctx, unknownRecipient)
	if err != nil || busHome != unknownHome {
		t.Fatal(busHome, err)
	}
	source, imported, err := s.ImportedChatSource(ctx, inline.Chat.ID)
	if err != nil || !imported || source.TranscriptWorkspace != "" || source.InlineParentCount != 3 || !bytes.Equal(source.LegacyMetadata, inline.LegacyMetadata) {
		t.Fatal(source, imported, err)
	}
	native, imported, err := s.ImportedAttachmentMetadata(ctx, inline.Chat.ActiveSessionID)
	if err != nil || !imported || !bytes.Equal(native, inline.Attachments[0].NativeMetadata) {
		t.Fatal(native, imported, err)
	}
	session, err := s.Session(ctx, inline.Chat.ActiveSessionID)
	if err != nil || session.NativeID != "" || !bytes.Equal(session.Options, inline.Attachments[0].Session.Options) {
		t.Fatal(session, err)
	}
	page, err := s.ReadMessages(ctx, inline.Chat.ID, 0, 64)
	if err != nil || len(page.Messages) != 4 || page.Messages[3].Complete || page.Messages[1].Time != "" || !bytes.Equal(page.Messages[1].Metadata, []byte(`{"unknown" : [1,2]}`)) {
		t.Fatal(page, err)
	}
	var read strings.Builder
	offset := int64(0)
	for {
		part, err := s.ReadText(ctx, MessageKey{inline.Chat.ID, 2}, "text", offset)
		if err != nil {
			t.Fatal(err)
		}
		read.WriteString(part.Text)
		if part.Done {
			break
		}
		offset = part.Next
	}
	if read.String() != body {
		t.Fatal("large UTF8 body changed")
	}
	extra, err := s.ReadText(ctx, MessageKey{inline.Chat.ID, 2}, "legacy.raw", 0)
	if err != nil || extra.Text != `{"opaque": "preserved"}` {
		t.Fatal(extra, err)
	}
	pictures, err := s.Pictures(ctx, MessageKey{inline.Chat.ID, 2}, -1)
	if err != nil || len(pictures) != 2 || pictures[0].Position != 0 || pictures[1].Position != 1 || pictures[0].Hash != pictures[1].Hash {
		t.Fatal(pictures, err)
	}
	files, err := os.ReadDir(filepath.Join(root, "pictures"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	for _, p := range pictures {
		file, err := s.OpenPicture(ctx, MessageKey{inline.Chat.ID, 2}, p.Hash)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil || !bytes.Equal(data, picture) {
			t.Fatal(data, err)
		}
	}
	// Changing the same operation's content cannot create another receipt.
	changed := plan
	changed.Chats = append([]OfflineChat(nil), plan.Chats...)
	changed.Chats[0].ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
		return yield(OfflineMessage{Seq: 1, Complete: true, Input: MessageInput{ChatID: c.Chat.ID, SessionID: c.Chat.ActiveSessionID, EventID: "event-1", Role: "agent", Text: strings.NewReader("different")}})
	}
	if _, err = s.ImportOffline(ctx, changed, offlineExclude); !errors.Is(err, ErrImportConflict) {
		t.Fatal("changed retry accepted", err)
	}
	conflict := OfflineImportPlan{ID: "other-op", CapturedAt: capture, Recipients: []OfflineRecipient{{recipient, home}}, Chats: []OfflineChat{offlineChat("other-id", home, recipient, true, 0)}}
	if _, err = s.ImportOffline(ctx, conflict, offlineExclude); !errors.Is(err, ErrImportConflict) {
		t.Fatal("existing recipient collision accepted", err)
	}
}

func TestOfflineImportRefusesInconsistentGraphAndWorkspace(t *testing.T) {
	s, _ := offlineFixtureStore(t)
	ctx := t.Context()
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	home := filepath.Join(t.TempDir(), "CaseHome")
	other := t.TempDir()
	makePlan := func() OfflineImportPlan {
		a := offlineChat("one", home, "opaque", false, 1)
		b := offlineChat("two", other, "opaque", true, 0)
		b.Parent = offlineEdge("one", "two", 1)
		return OfflineImportPlan{ID: "same-op", CapturedAt: capture, Recipients: []OfflineRecipient{{"opaque", home}}, Chats: []OfflineChat{a, b}}
	}
	for _, tc := range []struct {
		name   string
		mutate func(*OfflineImportPlan)
		want   error
	}{
		{"missing recipient", func(p *OfflineImportPlan) { p.Recipients = nil }, ErrImportWorkspace},
		{"unjoinable workspace", func(p *OfflineImportPlan) { p.Recipients[0].WorkspacePath = "" }, ErrImportWorkspace},
		{"conflicting root", func(p *OfflineImportPlan) { p.Recipients[0].WorkspacePath = other }, ErrImportWorkspace},
		{"shared unrelated root", func(p *OfflineImportPlan) { p.Chats[1].Parent = nil }, ErrImportConflict},
		{"wrong fence", func(p *OfflineImportPlan) { p.Chats[1].Parent.Through = 2 }, ErrImportConflict},
		{"cycle", func(p *OfflineImportPlan) { p.Chats[0].Parent = offlineEdge("two", "one", 0) }, ErrImportConflict},
		{"duplicate head", func(p *OfflineImportPlan) { p.Chats[0].Chat.Head = true }, ErrImportConflict},
		{"missing head without retirement", func(p *OfflineImportPlan) { p.Chats[1].Chat.Head = false }, ErrImportConflict},
		{"missing parent", func(p *OfflineImportPlan) { p.Chats[1].Parent.Source = "absent" }, ErrImportConflict},
		{"unknown recycle phase", func(p *OfflineImportPlan) {
			p.Chats[0].Recycle = offlineRecycle(capture.Add(-time.Hour))
			p.Chats[0].Recycle.Phase = "restoring"
		}, ErrImportRecyclePhase},
		{"unavailable pin snapshot", func(p *OfflineImportPlan) {
			p.Chats[0].Recycle = offlineRecycle(capture.Add(-time.Hour))
			p.Chats[0].Recycle.PinsKnown = false
		}, ErrImportRecyclePins},
		{"wrong expiry", func(p *OfflineImportPlan) {
			p.Chats[0].Recycle = offlineRecycle(capture.Add(-time.Hour))
			p.Chats[0].Recycle.ExpiresAt = capture
		}, ErrInvalid},
		{"inline and explicit ancestry", func(p *OfflineImportPlan) { p.Chats[1].InlineParentCount = 1; p.Chats[1].MessageCount = 1 }, ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := makePlan()
			tc.mutate(&p)
			if _, err := s.ImportOffline(ctx, p, offlineExclude); !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
			if list, err := s.ListChats(ctx, "", 10); err != nil || len(list) != 0 {
				t.Fatal(list, err)
			}
		})
	}
	p := makePlan()
	p.Recipients[0].WorkspacePath = strings.ToUpper(home)
	_, err := s.ImportOffline(ctx, p, offlineExclude)
	if runtime.GOOS == "windows" {
		if err != nil {
			t.Fatal(err)
		}
	} else if !errors.Is(err, ErrImportWorkspace) {
		t.Fatal("case-distinct path accepted", err)
	}
}

func TestOfflineImportRollbackAndExactRetry(t *testing.T) {
	s, root := offlineFixtureStore(t)
	ctx := t.Context()
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := offlineChat("rollback-chat", t.TempDir(), "", true, 1)
	failure := errors.New("invented source read failure")
	fail := true
	excluded := false
	released := false
	c.ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
		if !excluded {
			t.Error("source read before exclusion")
		}
		err := yield(OfflineMessage{Seq: 1, Complete: true, Input: MessageInput{ChatID: c.Chat.ID, SessionID: c.Chat.ActiveSessionID, EventID: "frame", Role: "agent", Text: strings.NewReader("bytes")}, Pictures: []OfflinePicture{{MediaType: "image/png", Reader: strings.NewReader("picture bytes")}}})
		if err != nil {
			return err
		}
		if fail {
			return failure
		}
		return nil
	}
	plan := OfflineImportPlan{ID: "retry", CapturedAt: capture, Chats: []OfflineChat{c}, Tombstones: []string{"rollback-tomb"}}
	exclude := func(context.Context) (func(), error) { excluded = true; return func() { released = true }, nil }
	if _, err := s.ImportOffline(ctx, plan, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := s.ImportOffline(ctx, plan, exclude); !errors.Is(err, failure) || !released {
		t.Fatal(err, released)
	}
	if _, err := s.Chat(ctx, c.Chat.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("failed import leaked chat", err)
	}
	if tomb, err := s.ChatTombstoned(ctx, "rollback-tomb"); err != nil || tomb {
		t.Fatal(tomb, err)
	}
	files, err := os.ReadDir(filepath.Join(root, "pictures"))
	if err != nil || len(files) != 0 {
		t.Fatal("rollback left new files", files, err)
	}
	fail = false
	released = false
	if r, err := s.ImportOffline(ctx, plan, exclude); err != nil || r.Repeated || !released {
		t.Fatal(r, err, released)
	}
	if r, err := s.ImportOffline(ctx, plan, exclude); err != nil || !r.Repeated {
		t.Fatal(r, err)
	}
	rows, err := s.ReadMessages(ctx, c.Chat.ID, 0, 64)
	if err != nil || len(rows.Messages) != 1 || rows.Messages[0].Time != "" {
		t.Fatal(rows, err)
	}
}

func TestOfflineImportFinalErasureRetainsOnlyIdentity(t *testing.T) {
	s, _ := offlineFixtureStore(t)
	ctx := t.Context()
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	home := t.TempDir()
	recipient := "reserved-opaque"
	c := offlineChat("erase-imported", home, recipient, true, 1)
	c.Recycle = offlineRecycle(capture.Add(-time.Hour))
	c.LegacyMetadata = []byte("invented metadata")
	c.Attachments[0].NativeMetadata = []byte("invented native metadata")
	p := OfflineImportPlan{ID: "erase", CapturedAt: capture, Recipients: []OfflineRecipient{{recipient, home}}, Chats: []OfflineChat{c}}
	if _, err := s.ImportOffline(ctx, p, offlineExclude); err != nil {
		t.Fatal(err)
	}
	entry, err := s.RecycleEntry(ctx, c.Chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.BeginRecycleFinalization(ctx, c.Chat.ID, entry.Token, RecycleDeleteNow, capture); err != nil {
		t.Fatal(err)
	}
	recordInventedNativeResults(t, s, entry)
	finishRecycleMetadata(t, s, entry)
	for i := 0; i < 20; i++ {
		done, err := s.ReclaimHistoryBatch(ctx, DeletionIdentity{ChatID: c.Chat.ID, Generation: c.Chat.Generation})
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		if i == 19 {
			t.Fatal("erase did not finish")
		}
	}
	if _, imported, err := s.ImportedChatSource(ctx, c.Chat.ID); err != nil || imported {
		t.Fatal("source metadata retained", imported, err)
	}
	if _, imported, err := s.ImportedAttachmentMetadata(ctx, c.Chat.ActiveSessionID); err != nil || imported {
		t.Fatal("native metadata retained", imported, err)
	}
	var stored string
	if err := s.db.QueryRowContext(ctx, `SELECT workspace FROM imported_recipient_homes WHERE recipient=?`, recipient).Scan(&stored); err != nil || stored != "" {
		t.Fatal("home evidence retained", stored, err)
	}
	if _, err := s.CreateChat(ctx, Chat{ID: recipient, Workspace: home}); !errors.Is(err, ErrImportConflict) {
		t.Fatal("recipient identity reused", err)
	}
	claim := OfflineImportPlan{ID: "reuse-erased-address", CapturedAt: capture, Recipients: []OfflineRecipient{{"other-recipient", home}}, Chats: []OfflineChat{offlineChat(recipient, home, "other-recipient", true, 0)}}
	if _, err := s.ImportOffline(ctx, claim, offlineExclude); !errors.Is(err, ErrImportConflict) {
		t.Fatal("offline import reused erased address", err)
	}
	repeated, err := s.ImportOffline(ctx, p, offlineExclude)
	if err != nil || !repeated.Repeated {
		t.Fatal(repeated, err)
	}
	if _, err := s.Chat(ctx, c.Chat.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("retry resurrected data", err)
	}
}

func TestOfflineImportUnknownTimesStayUnknown(t *testing.T) {
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	workspace := t.TempDir()
	for _, at := range []time.Time{capture, capture.Add(24 * time.Hour)} {
		s, _ := offlineFixtureStore(t)
		ctx := t.Context()
		unknown := offlineChat("unknown-time", workspace, "", true, 1)
		known := offlineChat("known-time", workspace, "", true, 0)
		known.Chat.UpdatedAt = "1970-01-01T00:00:00.000000123Z"
		p := OfflineImportPlan{ID: "time", CapturedAt: at, Chats: []OfflineChat{unknown, known}}
		if _, err := s.ImportOffline(ctx, p, offlineExclude); err != nil {
			t.Fatal(err)
		}
		c, err := s.Chat(ctx, unknown.Chat.ID)
		if err != nil || c.UpdatedAt != "" {
			t.Fatal(c, err)
		}
		page, err := s.ReadMessages(ctx, unknown.Chat.ID, 0, 1)
		if err != nil || len(page.Messages) != 1 || page.Messages[0].Time != "" {
			t.Fatal(page, err)
		}
		directory, err := s.ReadDirectory(ctx, DirectoryQuery{})
		if err != nil || len(directory.Chats) != 2 || directory.Chats[0].ID != known.Chat.ID || directory.Chats[1].UpdatedAt != "" {
			t.Fatal(directory, err)
		}
		source, imported, err := s.ImportedChatSource(ctx, known.Chat.ID)
		if err != nil || !imported || source.UpdatedAt != known.Chat.UpdatedAt {
			t.Fatal(source, imported, err)
		}
	}
}

func TestOfflineImportUnregisteredContinuationRetainsExplicitDefaultRoot(t *testing.T) {
	s, _ := offlineFixtureStore(t)
	ctx := t.Context()
	home, move := t.TempDir(), t.TempDir()
	root := offlineChat("unregistered-root", home, "", false, 0)
	head := offlineChat("unregistered-head", move, root.Chat.ID, true, 0)
	head.Parent = offlineEdge(root.Chat.ID, head.Chat.ID, 0)
	p := OfflineImportPlan{ID: "default-root", CapturedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Chats: []OfflineChat{head, root}}
	if _, err := s.ImportOffline(ctx, p, offlineExclude); err != nil {
		t.Fatal(err)
	}
	current, err := s.RecipientHead(ctx, root.Chat.ID)
	if err != nil || current != head.Chat.ID {
		t.Fatal(current, err)
	}
	path, err := s.RecipientWorkspace(ctx, root.Chat.ID)
	if err != nil || path != home {
		t.Fatal(path, err)
	}
}

func TestOfflineImportCrossDomainReservations(t *testing.T) {
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprint(reverse), func(t *testing.T) {
			s, _ := offlineFixtureStore(t)
			ctx := t.Context()
			home := t.TempDir()
			a := offlineChat("A", home, "R", true, 0)
			b := offlineChat("R", home, "S", true, 0)
			chats := []OfflineChat{a, b}
			if reverse {
				chats[0], chats[1] = chats[1], chats[0]
			}
			conflict := OfflineImportPlan{ID: "both", CapturedAt: capture, Recipients: []OfflineRecipient{{"R", home}, {"S", home}}, Chats: chats, Tombstones: []string{"should-not-appear"}}
			if _, err := s.ImportOffline(ctx, conflict, offlineExclude); !errors.Is(err, ErrImportConflict) {
				t.Fatal("cross-domain plan accepted", err)
			}
			if list, err := s.ListChats(ctx, "", 10); err != nil || len(list) != 0 {
				t.Fatal(list, err)
			}
			if tomb, err := s.ChatTombstoned(ctx, "should-not-appear"); err != nil || tomb {
				t.Fatal(tomb, err)
			}
			first, second := a, b
			if reverse {
				first, second = b, a
			}
			one := OfflineImportPlan{ID: "first", CapturedAt: capture, Recipients: []OfflineRecipient{{first.Recipient, home}}, Chats: []OfflineChat{first}}
			if _, err := s.ImportOffline(ctx, one, offlineExclude); err != nil {
				t.Fatal(err)
			}
			two := OfflineImportPlan{ID: "second", CapturedAt: capture, Recipients: []OfflineRecipient{{second.Recipient, home}}, Chats: []OfflineChat{second}, Tombstones: []string{"second-tomb"}}
			if _, err := s.ImportOffline(ctx, two, offlineExclude); !errors.Is(err, ErrImportConflict) {
				t.Fatal("existing address collision accepted", err)
			}
			if list, err := s.ListChats(ctx, "", 10); err != nil || len(list) != 1 || list[0].ID != first.Chat.ID {
				t.Fatal(list, err)
			}
			if tomb, err := s.ChatTombstoned(ctx, "second-tomb"); err != nil || tomb {
				t.Fatal(tomb, err)
			}
		})
	}
	s, _ := offlineFixtureStore(t)
	ctx := t.Context()
	home := t.TempDir()
	root := offlineChat("own-root", home, "own-root", false, 0)
	head := offlineChat("own-head", t.TempDir(), root.Chat.ID, true, 0)
	head.Parent = offlineEdge(root.Chat.ID, head.Chat.ID, 0)
	if _, err := s.ImportOffline(ctx, OfflineImportPlan{ID: "valid-own", CapturedAt: capture, Recipients: []OfflineRecipient{{root.Chat.ID, home}}, Chats: []OfflineChat{head, root}}, offlineExclude); err != nil {
		t.Fatal("valid root address refused", err)
	}
}

func TestOfflineImportStreamedSourceMetadataAndPinEvidence(t *testing.T) {
	s, root := offlineFixtureStore(t)
	ctx := t.Context()
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	home := t.TempDir()
	c := offlineChat("large-source", home, "", true, 0)
	rawChat := bytes.Repeat([]byte{0, 255, 42}, ChunkBytes+11)
	rawRecycle := bytes.Repeat([]byte{3, 4, 255, 0}, ChunkBytes+2)
	open := func(data []byte) OfflineMetadataReader {
		return func(context.Context) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	}
	c.LegacyMetadataReader = open(rawChat)
	c.Recycle = offlineRecycle(capture.Add(-time.Hour))
	c.Recycle.SourceMetadata = nil
	c.Recycle.SourceMetadataReader = open(rawRecycle)
	c.Recycle.PinsKnown = false
	p := OfflineImportPlan{ID: "streamed", CapturedAt: capture, Chats: []OfflineChat{c}}
	if _, err := s.ImportOffline(ctx, p, offlineExclude); !errors.Is(err, ErrImportRecyclePins) {
		t.Fatal("unknown pin snapshot accepted", err)
	}
	if _, err := s.RecycleEntry(ctx, c.Chat.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("unknown pins published", err)
	}
	c.Recycle.PinsKnown = true
	p.Chats[0] = c
	broken := p
	broken.Chats = append([]OfflineChat(nil), p.Chats...)
	broken.Chats[0].LegacyMetadataReader = func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(io.MultiReader(bytes.NewReader(rawChat), failedReader{})), nil
	}
	if _, err := s.ImportOffline(ctx, broken, offlineExclude); err == nil {
		t.Fatal("failed metadata reader accepted")
	}
	if _, err := s.RecycleEntry(ctx, c.Chat.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("source read failure published recycle", err)
	}
	var partial int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM imported_chat_source_chunks`).Scan(&partial); err != nil || partial != 0 {
		t.Fatal("source read rollback leaked chunks", partial, err)
	}
	if _, err := s.ImportOffline(ctx, p, offlineExclude); err != nil {
		t.Fatal(err)
	}
	if r, err := s.ImportOffline(ctx, p, offlineExclude); err != nil || !r.Repeated {
		t.Fatal(r, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	entry, err := s.RecycleEntry(ctx, c.Chat.ID)
	if err != nil || !entry.PinsSaved {
		t.Fatal(entry, err)
	}
	pins, err := s.RecyclePins(ctx, c.Chat.ID, entry.Token, "", 0, 32)
	if err != nil || len(pins) != 0 {
		t.Fatal("verified empty pins changed", pins, err)
	}
	src, ok, err := s.ImportedChatSource(ctx, c.Chat.ID)
	if err != nil || !ok || len(src.LegacyMetadata) != 0 || len(src.RecycleMetadata) != 0 || src.LegacyMetadataBytes != int64(len(rawChat)) || src.RecycleMetadataBytes != int64(len(rawRecycle)) {
		t.Fatal(src, ok, err)
	}
	for _, test := range []struct {
		kind string
		want []byte
	}{{"chat", rawChat}, {"recycle", rawRecycle}} {
		var out bytes.Buffer
		var offset int64
		for {
			part, err := s.ReadImportedChatSourceMetadata(ctx, c.Chat.ID, test.kind, offset)
			if err != nil {
				t.Fatal(err)
			}
			if len(part.Bytes) > ChunkBytes {
				t.Fatal("range exceeded bound")
			}
			out.Write(part.Bytes)
			if part.Done {
				break
			}
			if part.Next <= offset {
				t.Fatal("range stalled")
			}
			offset = part.Next
		}
		if !bytes.Equal(out.Bytes(), test.want) {
			t.Fatal("opaque source bytes changed")
		}
		if _, err := s.ReadImportedChatSourceMetadata(ctx, c.Chat.ID, test.kind, int64(len(test.want))+1); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	changed := p
	changed.Chats = append([]OfflineChat(nil), p.Chats...)
	changed.Chats[0].LegacyMetadataReader = open(append(append([]byte(nil), rawChat...), 1))
	if _, err := s.ImportOffline(ctx, changed, offlineExclude); !errors.Is(err, ErrImportConflict) {
		t.Fatal("changed stream accepted", err)
	}
	if err := s.BeginRecycleFinalization(ctx, c.Chat.ID, entry.Token, RecycleDeleteNow, capture); err != nil {
		t.Fatal(err)
	}
	recordInventedNativeResults(t, s, entry)
	finishRecycleMetadata(t, s, entry)
	for i := 0; i < 30; i++ {
		done, err := s.ReclaimHistoryBatch(ctx, DeletionIdentity{ChatID: c.Chat.ID, Generation: c.Chat.Generation})
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		if i == 29 {
			t.Fatal("stream cleanup did not finish")
		}
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM imported_chat_source_chunks`).Scan(&count); err != nil || count != 0 {
		t.Fatal("stream cleanup leaked chunks", count, err)
	}
}

func TestOfflineImportRetryRefusesDifferentEventAndAttachmentIdentity(t *testing.T) {
	s, _ := offlineFixtureStore(t)
	ctx := t.Context()
	c := offlineChat("retry-id", t.TempDir(), "", true, 1)
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p := OfflineImportPlan{ID: "stable-ids", CapturedAt: capture, Chats: []OfflineChat{c}}
	if _, err := s.ImportOffline(ctx, p, offlineExclude); err != nil {
		t.Fatal(err)
	}
	for _, changeAttachment := range []bool{false, true} {
		changed := c
		changed.Attachments = append([]OfflineAttachment(nil), c.Attachments...)
		event := "changed-event"
		if changeAttachment {
			changed.Chat.ActiveSessionID = "changed-attachment"
			changed.Attachments[0].Session.ID = changed.Chat.ActiveSessionID
			event = "event-1"
		}
		changed.ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
			return yield(OfflineMessage{Seq: 1, Complete: true, Input: MessageInput{ChatID: c.Chat.ID, SessionID: changed.Chat.ActiveSessionID, EventID: event, Role: "agent", Metadata: json.RawMessage(`{"unknown" : [1,2]}`), Text: strings.NewReader(c.Chat.ID + " row 1")}})
		}
		p.Chats = []OfflineChat{changed}
		if _, err := s.ImportOffline(ctx, p, offlineExclude); !errors.Is(err, ErrImportConflict) {
			t.Fatal("changed identity retry accepted", err)
		}
	}
	rows, err := s.ReadMessages(ctx, c.Chat.ID, 0, 1)
	if err != nil || len(rows.Messages) != 1 || rows.Messages[0].EventID != "event-1" || rows.Messages[0].SessionID != c.Chat.ActiveSessionID {
		t.Fatal(rows, err)
	}
}

type terminalMetadataReader struct {
	remaining []byte
	terminal  error
	closed    *bool
}

func (r *terminalMetadataReader) Read(p []byte) (int, error) {
	if len(r.remaining) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.remaining)
	r.remaining = r.remaining[n:]
	if len(r.remaining) == 0 {
		return n, r.terminal
	}
	return n, nil
}
func (r *terminalMetadataReader) Close() error { *r.closed = true; return nil }

func TestOfflineImportMetadataPreservesTerminalReaderErrors(t *testing.T) {
	terminal := errors.New("invented terminal source error")
	for _, kind := range []string{"chat", "recycle"} {
		for _, scenario := range []struct {
			name     string
			length   int
			terminal error
			fail     bool
		}{
			{"clean short EOF", 17, io.EOF, false},
			{"clean full EOF", ChunkBytes, io.EOF, false},
			{"explicit short truncation", 17, io.ErrUnexpectedEOF, true},
			{"explicit truncation after a complete chunk", ChunkBytes + 17, io.ErrUnexpectedEOF, true},
			{"full chunk with terminal error", ChunkBytes, terminal, true},
		} {
			t.Run(kind+"/"+scenario.name, func(t *testing.T) {
				s, _ := offlineFixtureStore(t)
				ctx := t.Context()
				capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
				c := offlineChat("terminal-source", t.TempDir(), "", true, 0)
				data := bytes.Repeat([]byte{71}, scenario.length)
				closed := false
				reader := func(context.Context) (io.ReadCloser, error) {
					return &terminalMetadataReader{remaining: data, terminal: scenario.terminal, closed: &closed}, nil
				}
				installReader := func(c *OfflineChat, reader OfflineMetadataReader) {
					if kind == "chat" {
						c.LegacyMetadataReader = reader
					} else {
						c.Recycle = offlineRecycle(capture.Add(-time.Hour))
						c.Recycle.SourceMetadata = nil
						c.Recycle.SourceMetadataReader = reader
					}
				}
				installReader(&c, reader)
				p := OfflineImportPlan{ID: "terminal-check", CapturedAt: capture, Chats: []OfflineChat{c}, Tombstones: []string{"terminal-tomb"}}
				result, err := s.ImportOffline(ctx, p, offlineExclude)
				if !closed {
					t.Fatal("metadata reader not closed")
				}
				if scenario.fail {
					if !errors.Is(err, scenario.terminal) {
						t.Fatalf("source error lost: %v", err)
					}
					for _, table := range []string{"chats", "provider_sessions", "chat_tombstones", "chat_recycle", "imported_chat_evidence", "imported_chat_source_streams", "imported_chat_source_chunks", "offline_import_receipts"} {
						var n int
						if e := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); e != nil || n != 0 {
							t.Fatalf("rollback leaked %s: %d %v", table, n, e)
						}
					}
					closed = false
					installReader(&c, func(context.Context) (io.ReadCloser, error) {
						return &terminalMetadataReader{remaining: data, terminal: io.EOF, closed: &closed}, nil
					})
					p.Chats[0] = c
					result, err = s.ImportOffline(ctx, p, offlineExclude)
					if !closed {
						t.Fatal("retry reader not closed")
					}
				}
				if err != nil || result.Repeated {
					t.Fatal("clean EOF import failed", result, err)
				}
				var got bytes.Buffer
				var offset int64
				for {
					part, e := s.ReadImportedChatSourceMetadata(ctx, c.Chat.ID, kind, offset)
					if e != nil {
						t.Fatal(e)
					}
					got.Write(part.Bytes)
					if part.Done {
						break
					}
					offset = part.Next
				}
				if !bytes.Equal(got.Bytes(), data) {
					t.Fatal("clean metadata changed")
				}
				closed = false
				retry, err := s.ImportOffline(ctx, p, offlineExclude)
				if err != nil || !retry.Repeated || !closed {
					t.Fatal("exact retry failed", retry, err, closed)
				}
			})
		}
	}
}

func TestOfflineImportedSourceErasureUsesBoundedChunkPhase(t *testing.T) {
	s, _ := offlineFixtureStore(t)
	ctx := t.Context()
	capture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := offlineChat("bounded-source", t.TempDir(), "", true, 0)
	c.Recycle = offlineRecycle(capture.Add(-time.Hour))
	c.LegacyMetadataReader = func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(io.LimitReader(repeatDeletionByte{}, 33*ChunkBytes)), nil
	}
	p := OfflineImportPlan{ID: "bounded-source", CapturedAt: capture, Chats: []OfflineChat{c}}
	if _, err := s.ImportOffline(ctx, p, offlineExclude); err != nil {
		t.Fatal(err)
	}
	entry, err := s.RecycleEntry(ctx, c.Chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.BeginRecycleFinalization(ctx, c.Chat.ID, entry.Token, RecycleDeleteNow, capture); err != nil {
		t.Fatal(err)
	}
	recordInventedNativeResults(t, s, entry)
	finishRecycleMetadata(t, s, entry)
	n, err := s.deleteChatBatch(ctx, c.Chat.ID, c.Chat.Generation, len(deleteStatements)-1)
	if err != nil || n != 16 {
		t.Fatal("source chunk bound changed", n, err)
	}
	var remaining int
	if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM imported_chat_source_chunks WHERE chat_id=?`, c.Chat.ID).Scan(&remaining); err != nil || remaining != 17 {
		t.Fatal(remaining, err)
	}
	for i := 0; i < 30; i++ {
		done, err := s.ReclaimHistoryBatch(ctx, DeletionIdentity{ChatID: c.Chat.ID, Generation: c.Chat.Generation})
		if err != nil {
			t.Fatal(err)
		}
		if done {
			return
		}
	}
	t.Fatal("source cleanup did not finish")
}

func TestOfflineImportProviderSwitchBoundaryUsesExistingFence(t *testing.T) {
	s, _ := offlineFixtureStore(t)
	ctx := t.Context()
	home := t.TempDir()
	parent := offlineChat("old-stage", home, "", false, 3)
	child := offlineChat("new-stage", t.TempDir(), parent.Chat.ID, true, 2)
	child.Parent = offlineEdge(parent.Chat.ID, child.Chat.ID, 2)
	picture := []byte("invented repeated parent picture")
	parent.ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
		for i, text := range []string{"Parent first", "Parent second", "Parent later append"} {
			m := OfflineMessage{Seq: int64(i + 1), Complete: true, Input: MessageInput{ChatID: parent.Chat.ID, SessionID: parent.Chat.ActiveSessionID, EventID: fmt.Sprint(i + 1), Role: "agent", Text: strings.NewReader(text), Metadata: json.RawMessage(`{"saved":true}`)}}
			if i == 1 {
				m.Pictures = []OfflinePicture{{MediaType: "image/png", Reader: bytes.NewReader(picture)}, {MediaType: "image/png", Reader: bytes.NewReader(picture)}}
			}
			if err := yield(m); err != nil {
				return err
			}
		}
		return nil
	}
	child.ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
		for i, row := range []struct{ role, text string }{{"provider_switch", "Invented switch boundary"}, {"you", "Child own prompt"}} {
			if err := yield(OfflineMessage{Seq: int64(i + 1), Complete: true, Input: MessageInput{ChatID: child.Chat.ID, SessionID: child.Chat.ActiveSessionID, EventID: fmt.Sprint(i + 1), Role: row.role, Text: strings.NewReader(row.text), Metadata: json.RawMessage(`{"source":"invented child snapshot"}`)}}); err != nil {
				return err
			}
		}
		return nil
	}
	p := OfflineImportPlan{ID: "boundary", CapturedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Chats: []OfflineChat{child, parent}}
	if _, err := s.ImportOffline(ctx, p, offlineExclude); err != nil {
		t.Fatal(err)
	}
	segments, err := s.HistorySegments(ctx, child.Chat.ID, 0)
	if err != nil || !reflect.DeepEqual(segments, []HistorySegment{{parent.Chat.ID, 2}, {child.Chat.ID, 2}}) {
		t.Fatal(segments, err)
	}
	enableTestDisplay(t, s)
	for _, id := range []string{parent.Chat.ID, child.Chat.ID} {
		batch, err := s.BackfillDisplayBatch(ctx, id)
		if err != nil || batch.Error != "" || batch.More {
			t.Fatal(batch, err)
		}
	}
	page, err := s.ReadDisplayHistory(ctx, child.Chat.ID, "", 64)
	if err != nil || !page.Complete || len(page.Items) != 4 {
		t.Fatal(page, err)
	}
	want := []string{"Parent first", "Parent second", "Invented switch boundary", "Child own prompt"}
	for i, item := range page.Items {
		if item.Text != want[i] {
			t.Fatalf("row %d=%q want %q", i, item.Text, want[i])
		}
	}
	if row := page.Items[2]; row.Role != "provider_switch" || row.ChatID != child.Chat.ID || row.Seq != 1 {
		t.Fatal(row)
	}
	images, _, err := s.HistoryPicturesBeforeAtFence(ctx, child.Chat.ID, MessageKey{parent.Chat.ID, 2}, 2, -1)
	if err != nil || len(images) != 2 || images[0].Hash != images[1].Hash || images[0].Position != 0 || images[1].Position != 1 {
		t.Fatal(images, err)
	}
	if _, err := s.ReadHistoryTextAtFence(ctx, child.Chat.ID, MessageKey{parent.Chat.ID, 3}, 2, "text", 0); err == nil {
		t.Fatal("post-fence append admitted")
	}
}

func TestOfflineImportMultipleHandoffSuffixesPreserveThreeStageView(t *testing.T) {
	s, root := offlineFixtureStore(t)
	ctx := t.Context()
	a := offlineChat("first-stage", t.TempDir(), "", false, 3)
	b := offlineChat("second-stage", t.TempDir(), a.Chat.ID, false, 6)
	c := offlineChat("third-stage", t.TempDir(), a.Chat.ID, true, 2)
	b.Parent = offlineEdge(a.Chat.ID, b.Chat.ID, 2)
	c.Parent = offlineEdge(b.Chat.ID, c.Chat.ID, 5)
	type savedRow struct {
		role, text, source string
		pictures           bool
	}
	first := []savedRow{{"agent", "Original first", "first-stage", false}, {"agent", "Original pictures", "first-stage", true}, {"agent", "Later first append", "first-stage", false}}
	second := []savedRow{{"limitation", "Invented non-text handoff notice", "first-stage", false}, {"limitation", "Invented artifact access notice", "first-stage", false}, {"tool", "Applet fixture\nStatus: completed\n\nInvented summary", "first-stage", false}, {"provider_switch", "Invented middle switch", "second-stage", false}, {"you", "Middle own message", "second-stage", false}, {"agent", "Later middle append", "second-stage", false}}
	third := []savedRow{{"provider_switch", "Invented final switch", "third-stage", false}, {"you", "Final own message", "third-stage", false}}
	attach := func(chat *OfflineChat, rows []savedRow) {
		chat.ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
			for i, row := range rows {
				raw := fmt.Sprintf(`{"provider":"fixture", "sessionId":%q}`, row.source)
				m := OfflineMessage{Seq: int64(i + 1), Complete: true, Input: MessageInput{ChatID: chat.Chat.ID, SessionID: chat.Chat.ActiveSessionID, EventID: fmt.Sprint(i + 1), Role: row.role, Text: strings.NewReader(row.text), Content: map[string]io.Reader{"legacy.raw": strings.NewReader(raw)}}}
				if row.pictures {
					m.Pictures = []OfflinePicture{{MediaType: "image/png", Reader: strings.NewReader("repeat")}, {MediaType: "image/png", Reader: strings.NewReader("repeat")}}
				}
				if err := yield(m); err != nil {
					return err
				}
			}
			return nil
		}
	}
	attach(&a, first)
	attach(&b, second)
	attach(&c, third)
	p := OfflineImportPlan{ID: "multi-suffix", CapturedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Chats: []OfflineChat{c, a, b}}
	if _, err := s.ImportOffline(ctx, p, offlineExclude); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	segments, err := s.HistorySegments(ctx, c.Chat.ID, 0)
	if err != nil || !reflect.DeepEqual(segments, []HistorySegment{{a.Chat.ID, 2}, {b.Chat.ID, 5}, {c.Chat.ID, 2}}) {
		t.Fatal(segments, err)
	}
	enableTestDisplay(t, s)
	for _, seg := range segments {
		data, err := s.BackfillDisplayBatch(ctx, seg.ChatID)
		if err != nil || data.More || data.Error != "" {
			t.Fatal(data, err)
		}
	}
	page, err := s.ReadDisplayHistory(ctx, c.Chat.ID, "", 64)
	if err != nil || !page.Complete || len(page.Items) != 9 {
		t.Fatal(page, err)
	}
	expected := append(append(append([]savedRow{}, first[:2]...), second[:5]...), third...)
	for i, item := range page.Items {
		want := expected[i]
		if item.Role != want.role {
			t.Fatalf("row %d role %s want %s", i, item.Role, want.role)
		}
		text, err := s.ReadHistoryTextAtFence(ctx, c.Chat.ID, item.MessageKey, item.Fence, "text", 0)
		if err != nil || text.Text != want.text {
			t.Fatal(i, text, err)
		}
		raw, err := s.ReadHistoryTextAtFence(ctx, c.Chat.ID, item.MessageKey, item.Fence, "legacy.raw", 0)
		if err != nil || raw.Text != fmt.Sprintf(`{"provider":"fixture", "sessionId":%q}`, want.source) {
			t.Fatal(i, raw, err)
		}
	}
	images, _, err := s.HistoryPicturesBeforeAtFence(ctx, c.Chat.ID, MessageKey{a.Chat.ID, 2}, 2, -1)
	if err != nil || len(images) != 2 || images[0].Hash != images[1].Hash {
		t.Fatal(images, err)
	}
	for _, test := range []struct {
		id         string
		seq, fence int64
	}{{a.Chat.ID, 3, 2}, {b.Chat.ID, 6, 5}} {
		if _, err := s.ReadHistoryTextAtFence(ctx, c.Chat.ID, MessageKey{test.id, test.seq}, test.fence, "text", 0); err == nil {
			t.Fatal("later append admitted", test)
		}
	}
}

// A chat the source lists with its provider and no saved history is imported as
// a head with unavailable history. It has no transcript-derived records, and the
// active provider session with its native id is all it has.
func liveUnavailableChat(id, workspace string) OfflineChat {
	c := offlineChat(id, workspace, "", true, 0)
	c.Chat.HistoryUnavailable = true
	c.TranscriptWorkspace = ""
	c.ReadMessages = nil
	return c
}

func TestOfflineImportAdmitsLiveChatWithUnavailableHistory(t *testing.T) {
	s, _ := offlineFixtureStore(t)
	ctx := t.Context()
	c := liveUnavailableChat("listed:one", t.TempDir())
	plan := OfflineImportPlan{ID: "live-unavailable", CapturedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Chats: []OfflineChat{c}}
	if _, err := s.ImportOffline(ctx, plan, offlineExclude); err != nil {
		t.Fatal(err)
	}
	got, err := s.Chat(ctx, c.Chat.ID)
	if err != nil || !got.HistoryUnavailable || !got.Head {
		t.Fatalf("chat = %+v, %v", got, err)
	}
	src, imported, err := s.ImportedChatSource(ctx, c.Chat.ID)
	if err != nil || !imported || !src.HistoryUnavailable {
		t.Fatalf("source = %+v, %v, %v", src, imported, err)
	}
}

func TestOfflineImportRefusesLiveUnavailableChatThatHasAnythingElse(t *testing.T) {
	cases := map[string]func(c *OfflineChat, other *OfflineChat){
		"not a head":      func(c *OfflineChat, _ *OfflineChat) { c.Chat.Head = false },
		"a parent":        func(c *OfflineChat, o *OfflineChat) { c.Parent = offlineEdge(o.Chat.ID, c.Chat.ID, 0) },
		"messages":        func(c *OfflineChat, _ *OfflineChat) { c.MessageCount = 1 },
		"a reader":        func(c *OfflineChat, _ *OfflineChat) { c.ReadMessages = offlineChat("x", "", "", true, 0).ReadMessages },
		"a transcript":    func(c *OfflineChat, _ *OfflineChat) { c.TranscriptWorkspace = c.Chat.Workspace },
		"legacy metadata": func(c *OfflineChat, _ *OfflineChat) { c.LegacyMetadata = []byte(`{}`) },
		"no native id":    func(c *OfflineChat, _ *OfflineChat) { c.Attachments[0].Session.NativeID = "" },
		"no attachment":   func(c *OfflineChat, _ *OfflineChat) { c.Attachments = nil; c.Chat.ActiveSessionID = "" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s, _ := offlineFixtureStore(t)
			other := offlineChat("listed:other", t.TempDir(), "", true, 1)
			c := liveUnavailableChat("listed:one", t.TempDir())
			change(&c, &other)
			plan := OfflineImportPlan{ID: "refused", CapturedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Chats: []OfflineChat{c, other}}
			if _, err := s.ImportOffline(t.Context(), plan, offlineExclude); err == nil {
				t.Fatal("the plan was accepted")
			}
		})
	}
}

// An unavailable chat is still no source for a continuation.
func TestOfflineImportRefusesUnavailableChatAsContinuationSource(t *testing.T) {
	s, _ := offlineFixtureStore(t)
	a := liveUnavailableChat("listed:source", t.TempDir())
	a.Chat.Head = false
	b := offlineChat("listed:next", t.TempDir(), "", true, 0)
	b.Parent = offlineEdge(a.Chat.ID, b.Chat.ID, 0)
	plan := OfflineImportPlan{ID: "source", CapturedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Chats: []OfflineChat{a, b}}
	if _, err := s.ImportOffline(t.Context(), plan, offlineExclude); err == nil {
		t.Fatal("the plan was accepted")
	}
}
