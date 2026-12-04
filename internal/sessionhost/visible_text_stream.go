package sessionhost

import "strings"

// VisibleTextStream filters an appended prefix without rescanning its stable
// beginning. Overlap covers the longest recognized token. Prefixes identify
// token starts; Stops remove the rest of the stream once their heading arrives.
// A caller replacing its input must create a new stream.
type VisibleTextStream struct {
	Filter   func(string) string
	Overlap  int
	Prefixes []string
	Stops    []string
	// CompositePrefixes require whole-prefix filtering because removing such a
	// marker can join a token whose raw span exceeds Overlap.
	CompositePrefixes []string
	offset            int
	stable            string
	result            string
	last              int
	stopped           bool
	changed           bool
	composite         bool
}

func (s *VisibleTextStream) Apply(raw string) string {
	if s.stopped || len(raw) == s.last {
		return s.result
	}
	s.last = len(raw)
	tail := raw[s.offset:]
	for _, prefix := range s.CompositePrefixes {
		if strings.Contains(tail, prefix) {
			s.composite = true
		}
	}
	if s.composite {
		s.result = s.Filter(raw)
		return s.result
	}
	for _, stop := range s.Stops {
		if at := strings.Index(tail, stop); at >= 0 {
			tail = tail[:at]
			s.stopped = true
		}
	}
	cut := len(tail) - s.Overlap
	if cut >= 256 && !s.stopped {
		// Do not commit a token that can extend across the boundary. Checking
		// only this overlap keeps boundary work independent of retained history.
		for _, prefix := range s.Prefixes {
			start := max(0, cut-s.Overlap)
			if at := strings.LastIndex(tail[start:cut], prefix); at >= 0 {
				cut = min(cut, start+at)
			}
			for n := 1; n < len(prefix) && n <= cut; n++ {
				if strings.HasSuffix(tail[:cut], prefix[:n]) {
					cut -= n
					break
				}
			}
		}
		if cut > 0 {
			clean := s.Filter(tail[:cut])
			if !s.changed && clean == tail[:cut] {
				s.stable = raw[:s.offset+cut]
			} else {
				s.stable += clean
				s.changed = true
			}
			s.offset += cut
			tail = tail[cut:]
		}
	}
	clean := s.Filter(tail)
	if !s.changed && clean == tail && !s.stopped {
		s.result = raw
	} else {
		s.result = s.stable + clean
	}
	return s.result
}
