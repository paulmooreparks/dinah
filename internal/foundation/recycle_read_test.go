package foundation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRetainedReadsAndDamage(t *testing.T) {
	s, root := offlineFixtureStore(t)
	ctx := t.Context()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a := offlineChat("retained-a", t.TempDir(), "", true, 2)
	b := offlineChat("retained-b", t.TempDir(), "", true, 1)
	a.Recycle = offlineRecycle(now)
	b.Recycle = offlineRecycle(now)
	body := strings.Repeat("雪", ChunkBytes/3+30)
	extra := strings.Repeat("typed", ChunkBytes/5+20)
	picture := []byte("invented repeated picture")
	digest := sha256.Sum256(picture)
	hash := hex.EncodeToString(digest[:])
	a.ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
		m := OfflineMessage{Seq: 1, Complete: true, Input: MessageInput{ChatID: a.Chat.ID, SessionID: a.Chat.ActiveSessionID, EventID: "event-one", Role: "agent", Kind: "notice", Metadata: json.RawMessage(`{"opaque":true}`), Text: strings.NewReader(body), Content: map[string]io.Reader{"legacy.raw": strings.NewReader(extra)}}}
		for i := 0; i < 33; i++ {
			m.Pictures = append(m.Pictures, OfflinePicture{MediaType: "image/png", Reader: bytes.NewReader(picture)})
		}
		if err := yield(m); err != nil {
			return err
		}
		return yield(OfflineMessage{Seq: 2, Input: MessageInput{ChatID: a.Chat.ID, SessionID: a.Chat.ActiveSessionID, EventID: "event-two", Role: "you", Text: strings.NewReader("unfinished")}})
	}
	if _, err := s.ImportOffline(ctx, OfflineImportPlan{ID: "retained-read-fixture", CapturedAt: now, Chats: []OfflineChat{a, b}}, offlineExclude); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var err error
	s, err = Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	entry, err := s.RecycleEntry(ctx, a.Chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.RecycleEntry(ctx, b.Chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	key := MessageKey{ChatID: entry.ChatID, Seq: 1}
	observer, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	var versionBefore, versionAfter int
	if err := observer.QueryRowContext(ctx, "PRAGMA data_version").Scan(&versionBefore); err != nil {
		t.Fatal(err)
	}
	// Compare independently known content using only the public read methods.
	verify := func() error {
		var count int
		err := s.WalkRecycleMessages(ctx, entry.ChatID, entry.Token, 0, func(m Message) error {
			count++
			if m.Seq == 2 {
				if m.Complete || m.EventID != "event-two" || m.Role != "you" {
					return ErrInvalid
				}
				return nil
			}
			if m.MessageKey != key || m.SessionID != a.Chat.ActiveSessionID || m.EventID != "event-one" || m.Role != "agent" || m.Kind != "notice" || m.Time != "" || !m.Complete || m.TextBytes != int64(len(body)) || string(m.Metadata) != `{"opaque":true}` {
				return ErrInvalid
			}
			kinds, err := s.RecycleContentKinds(ctx, key, entry.Token)
			if err != nil || !reflect.DeepEqual(kinds, []string{"legacy.raw", "text"}) {
				return errors.Join(ErrInvalid, err)
			}
			for kind, expected := range map[string]string{"text": body, "legacy.raw": extra} {
				var got strings.Builder
				if err := s.WriteRecycleText(ctx, key, entry.Token, kind, &got); err != nil {
					return err
				}
				if got.String() != expected {
					return ErrInvalid
				}
			}
			after := int64(-1)
			for {
				page, err := s.RecyclePictures(ctx, key, entry.Token, after)
				if err != nil {
					return err
				}
				if len(page) == 0 {
					break
				}
				if len(page) > 32 {
					return ErrInvalid
				}
				for _, p := range page {
					if p.Position != after+1 || p.Hash != hash || p.MediaType != "image/png" {
						return ErrInvalid
					}
					after = p.Position
					f, err := s.OpenRecyclePicture(ctx, key, entry.Token, p.Hash)
					if err != nil {
						return err
					}
					h := sha256.New()
					_, err = io.Copy(h, f)
					if err = errors.Join(err, f.Close()); err != nil {
						return err
					}
					if hex.EncodeToString(h.Sum(nil)) != p.Hash {
						return ErrInvalid
					}
				}
			}
			if after != 32 {
				return ErrInvalid
			}
			return nil
		})
		if err == nil && count != 2 {
			return ErrInvalid
		}
		return err
	}
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	first, err := s.ReadRecycleText(ctx, key, entry.Token, "text", 0)
	if err != nil || first.Done || len(first.Text) > ChunkBytes || first.Next != int64(len(first.Text)) {
		t.Fatal(first.Next, first.Done, err)
	}
	last, err := s.ReadRecycleText(ctx, key, entry.Token, "text", first.Next)
	if err != nil || !last.Done || first.Text+last.Text != body || last.Next != int64(len(body)) {
		t.Fatal(last.Next, last.Done, err)
	}
	var seen []int64
	if err := s.WalkRecycleMessageRange(ctx, entry.ChatID, entry.Token, 1, 2, func(m Message) error { seen = append(seen, m.Seq); return nil }); err != nil || !reflect.DeepEqual(seen, []int64{2}) {
		t.Fatal(seen, err)
	}
	checkToken := func(token string) {
		t.Helper()
		var sink bytes.Buffer
		_, rangeErr := s.ReadRecycleText(ctx, key, token, "text", ChunkBytes)
		_, kindsErr := s.RecycleContentKinds(ctx, key, token)
		_, picturesErr := s.RecyclePictures(ctx, key, token, -1)
		file, openErr := s.OpenRecyclePicture(ctx, key, token, hash)
		if file != nil {
			file.Close()
			t.Fatal("unauthorized file")
		}
		for _, e := range []error{rangeErr, kindsErr, picturesErr, openErr, s.WriteRecycleText(ctx, key, token, "text", &sink), s.WalkRecycleMessages(ctx, entry.ChatID, token, 0, func(Message) error { t.Fatal("unauthorized visitor"); return nil }), s.WalkRecycleMessageRange(ctx, entry.ChatID, token, 9, 9, func(Message) error { return nil })} {
			if !errors.Is(e, ErrRecycleChanged) {
				t.Fatal("wrong token error", e)
			}
		}
		if sink.Len() != 0 {
			t.Fatal("unauthorized output")
		}
	}
	checkToken("")
	checkToken("wrong")
	checkToken(other.Token)
	if err := s.WalkMessages(ctx, entry.ChatID, 0, func(Message) error { t.Fatal("ordinary visitor"); return nil }); err == nil {
		t.Fatal("ordinary walk exposed retained chat")
	}
	if _, err := s.Pictures(ctx, key, -1); err == nil {
		t.Fatal("ordinary pictures exposed retained chat")
	}
	if _, err := s.ReadText(ctx, key, "text", 0); err == nil {
		t.Fatal("ordinary range exposed retained chat")
	}
	if err := s.WriteText(ctx, key, "text", io.Discard); err == nil {
		t.Fatal("ordinary stream exposed retained chat")
	}
	path := filepath.Join(root, "pictures", hash)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := verify(); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing payload escaped verification", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("read repaired missing payload", err)
	}
	bad := []byte("invented damaged payload")
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if err := verify(); !errors.Is(err, ErrInvalid) {
		t.Fatal("altered payload escaped verification", err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, bad) {
		t.Fatal("read changed damaged payload", err)
	}
	if err := os.WriteFile(path, picture, 0600); err != nil {
		t.Fatal(err)
	}
	if err := observer.QueryRowContext(ctx, "PRAGMA data_version").Scan(&versionAfter); err != nil || versionBefore != versionAfter {
		t.Fatal("read committed a database change", versionBefore, versionAfter, err)
	}
	if got, err := s.RecycleEntry(ctx, entry.ChatID); err != nil || got != entry {
		t.Fatal("read altered the bin", got, err)
	}
	visits := 0
	err = s.WalkRecycleMessages(ctx, entry.ChatID, entry.Token, 0, func(Message) error {
		visits++
		return s.AdvanceRecycle(ctx, entry.ChatID, entry.Token, "retained", "restoring", now)
	})
	if visits != 1 || !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("walk admitted rows after token invalidation", visits, err)
	}
	checkToken(entry.Token)
	if err := s.AdvanceRecycle(ctx, entry.ChatID, entry.Token, "restoring", "restored_cleanup", now); err != nil {
		t.Fatal(err)
	}
	checkToken(entry.Token)
	if err := s.PublishRecycleRestore(ctx, entry.ChatID, entry.Token, now); err != nil {
		t.Fatal(err)
	}
	checkToken(entry.Token)
	again, err := s.BeginRecycle(ctx, entry.ChatID, entry.Generation+1, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AdvanceRecycle(ctx, again.ChatID, again.Token, "retaining", "retained", now); err != nil {
		t.Fatal(err)
	}
	checkToken(entry.Token)
	if err := s.BeginRecycleFinalization(ctx, again.ChatID, again.Token, RecycleDeleteNow, now); err != nil {
		t.Fatal(err)
	}
	checkToken(again.Token)
	if err := s.RecordRecycleNativeResult(ctx, again.ChatID, again.Token, a.Chat.ActiveSessionID, RecycleNativeResult{Deletion: "supported"}); err != nil {
		t.Fatal(err)
	}
	for {
		done, err := s.FinalizeRecycleBatch(ctx, again.ChatID, again.Token)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	checkToken(again.Token)
}

func TestRetainedReadsRejectMissingRowsAndChunks(t *testing.T) {
	for _, damage := range []string{"row", "text", "typed-gap"} {
		t.Run(damage, func(t *testing.T) {
			s, _ := offlineFixtureStore(t)
			ctx := t.Context()
			now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			a := offlineChat("retained-damage", t.TempDir(), "", true, 1)
			a.Recycle = offlineRecycle(now)
			a.ReadMessages = func(_ context.Context, yield func(OfflineMessage) error) error {
				return yield(OfflineMessage{Seq: 1, Complete: true, Input: MessageInput{ChatID: a.Chat.ID, SessionID: a.Chat.ActiveSessionID, EventID: "event", Role: "agent", Text: strings.NewReader("original"), Content: map[string]io.Reader{"legacy.raw": strings.NewReader(strings.Repeat("x", ChunkBytes*3))}}})
			}
			if _, err := s.ImportOffline(ctx, OfflineImportPlan{ID: "retained-damage", CapturedAt: now, Chats: []OfflineChat{a}}, offlineExclude); err != nil {
				t.Fatal(err)
			}
			e, err := s.RecycleEntry(ctx, a.Chat.ID)
			if err != nil {
				t.Fatal(err)
			}
			key := MessageKey{ChatID: a.Chat.ID, Seq: 1}
			switch damage {
			case "row":
				if _, err := s.db.Exec("DELETE FROM message_text WHERE chat_id=?", key.ChatID); err != nil {
					t.Fatal(err)
				}
				if _, err := s.db.Exec("DELETE FROM messages WHERE chat_id=?", key.ChatID); err != nil {
					t.Fatal(err)
				}
				err = s.WalkRecycleMessages(ctx, key.ChatID, e.Token, 0, func(Message) error { t.Fatal("unexpected visitor"); return nil })
			case "text":
				if _, err := s.db.Exec("DELETE FROM message_text WHERE chat_id=? AND kind='text'", key.ChatID); err != nil {
					t.Fatal(err)
				}
				err = s.WriteRecycleText(ctx, key, e.Token, "text", io.Discard)
			case "typed-gap":
				if _, err := s.db.Exec("DELETE FROM message_text WHERE chat_id=? AND kind='legacy.raw' AND chunk_no=1", key.ChatID); err != nil {
					t.Fatal(err)
				}
				err = s.WriteRecycleText(ctx, key, e.Token, "legacy.raw", io.Discard)
			}
			if !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatal("damage read as complete", err)
			}
			if got, err := s.RecycleEntry(ctx, key.ChatID); err != nil || got != e {
				t.Fatal("read changed bin", got, err)
			}
		})
	}
}
