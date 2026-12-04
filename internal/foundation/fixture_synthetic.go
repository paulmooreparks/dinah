//go:build foundationfixtures

package foundation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const FixtureMessageCount = 80000
const fixtureGiantPattern = "synthetic αβ😀 <text> & quotes\"\n"

type FixtureSyntheticReport struct {
	ChatID         string     `json:"chatId"`
	SessionID      string     `json:"sessionId"`
	Count          int        `json:"count"`
	First          MessageKey `json:"first"`
	Last           MessageKey `json:"last"`
	Bytes          int64      `json:"bytes,string"`
	ElapsedSeconds float64    `json:"elapsedSeconds"`
}

// FixtureMessageText is an independent small-message oracle. A paged result can
// be verified by ordinal without retaining the full 80,000-message history.
func FixtureMessageText(ordinal int) string {
	return fmt.Sprintf("Invented message %08d\nValue=fixture-%08d\nUnicode αβ😀; escaped <>&\"\\\n", ordinal, ordinal*37)
}

func FixtureLoadSyntheticMessages(ctx context.Context, store FixtureStore, workspace string, count int) (report FixtureSyntheticReport, err error) {
	start := time.Now()
	defer func() { report.ElapsedSeconds = time.Since(start).Seconds() }()
	if count <= 0 {
		return report, errors.New("fixture message count must be positive")
	}
	chat, err := store.CreateChat(ctx, Chat{ID: "fixture-ordered-messages", Workspace: workspace, Title: "Synthetic ordered messages"})
	if err != nil {
		return report, err
	}
	report.ChatID, report.SessionID = chat.ID, chat.ID+"-session"
	if err = store.AttachSession(ctx, ProviderSession{ID: report.SessionID, ChatID: chat.ID, Provider: "fixture", NativeID: "invented"}); err != nil {
		return report, err
	}
	for i := 1; i <= count; i++ {
		text := FixtureMessageText(i)
		role := "you"
		if i%2 == 0 {
			role = "agent"
		}
		metadata, _ := json.Marshal(struct {
			Ordinal int `json:"ordinal"`
		}{i})
		key, err := store.AppendMessage(ctx, MessageInput{ChatID: chat.ID, SessionID: report.SessionID, EventID: fmt.Sprintf("synthetic-%08d", i), Role: role, Kind: "text", Metadata: metadata, Text: strings.NewReader(text)})
		if err != nil {
			return report, err
		}
		if i == 1 {
			report.First = key
		}
		report.Last = key
		report.Count++
		report.Bytes += int64(len(text))
	}
	return report, nil
}

type fixturePatternReader struct {
	remaining int64
	offset    int
}

func (r *fixturePatternReader) Read(b []byte) (int, error) {
	if r.remaining == 0 {
		return 0, io.EOF
	}
	n := int(min(int64(len(b)), r.remaining))
	for i := 0; i < n; i++ {
		b[i] = fixtureGiantPattern[r.offset]
		r.offset = (r.offset + 1) % len(fixtureGiantPattern)
	}
	r.remaining -= int64(n)
	return n, nil
}

// FixtureGiantText returns an exact byte count with valid UTF-8 at EOF. Reader
// boundaries may split scalars, which the append API must handle itself.
func FixtureGiantText(bytes int64) (io.Reader, error) {
	if bytes < 0 {
		return nil, errors.New("negative giant fixture size")
	}
	whole := bytes / int64(len(fixtureGiantPattern)) * int64(len(fixtureGiantPattern))
	return io.MultiReader(&fixturePatternReader{remaining: whole}, strings.NewReader(strings.Repeat("z", int(bytes-whole)))), nil
}

// FixtureStructuredText produces valid large JSON using bounded plain-text
// readers. It does not introduce a persisted framing or object format.
func FixtureStructuredText(bytes int64) (io.Reader, error) {
	const prefix = `{"fixture":"`
	const suffix = `"}`
	if bytes < int64(len(prefix)+len(suffix)) {
		return nil, errors.New("structured fixture is too small")
	}
	body := io.LimitReader(fixtureASCIIReader{}, bytes-int64(len(prefix)+len(suffix)))
	return io.MultiReader(strings.NewReader(prefix), body, strings.NewReader(suffix)), nil
}

type fixtureASCIIReader struct{}

func (fixtureASCIIReader) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = 'x'
	}
	return len(b), nil
}

type FixtureGiantReport struct {
	ChatID         string     `json:"chatId"`
	Key            MessageKey `json:"key"`
	TextBytes      int64      `json:"textBytes,string"`
	TypedBytes     int64      `json:"typedBytes,string"`
	ElapsedSeconds float64    `json:"elapsedSeconds"`
}

func FixtureLoadGiantFields(ctx context.Context, store FixtureStore, workspace string, textBytes, typedBytes int64) (report FixtureGiantReport, err error) {
	start := time.Now()
	defer func() { report.ElapsedSeconds = time.Since(start).Seconds() }()
	text, err := FixtureGiantText(textBytes)
	if err != nil {
		return report, err
	}
	input, err := FixtureStructuredText(typedBytes)
	if err != nil {
		return report, err
	}
	output, err := FixtureGiantText(typedBytes)
	if err != nil {
		return report, err
	}
	metadata, err := FixtureStructuredText(typedBytes)
	if err != nil {
		return report, err
	}
	chat, err := store.CreateChat(ctx, Chat{ID: "fixture-giant-fields", Workspace: workspace, Title: "Synthetic giant fields"})
	if err != nil {
		return report, err
	}
	sessionID := chat.ID + "-session"
	if err = store.AttachSession(ctx, ProviderSession{ID: sessionID, ChatID: chat.ID, Provider: "fixture", NativeID: "invented"}); err != nil {
		return report, err
	}
	key, err := store.AppendMessage(ctx, MessageInput{ChatID: chat.ID, SessionID: sessionID, EventID: "synthetic-giant-fields", Role: "tool", Kind: "tool", Metadata: json.RawMessage(`{"fixture":"giant-fields"}`), Text: text, Content: map[string]io.Reader{"tool_input": input, "tool_output": output, "structured_metadata": metadata}})
	if err != nil {
		return report, err
	}
	return FixtureGiantReport{ChatID: chat.ID, Key: key, TextBytes: textBytes, TypedBytes: typedBytes, ElapsedSeconds: time.Since(start).Seconds()}, nil
}
