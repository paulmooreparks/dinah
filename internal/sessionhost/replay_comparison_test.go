package sessionhost

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestReplayComparisonMatchesNormalizedReference(t *testing.T) {
	texts := []string{"", " ", "alpha", "beta", "alpha\u2003beta", "\u3000alpha\u00a0beta", "a\t\n\v\f\rb", "a\xffb", "\xe2", "\x80\x83", "\xe2\x80\x83", "\xfe", "\n"}
	roles := []string{"you", "agent", "tool", "status", deliveredRole}
	makeRows := func(r *rand.Rand) []ConversationMessage {
		rows := make([]ConversationMessage, r.Intn(35))
		for i := range rows {
			rows[i] = ConversationMessage{Role: roles[r.Intn(len(roles))], Text: texts[r.Intn(len(texts))], ItemID: "invented"}
			if r.Intn(2) == 0 {
				rows[i].Delivered = &DeliveredMessage{Prompt: texts[r.Intn(len(texts))]}
			}
		}
		return rows
	}
	for seed := range 3000 {
		r := rand.New(rand.NewSource(int64(seed)))
		before, after := makeRows(r), makeRows(r)
		if seed%3 == 0 {
			after = before
		}
		got, ok := firstUnrepresented(before, after)
		want, wantOK := referenceReplayComparison(before, after)
		if ok != wantOK || !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: got %#v/%v want %#v/%v", seed, got, ok, want, wantOK)
		}
	}
	for _, tc := range []struct{ before, after []ConversationMessage }{
		{[]ConversationMessage{{Role: "agent", Text: "a\xe2"}, {Role: "status"}, {Role: "agent", Text: "\x80\x83b"}}, []ConversationMessage{{Role: "agent", Text: "a b"}}},
		{[]ConversationMessage{{Role: "agent", Text: "\xff"}}, []ConversationMessage{{Role: "agent", Text: "\xfe"}}},
		{[]ConversationMessage{{Role: "you", Text: "a"}, {Role: "status"}, {Role: "you", Text: "b"}}, []ConversationMessage{{Role: "you", Text: "a\u00a0b"}}},
		{[]ConversationMessage{{Role: "you", Text: "old"}, {Role: "agent", Text: "old"}, {Role: "tool", Text: "kept"}}, []ConversationMessage{{Role: "tool", Text: "kept"}}},
	} {
		got, ok := firstUnrepresented(tc.before, tc.after)
		want, wantOK := referenceReplayComparison(tc.before, tc.after)
		if ok != wantOK || !reflect.DeepEqual(got, want) {
			t.Fatalf("boundary mismatch: got %#v/%v want %#v/%v", got, ok, want, wantOK)
		}
	}
}
func TestRepresentedReplayComparisonDoesNotAllocate(t *testing.T) {
	text := strings.Repeat("invented tool text ", 2048)
	saved := []ConversationMessage{{Role: "you", Text: "prompt"}, {Role: "tool", Text: text}, {Role: "agent", Text: "reply"}}
	if allocs := testing.AllocsPerRun(100, func() {
		if !ReplayRepresented(saved, saved) {
			panic("comparison changed")
		}
	}); allocs != 0 {
		t.Fatalf("represented comparison allocated %v times", allocs)
	}
}

func BenchmarkReplayComparison(b *testing.B) {
	messages := make([]ConversationMessage, 0, 6000)
	for range 2000 {
		messages = append(messages, ConversationMessage{Role: "you", Text: "invented prompt"}, ConversationMessage{Role: "tool", Text: strings.Repeat("invented tool output ", 200)}, ConversationMessage{Role: "agent", Text: "invented reply"})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if !ReplayRepresented(messages, messages) {
			b.Fatal("represented replay changed")
		}
	}
}
func referenceReplayComparison(saved, replayed []ConversationMessage) (ConversationMessage, bool) {
	normalize := func(messages []ConversationMessage) []ConversationMessage {
		var out []ConversationMessage
		for _, m := range messages {
			if m.Role == deliveredRole {
				prompt, ok := promptPart(m)
				if !ok {
					continue
				}
				m = ConversationMessage{Role: "you", Text: prompt}
			}
			if m.Role != "you" && m.Role != "agent" && m.Role != "tool" {
				continue
			}
			last := len(out) - 1
			if last >= 0 && out[last].Role == m.Role && m.Role != "tool" {
				separator := ""
				if m.Role == "you" {
					separator = "\n\n"
				}
				out[last].Text += separator + m.Text
			} else {
				out = append(out, m)
			}
		}
		for i := range out {
			out[i].Text = strings.Join(strings.Fields(out[i].Text), " ")
		}
		return out
	}
	before, after := normalize(saved), normalize(replayed)
	at := 0
	for _, m := range before {
		if at < len(after) && m.Role == after[at].Role && m.Text == after[at].Text {
			at++
		}
	}
	if at < len(after) {
		return after[at], false
	}
	return ConversationMessage{}, true
}

func TestNormalizedReplayFallbackDoesNotAllocate(t *testing.T) {
	text := strings.Repeat("invented tool text ", 2048)
	before := []ConversationMessage{{Role: "you", Text: "prompt"}, {Role: "tool", Text: text}, {Role: "agent", Text: "a\xe2"}, {Role: "agent", Text: "\x80\x83b"}}
	after := []ConversationMessage{{Role: "you", Text: "prompt"}, {Role: "tool", Text: strings.ReplaceAll(text, " ", "\t ")}, {Role: "agent", Text: "a b"}}
	if n := testing.AllocsPerRun(10, func() {
		if !ReplayRepresented(before, after) {
			panic("fallback mismatch")
		}
	}); n != 0 {
		t.Fatalf("normalized fallback allocated %v times", n)
	}
}
