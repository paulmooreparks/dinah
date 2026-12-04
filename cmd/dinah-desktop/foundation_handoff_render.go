package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"unicode/utf8"

	"studio/internal/foundation"
)

const handoffLineBytes = 256 << 10
const handoffContinuation = "[continued] "
const handoffRenderingNote = "Long lines in this handoff are wrapped with [continued] prefixes; saved history remains unchanged.\n\n"

// handoffLineWriter retains at most one UTF-8 rune between source writes.
// Its fixed output buffer also bounds writes to the export destination.
type handoffLineWriter struct {
	out     *bufio.Writer
	column  int
	pending [utf8.UTFMax]byte
	n       int
	err     error
}

func newHandoffLineWriter(w io.Writer) *handoffLineWriter {
	return &handoffLineWriter{out: bufio.NewWriterSize(w, 32<<10)}
}

func (w *handoffLineWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	for i, b := range p {
		w.pending[w.n] = b
		w.n++
		if !utf8.FullRune(w.pending[:w.n]) {
			continue
		}
		r, size := utf8.DecodeRune(w.pending[:w.n])
		if r == utf8.RuneError && size == 1 {
			w.err = errors.New("handoff history contains invalid UTF-8")
			return i + 1, w.err
		}
		if b != '\n' && w.column+size > handoffLineBytes-1 {
			_, w.err = w.out.WriteString("\n" + handoffContinuation)
			w.column = len(handoffContinuation)
		}
		if w.err == nil {
			_, w.err = w.out.Write(w.pending[:size])
		}
		w.n = 0
		if r == '\n' {
			w.column = 0
		} else {
			w.column += size
		}
		if w.err != nil {
			return i + 1, w.err
		}
	}
	return len(p), nil
}

func (w *handoffLineWriter) finish() error {
	if w.err != nil {
		return w.err
	}
	if w.n != 0 {
		return errors.New("handoff history ends inside a UTF-8 character")
	}
	return w.out.Flush()
}

// Only provider handoffs use this rendering. Save History uses the shared exact
// Markdown renderer directly, without the note or continuation prefixes.
func (a *App) writeFoundationHandoff(ctx context.Context, chat foundation.Chat, through int64, dst io.Writer) error {
	if through < 0 {
		return foundation.ErrInvalid
	}
	w := newHandoffLineWriter(dst)
	if _, err := io.WriteString(w, handoffRenderingNote); err != nil {
		return err
	}
	if err := a.writeFoundationInheritedMarkdownThrough(ctx, chat, through, w); err != nil {
		return err
	}
	return w.finish()
}
