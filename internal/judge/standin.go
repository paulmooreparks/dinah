package judge

import (
	"encoding/json"
	"strings"
	"sync"
)

// A test replaces the judge's provider with a stand-in that answers each call as a
// good judge would. The stand-in has to know what a kind's answer looks like, and a
// product that declares kinds of its own cannot add them to the test that holds
// the stand-in. A kind may therefore be given a stand-in answer beside its
// declaration, and a stand-in finds it from the call's system prompt. Nothing in a
// running program calls StandInAnswer.

var (
	standInMu sync.Mutex
	standIns  []standIn
)

type standIn struct {
	system string
	answer func(input string) (string, bool)
}

// DeclareStandIn gives the kind the answer that a stand-in judge writes for an input.
// The answer is encoded as the kind's form asks, so it is parsed and checked like a
// real judge's. Declare it beside the kind.
func DeclareStandIn[In, Out any](k *Kind[In, Out], answer func(In) Out) {
	standInMu.Lock()
	defer standInMu.Unlock()
	standIns = append(standIns, standIn{
		system: k.System,
		answer: func(input string) (string, bool) {
			var in In
			if json.Unmarshal([]byte(input), &in) != nil {
				return "", false
			}
			return encode(answer(in)), true
		},
	})
}

// StandInAnswer returns the stand-in answer of the kind whose system prompt begins the
// given one, for the given rendered input, and false when no kind has a stand-in
// answer or the input is not that kind's. It is for a test's stand-in provider.
func StandInAnswer(system, input string) (string, bool) {
	standInMu.Lock()
	list := append([]standIn(nil), standIns...)
	standInMu.Unlock()
	// The longest matching prompt wins, so a kind whose prompt begins another
	// kind's prompt never answers for it.
	var found *standIn
	for i := range list {
		if strings.HasPrefix(system, list[i].system) && (found == nil || len(list[i].system) > len(found.system)) {
			found = &list[i]
		}
	}
	if found == nil {
		return "", false
	}
	return found.answer(input)
}
