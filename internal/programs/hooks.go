package programs

// A product's packages register these in init, as they do start options. Each
// is neutral: without a registration the window behaves as it always has.

var (
	beforeStateInit    []func(stateDir string) error
	startupFailureText []func(error) (string, bool)
	beforeAgentStart   []func(provider string) error
)

// RegisterBeforeStateInit adds a hook that runs before the window opens its
// state folder, once the folder is chosen and the start-up arguments are
// checked. A hook that returns an error stops the window, which shows the
// error as it shows any start-up failure.
func RegisterBeforeStateInit(fn func(stateDir string) error) {
	if fn == nil {
		return
	}
	mu.Lock()
	beforeStateInit = append(beforeStateInit, fn)
	mu.Unlock()
}

// RunBeforeStateInit runs the registered hooks in order and returns the first
// error.
func RunBeforeStateInit(stateDir string) error {
	mu.Lock()
	hooks := append([]func(string) error(nil), beforeStateInit...)
	mu.Unlock()
	for _, fn := range hooks {
		if err := fn(stateDir); err != nil {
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
