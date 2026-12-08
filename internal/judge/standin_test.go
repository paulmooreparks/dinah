package judge

import "testing"

type standInIn struct {
	Name string `json:"name" doc:"A name."`
}

type standInOut struct {
	Greeting string `json:"greeting"`
}

var standInKind = Declare(Kind[standInIn, standInOut]{
	Name:     "stand-in-test",
	Describe: "Greets a name, for the stand-in test.",
	System:   "You greet a name.",
	Form:     JSONForm[standInOut](`an object with "greeting"`),
	Deadline: 1,
	Rule:     func(standInIn) standInOut { return standInOut{} },
})

func init() {
	DeclareStandIn(standInKind, func(in standInIn) standInOut { return standInOut{Greeting: "Hello, " + in.Name} })
}

// A stand-in finds a declared answer by the system prompt the call carries, which is the kind's
// prompt followed by the form, and answers with the kind's form.
func TestAStandInFindsADeclaredAnswerBySystemPrompt(t *testing.T) {
	got, ok := StandInAnswer("You greet a name.\nAnswer as an object with \"greeting\".", `{"name":"Ada"}`)
	if !ok || got != `{"greeting":"Hello, Ada"}` {
		t.Fatalf("stand-in answered %q, %v", got, ok)
	}
}

func TestAStandInAnswersNothingForAnotherKindOrAnInputThatIsNotTheKinds(t *testing.T) {
	if got, ok := StandInAnswer("You do something else.", `{"name":"Ada"}`); ok {
		t.Fatalf("another kind's prompt was answered: %q", got)
	}
	if got, ok := StandInAnswer("You greet a name.", `not json`); ok {
		t.Fatalf("an input that is not JSON was answered: %q", got)
	}
}
