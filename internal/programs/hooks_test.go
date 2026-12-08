package programs

import (
	"errors"
	"testing"
)

// Each hook runs in the order it was registered and stops at the first error;
// with nothing registered each says nothing and stops nothing.
func TestProductHooksRunInOrderAndStopAtTheFirstError(t *testing.T) {
	defer ResetHooksForTest()()
	if err := RunBeforeStateInit(StateInit{Dir: "dir", Start: StartCommand}); err != nil {
		t.Fatal(err)
	}
	if err := BeforeAgentStart("invented"); err != nil {
		t.Fatal(err)
	}
	if _, ok := StartupFailureText(errors.New("x")); ok {
		t.Fatal("text with nothing registered")
	}
	var order []string
	RegisterBeforeStateInit(func(s StateInit) error { order = append(order, "first "+s.Dir+" "+string(s.Start)); return nil })
	RegisterBeforeStateInit(func(StateInit) error { order = append(order, "second"); return errors.New("refused") })
	RegisterBeforeStateInit(func(StateInit) error { order = append(order, "third"); return nil })
	if err := RunBeforeStateInit(StateInit{Dir: "dir", Start: StartCommand}); err == nil || err.Error() != "refused" || len(order) != 2 || order[0] != "first dir command" {
		t.Fatalf("before state init: %v %v", err, order)
	}
	RegisterBeforeAgentStart(func(p string) error {
		if p == "invented" {
			return errors.New("the helper is missing")
		}
		return nil
	})
	if err := BeforeAgentStart("invented"); err == nil || BeforeAgentStart("other") != nil {
		t.Fatalf("before agent start: %v", err)
	}
	RegisterStartupFailureText(func(error) (string, bool) { return "", false })
	RegisterStartupFailureText(func(err error) (string, bool) { return "Words for " + err.Error(), true })
	if text, ok := StartupFailureText(errors.New("x")); !ok || text != "Words for x" {
		t.Fatalf("failure text %q %v", text, ok)
	}
}
