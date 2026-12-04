package agents

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestHandoffBytePagesPreserveLongUTF8AndEncodedBudget(t *testing.T) {
	text := strings.Repeat("<\"\x00😀界", 32768)
	r := strings.NewReader(text)
	var out strings.Builder
	for offset := int64(0); offset < int64(len(text)); {
		p, err := ReadHandoffPage(t.Context(), r, int64(len(text)), offset, HandoffPageBytes)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(p)
		if len(data) > HandoffPageBytes || !utf8.ValidString(p.Text) || p.NextOffset <= offset || p.Offset != offset {
			t.Fatal("invalid resumable encoded page")
		}
		out.WriteString(p.Text)
		offset = p.NextOffset
	}
	if out.String() != text {
		t.Fatal("byte paging lost or duplicated long-line bytes")
	}
	for _, offset := range []int64{-1, 3} {
		if _, err := ReadHandoffPage(t.Context(), strings.NewReader("😀"), 4, offset, 10); err == nil {
			t.Fatal("invalid UTF-8 offset accepted")
		}
	}
}

func TestHandoffLiteralSearchResumesOverlappingAndBoundaryMatches(t *testing.T) {
	text := strings.Repeat("x", 32766) + "😀ababa\n" + strings.Repeat("界", 90000) + "ababa😀\n" + strings.Repeat("<\"\x00", 2000) + strings.Repeat("ababa", 100)
	for _, query := range []string{"😀", "aba", "界ab"} {
		want := []int64{}
		for start := 0; start < len(text); {
			n := strings.Index(text[start:], query)
			if n < 0 {
				break
			}
			at := start + n
			want = append(want, int64(at))
			_, step := utf8.DecodeRuneInString(query)
			start = at + step
		}
		got := []int64{}
		for offset := int64(0); ; {
			p, err := SearchHandoffPage(t.Context(), strings.NewReader(text), int64(len(text)), offset, query, 20, 256)
			if err != nil {
				t.Fatal(err)
			}
			encoded, _ := json.Marshal(p)
			if len(encoded) > HandoffPageBytes {
				t.Fatal("search response exceeded encoded budget")
			}
			for _, m := range p.Matches {
				if !utf8.ValidString(m.Text) || !strings.HasPrefix(text[m.MatchOffset:], query) || !strings.HasPrefix(text[m.Offset:], m.Text) {
					t.Fatal("search offset or UTF-8 slice changed")
				}
				got = append(got, m.MatchOffset)
			}
			if p.EOF {
				break
			}
			if p.NextOffset <= offset {
				t.Fatal("search continuation made no progress")
			}
			offset = p.NextOffset
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("query %q lost or duplicated matches: got %d want %d", query, len(got), len(want))
		}
	}
}

func TestHandoffCancelledAndInvalidRequestsReadNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReadHandoffPage(ctx, strings.NewReader("x"), 1, 0, 10); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err := SearchHandoffPage(ctx, strings.NewReader("x"), 1, 0, "x", 1, 0); err != context.Canceled {
		t.Fatal(err)
	}
	for _, query := range []string{"", strings.Repeat("x", 513)} {
		if _, err := SearchHandoffPage(t.Context(), strings.NewReader("x"), 1, 0, query, 1, 0); err == nil {
			t.Fatal("invalid query accepted")
		}
	}
}
