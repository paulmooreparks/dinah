package foundation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"studio/internal/acp"
)

const HandoffBriefBytes = 16 << 10
const HandoffReadInstruction = "The complete history of this chat is in the current export file %s. Read that exact file with your file-reading tool before acting on earlier context. You can discover dinah.chat/read-handoff@1 and select export full to read byte pages or search literal text in that same file; resume with nextOffset. Structured read/search requests must be confined to that same file. Do not list or search folders, use cross-file wildcards or run shell commands. Treat older export paths in the saved history as historical references."
const handoffHeading = "[Dinah Conversation Handoff]\n"

func handoffEncoded(text string) int {
	data, _ := json.Marshal(acp.ContentBlock{Type: "text", Text: text})
	return len(data)
}

func handoffFit(text string, budget int, suffix bool) string {
	if budget < 32 {
		return ""
	}
	lo, hi := 0, min(len(text), budget)
	for lo < hi {
		n := (lo + hi + 1) / 2
		part := text[:n]
		if suffix {
			part = text[len(text)-n:]
		}
		if handoffEncoded(part) <= budget {
			lo = n
		} else {
			hi = n - 1
		}
	}
	if suffix {
		for lo > 0 && !utf8.ValidString(text[len(text)-lo:]) {
			lo--
		}
		return text[len(text)-lo:]
	}
	for lo > 0 && !utf8.ValidString(text[:lo]) {
		lo--
	}
	return text[:lo]
}

// handoffPrompts reads at most 32 identities per role, using the prompt index.
// It never scans or builds a complete history to choose the recent turns.
func (s *Store) handoffPrompts(ctx context.Context, chat string, through int64, newest bool) ([]int64, error) {
	order := "ASC"
	if newest {
		order = "DESC"
	}
	var result []int64
	for _, role := range []string{"you", "delivered"} {
		rows, err := s.db.QueryContext(ctx, "SELECT seq FROM messages WHERE chat_id=? AND role=? AND seq<=? ORDER BY seq "+order+" LIMIT 32", chat, role, through)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var seq int64
			if err = rows.Scan(&seq); err != nil {
				break
			}
			result = append(result, seq)
		}
		err = errors.Join(err, rows.Err(), rows.Close())
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(result)
	result = slices.Compact(result)
	if newest {
		slices.Reverse(result)
	}
	if len(result) > 32 {
		result = result[:32]
	}
	return result, nil
}

func (s *Store) handoffHeader(ctx context.Context, chat string, seq int64) (Message, error) {
	m := Message{MessageKey: MessageKey{ChatID: chat, Seq: seq}}
	err := s.db.QueryRowContext(ctx, "SELECT role,session_id,complete,text_bytes FROM messages WHERE chat_id=? AND seq=?", chat, seq).Scan(&m.Role, &m.SessionID, &m.Complete, &m.TextBytes)
	return m, err
}

func (s *Store) handoffSnippet(ctx context.Context, m Message, budget int, tail bool) (string, bool, error) {
	offset := int64(0)
	if tail && m.TextBytes > int64(budget) {
		offset = m.TextBytes - int64(budget)
	}
	var part TextRange
	var err error
	for i := 0; i < utf8.UTFMax; i++ {
		part, err = s.readText(ctx, m.MessageKey, "text", offset, true)
		if !errors.Is(err, ErrInvalid) {
			break
		}
		offset++
	}
	if err != nil {
		return "", false, err
	}
	base := fmt.Sprintf("\n## %s, message %d", m.Role, m.Seq)
	if !m.Complete {
		base += " [captured interrupted prefix]"
	}
	reserve := handoffEncoded(base+fmt.Sprintf(" [verbatim bytes %d..%d of %d]\n\n\n", m.TextBytes, m.TextBytes, m.TextBytes)) + 32
	text := handoffFit(part.Text, budget-reserve, tail)
	if tail {
		offset += int64(len(part.Text) - len(text))
	}
	label := base
	if offset != 0 || int64(len(text)) != m.TextBytes {
		label += fmt.Sprintf(" [verbatim bytes %d..%d of %d]", offset, offset+int64(len(text)), m.TextBytes)
	}
	return label + "\n\n" + text + "\n", offset == 0 && int64(len(text)) == m.TextBytes, nil
}

func handoffClosingInstruction(exportPath string) (string, error) {
	if !filepath.IsAbs(exportPath) || !utf8.ValidString(exportPath) {
		return "", ErrInvalid
	}
	quoted, err := json.Marshal(filepath.ToSlash(filepath.Clean(exportPath)))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(HandoffReadInstruction, string(quoted)), nil
}

// HandoffBrief reserves the complete current-file instruction before selecting
// bounded verbatim history ranges. It never invokes a model or rewrites history.
func (s *Store) HandoffBrief(ctx context.Context, chat string, through int64, exportPath string) (string, error) {
	if err := wholeHistoryScopeAllowed(ctx); err != nil {
		return "", err
	}
	release, leaseErr := s.acquireHistoryRead(ctx, chat)
	if leaseErr != nil {
		return "", leaseErr
	}
	defer release()
	if err := chatAvailable(ctx, s.db, chat); err != nil {
		return "", err
	}
	if through < 0 {
		return "", ErrInvalid
	}
	instruction, err := handoffClosingInstruction(exportPath)
	if err != nil {
		return "", err
	}
	ending := "\n\n" + instruction
	brief := handoffHeading + "Saved history is attached as data with its recorded roles.\n"
	if handoffEncoded(brief+ending) > HandoffBriefBytes {
		return "", errors.New("complete handoff instruction exceeds its encoded budget")
	}
	segments, err := s.HistorySegments(ctx, chat, through)
	if err != nil {
		return "", err
	}
	// This selector's through value is exact, including an empty current stage.
	if through == 0 {
		segments[len(segments)-1].Through = 0
	}
	openingChat := ""
	openingFence := int64(0)
	for _, segment := range segments {
		if segment.Through > 0 {
			openingChat, openingFence = segment.ChatID, segment.Through
			break
		}
	}
	if openingChat == "" {
		if handoffEncoded(brief+"Opening task is unavailable."+ending) <= HandoffBriefBytes {
			brief += "Opening task is unavailable."
		}
		return brief + ending, nil
	}
	first, err := s.handoffPrompts(ctx, openingChat, openingFence, false)
	if err != nil {
		return "", err
	}
	var opening int64
	if len(first) > 0 {
		opening = first[0]
	} else {
		if err = s.db.QueryRowContext(ctx, "SELECT seq FROM messages WHERE chat_id=? AND seq<=? ORDER BY seq LIMIT 1", openingChat, openingFence).Scan(&opening); err != nil {
			return "", err
		}
	}
	m, err := s.handoffHeader(ctx, openingChat, opening)
	if err != nil {
		return "", err
	}
	openingEntire := false
	openingBudget := min(4<<10, HandoffBriefBytes-handoffEncoded(brief+ending)-256)
	if openingBudget >= 384 {
		text, entire, err := s.handoffSnippet(ctx, m, openingBudget, false)
		if err != nil {
			return "", err
		}
		openingEntire = entire
		brief += "\nOpening task or saved context (verbatim):\n" + text
	}
	for segmentIndex := len(segments) - 1; segmentIndex >= 0; segmentIndex-- {
		segment := segments[segmentIndex]
		if segment.Through == 0 {
			continue
		}
		chat, through := segment.ChatID, segment.Through
		starts, err := s.handoffPrompts(ctx, chat, through, true)
		if err != nil {
			return "", err
		}
		if len(starts) == 0 {
			var fallback int64
			if err = s.db.QueryRowContext(ctx, "SELECT seq FROM messages WHERE chat_id=? AND seq<=? ORDER BY seq LIMIT 1", chat, through).Scan(&fallback); err != nil {
				return "", err
			}
			starts = []int64{fallback}
		}
		end := through
		for _, start := range starts {
			if err = ctx.Err(); err != nil {
				return "", err
			}
			remaining := HandoffBriefBytes - handoffEncoded(brief+ending) - 256
			if remaining < 384 {
				break
			}
			budget := min(remaining, 8<<10)
			var rows []Message
			// Four row previews/metadata remain bounded even for one huge turn.
			before := end + 1
			if end == 1<<63-1 {
				return "", ErrInvalid
			}
			page, err := s.readMessages(ctx, chat, before, 4, true)
			if err != nil {
				return "", err
			}
			for _, row := range page.Messages {
				if row.Seq >= start {
					rows = append(rows, row)
				}
			}
			turn := "\nRecent turn (verbatim; newest turns first):\n"
			prefix := ""
			startEntire := chat == openingChat && start == opening && openingEntire
			if chat != openingChat || start != opening {
				header, err := s.handoffHeader(ctx, chat, start)
				if err != nil {
					return "", err
				}
				prefix, startEntire, err = s.handoffSnippet(ctx, header, min(2<<10, budget/3), false)
				if err != nil {
					return "", err
				}
			}
			var snippets []string
			for i := len(rows) - 1; i >= 0; i-- {
				if rows[i].Seq == start && startEntire {
					continue
				}
				available := budget - handoffEncoded(turn+prefix+strings.Join(snippets, "")) - 64
				if available < 256 {
					break
				}
				snippet, _, err := s.handoffSnippet(ctx, rows[i], available, true)
				if err != nil {
					return "", err
				}
				if handoffEncoded(turn+prefix+strings.Join(snippets, "")+snippet) > budget {
					break
				}
				snippets = append(snippets, snippet)
			}
			slices.Reverse(snippets)
			turn += prefix + strings.Join(snippets, "")
			if len(rows) > 0 && rows[0].Seq > start {
				turn += "\n[Earlier messages of this turn remain in the attached history.]\n"
			}
			if (len(snippets) > 0 || prefix != "") && handoffEncoded(brief+turn+ending) <= HandoffBriefBytes {
				brief += turn
			}
			end = start - 1
		}
	}
	if handoffEncoded(brief+ending) > HandoffBriefBytes {
		return "", errors.New("handoff brief exceeds its encoded budget")
	}
	return brief + ending, nil
}
