package programs

// A product's packages register these in init, as they do start options. Each
// is neutral: without a registration the window behaves as it always has.

var (
	beforeStateInit    []func(StateInit) error
	startupFailureText []func(error) (string, bool)
	beforeAgentStart   []func(provider string) error
)

// Start is the kind of start that is opening the state folder.
type Start string

const (
	// StartWindow opens the product's main window.
	StartWindow Start = "window"
	// StartDocumentWindow opens a stand-alone document window.
	StartDocumentWindow Start = "document-window"
	// StartHelper starts a program with no window that serves another one,
	// such as the applet helper or the document service.
	StartHelper Start = "helper"
	// StartCommand runs a command given as a start option, such as a
	// workspace export, and ends.
	StartCommand Start = "command"
)

// StateInit is what a before-state-init hook is told: the state folder about
// to be opened and the kind of start opening it.
type StateInit struct {
	Dir   string
	Start Start
}

// RegisterBeforeStateInit adds a hook that runs before the program opens its
// state folder, once the folder is chosen and the start-up arguments are
// checked. A hook that returns an error stops the start, which shows the
// error as it shows any start-up failure.
func RegisterBeforeStateInit(fn func(StateInit) error) {
	if fn == nil {
		return
	}
	mu.Lock()
	beforeStateInit = append(beforeStateInit, fn)
	mu.Unlock()
}

// RunBeforeStateInit runs the registered hooks in order and returns the first
// error.
func RunBeforeStateInit(init StateInit) error {
	mu.Lock()
	hooks := append([]func(StateInit) error(nil), beforeStateInit...)
	mu.Unlock()
	for _, fn := range hooks {
		if err := fn(init); err != nil {
			return err
		}
	}
	return nil
}

// RegisterStartupFailureText adds a product's own words for a start-up
// failure. The page that says the window could not start asks each in order
// and uses the first text it gets, as paragraphs separated by a blank line,
// in place of the general words and the error.
func RegisterStartupFailureText(fn func(error) (string, bool)) {
	if fn == nil {
		return
	}
	mu.Lock()
	startupFailureText = append(startupFailureText, fn)
	mu.Unlock()
}

// StartupFailureText is the first registered text for failure, or false when
// no product has words for it.
func StartupFailureText(failure error) (string, bool) {
	mu.Lock()
	fns := append([]func(error) (string, bool)(nil), startupFailureText...)
	mu.Unlock()
	for _, fn := range fns {
		if text, ok := fn(failure); ok {
			return text, true
		}
	}
	return "", false
}

// RegisterBeforeAgentStart adds a check that runs each time the window is
// about to start an agent program, given the provider's ID. A check that
// returns an error stops that start, and the error is shown as the provider's
// failure; a product uses it to require what it installs beside the window.
func RegisterBeforeAgentStart(fn func(provider string) error) {
	if fn == nil {
		return
	}
	mu.Lock()
	beforeAgentStart = append(beforeAgentStart, fn)
	mu.Unlock()
}

// BeforeAgentStart runs the registered checks in order and returns the first
// error.
func BeforeAgentStart(provider string) error {
	mu.Lock()
	checks := append([]func(string) error(nil), beforeAgentStart...)
	mu.Unlock()
	for _, fn := range checks {
		if err := fn(provider); err != nil {
			return err
		}
	}
	return nil
}

// ResetHooksForTest removes every registered hook and returns a function that
// puts them back.
func ResetHooksForTest() func() {
	mu.Lock()
	a, b, c := beforeStateInit, startupFailureText, beforeAgentStart
	beforeStateInit, startupFailureText, beforeAgentStart = nil, nil, nil
	mu.Unlock()
	return func() {
		mu.Lock()
		beforeStateInit, startupFailureText, beforeAgentStart = a, b, c
		mu.Unlock()
	}
}
