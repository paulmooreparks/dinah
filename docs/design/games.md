# Games

Status: plan from the Dinah Games Team Lead to the Software Director, 9 December 2026. Nothing here is built yet, and the decisions marked "proposed" wait on the Director or on Paul.

## What Paul asked for

Paul wants a Games section in Dinah in which card games are played by AI players made from the providers and models configured in Dinah, with a person able to take a seat or leave every seat to the models. Each AI player invents its own name, personality and strategy, and the players talk to each other during and between hands. No-limit Texas Hold 'Em comes first. Spades and Bridge follow, then a game of our own design, and the engine should not assume that every later game is a card game.

The proven design is the parkscomputing site engine's poker (`Architecture/poker-design.md` in github.com/paulmooreparks/parkscomputing) with its table page, the PUDL applet pudl-poker 0.6.1. We port its rules and its model contract to Go and keep what Paul has already approved there: seats write their own name and bio, a seat sees only its own view, a model gets one retry and then the table checks or folds for it, talk is part of the game and may be false, a table pauses when nobody is watching, and End game and Remove after this hand work as they do on the site.

## Decisions

### G1. The table is game-neutral and knows nothing of cards

The table owns seats (person or model), joining and leaving between hands, the turn loop, each seat's clock, pacing for watchers, pause and end, the talk channel, the event log, saving, replay and usage per seat. A rules module owns everything about one game. The table never reads a card, a bid or a chip count; it asks the rules module whom to wait for, what each of them may do, and what each viewer may see.

### G2. Legal moves are a set of options, some with a range

The Director's shape says illegal moves are absent rather than refused. A list cannot express a no-limit raise, whose amount is any whole number between the minimum raise and the stack. So a turn offers a set of options, and an option may carry a range: in Hold 'Em `fold`, `call 40` and `raise to 80..1500`; in Spades a bid of 0 to 13 or nil; in Bridge the contract bids above the last one, pass, and double or redouble where allowed; in trick play the cards that follow suit. A seat's answer is checked against the options, and a person's buttons are drawn from them, so a person can never press an illegal move either.

### G3. The seat that acts and the hand it plays from are separate

Bridge needs this: the declarer plays the dummy's cards, and the dummy's hand is shown to everyone after the opening lead. A turn therefore says which seat decides and which hand it plays from, and a rules module's view function decides per viewer what is shown. Partnerships are declared by the rules module as fixed groups of seats, and scoring and the end of the game belong to the rules module. Spades and Bridge then fit without a change to the table.

### G4. The deal is seeded, and the seed is secret until the hand ends

Each hand's shuffle comes from a seed drawn from a cryptographic source. The event log keeps the seed and every move, so a hand replays exactly. Because the seed reveals the whole deck, it is kept out of every seat's view and every log entry a viewer can read until the hand is over. Every log entry is tagged with who may see it (everyone, one seat, a partnership, or a watcher of a table with no person seated), and replay filters by the viewer, so replay can never show a seat what it could not see at the time.

### G5. A model's move is a checked JSON answer, not a tool call (proposed)

The site's poker asks for the move through an `act` tool and also accepts a JSON object in the text, which is how Codex answers. Dinah's judgement calls already run on every configured provider in a session of their own with every tool refused and nothing reaching a chat, a log or the person (`internal/sessionhost/judge_sessions.go`), and their JSON answer form accepts the fenced blocks models write (`internal/judge/judge.go`). A model seat uses that path: its answer is one JSON object with the move, an optional line of talk and, after a hand, optional notes on the other players. This needs no tool exposed to the model, so a seat can do nothing in Dinah except answer. The cost is that a provider's native tool schema, which some models follow more reliably than a described JSON form, is not used; the one retry with the reason absorbs that, as it does for Codex on the site.

### G6. Talk is a channel of its own

A line of talk travels beside a move and never changes it. The table shows it at the seat, puts it in the other model seats' next requests with the bios, and keeps it in the log. Talk between hands costs a model call per seat per hand, so it is a table setting with the cost shown beside it. A rules module may restrict talk (for example, Bridge partners may not describe their hands), and the prompt says so.

### G7. Every model seat shows what it has used

Each model call returns the provider's own cost figure (tokens for most, ACU for Devin, unknown where the provider does not report it). The table shows it per seat, per hand and for the whole game, because play spends Paul's real provider usage.

### G8. Games is Dinah's own, and another product built on Dinah has none of it unless its profile says so

Paul ruled on 9 December 2026 that Games is for Dinah. A product built on Dinah is often a work tool, where games have no place and play would spend usage the person does not own. The product profile (`internal/profile`) therefore gains a field, `Games bool`, which Dinah's built-in profile sets to true. A product's injected profile that leaves it out reads it as false, as with `DocumentApplications`, so such a product has no Games without changing anything. When the field is false, the window registers no games service, shows no Games section, menu row, command or applet action, and makes no player calls. The game packages may still be compiled into such a product, but nothing can reach them. A test proves that a profile without the field gives a window with no Games anywhere in its menus, pages or services.

## Interface

The Go sketch below is the shape the engine is built to. Names may change in review, and the shape may not without a note here.

```go
package games // internal/games

type SeatID int

// Rules is one game. The table calls it and nothing else about the game.
type Rules interface {
    Name() string
    SeatRange() (min, max int)
    Partnerships(seats []SeatID) [][]SeatID // nil when every seat plays alone
    // Deal starts a hand. game is nil for the first hand and is otherwise the
    // Game of the last hand's Result. It returns the deal's own events, such as
    // the blinds and each seat's cards tagged for that seat alone.
    Deal(game json.RawMessage, seats []SeatID, seed Seed) (Hand, []Event, error)
    Prompt() string // the game's rules in words, for a model seat's system prompt
}

// Hand is one deal, from shuffle to result.
type Hand interface {
    Turns() []Turn                 // whose decision the table waits for; empty when the hand is over
    Apply(t Turn, m Move) ([]Event, error)
    View(v Viewer) json.RawMessage // what that viewer may see, and nothing more
    Fallback(t Turn) Move          // the move made for a seat out of time or answers
    Result() (Result, bool)
}

type Turn struct {
    Seat    SeatID   // who decides
    Hand    SeatID   // whose hand is played from (Bridge's dummy); usually Seat
    Options []Option // the only legal moves
}

type Option struct {
    Kind     string // fold, call, raise, bid, play, pass, double ...
    Value    string // a card, a bid or a fixed amount, when the option has one
    Min, Max int    // the range of an amount, when the option has one
}

type Viewer struct {
    Seat    SeatID // or NoSeat
    Watcher bool   // a watcher of a table with no person seated may see every hand
}
```

The rules module owns the state that carries from one hand to the next, such as Hold 'Em's stacks and button, a Spades score or Bridge vulnerability, as an opaque JSON value. Each hand's Result holds that value as Game, the seats still in play and whether the game is over, and the table saves it and passes it to the next Deal without reading it. A player who joins between hands is seated by the rules module from its own starting state. The Games Engine Developer proposed this and the change to Deal on 9 December 2026, since the first sketch gave the state no home and gave the deal's events no way out.

The deterministic shuffle draws its numbers from SHA-256 of the seed and a counter, with unbiased rejection sampling of our own. It does not use math/rand, because the Go library promises nothing about its generators or its IntN giving the same stream on a later release, and replay depends on that stream never changing.

The table and its runner live beside it in the same package. A seat is a person or a model; a model seat is asked through the seam below.

## The seam from the Dinah Team Lead

The judge port that the Dinah Team Lead added to preparation services (`PreparationJudge`, branch `engine/prep-ports`) gives the judge set the person chose for a kind of judgement. A game needs something different: the person picks a provider and model for each seat at a table, and those calls must not count as judgements or appear on the Judgements page. The Dinah Team Lead accepted the port below on 9 December 2026 with two changes. It lives in a small neutral package of its own, `internal/players`, which the window implements over the judge-session machinery and gives to the games service when the service is made. And `Ask` reports the cost even when the call fails after spending, since a move that times out or is malformed still used tokens and the seat's usage must show it. The port is:

```go
// Players lets a product ask a configured provider and model for an answer
// as a player. It runs each call as the judges do, in a session of its own with
// every tool refused and nothing reaching a chat, a transcript or the person.
type Players interface {
    // Models lists the providers and models configured in Dinah that can play,
    // with each one's cost unit and whether it runs on this computer.
    Models(ctx context.Context) ([]PlayerModel, error)
    // Ask asks one model. It returns when ctx ends, and reports the cost.
    Ask(ctx context.Context, provider, model string, r judge.Request) (judge.Response, error)
}
```

It reuses `judge.Request` and `judge.Response`, so cost is reported the same way. Three things differ from a judgement call: the provider and model are given per call, the answer may be longer than a judgement's 200 tokens (a bio or a line of talk with a move), and nothing is recorded in the judge store; the game keeps its own record. When ctx ends, `Ask` also cancels the model's turn, so a seat's clock never leaves a model running. `Models` lists only providers the person has set up that can run a judge session.

Player calls have a bound of their own, a limit on concurrent calls per provider. They share neither the judge pool nor the judges' pause rules and budgets, so judgements keep working while a table plays. The usage cap is the table's (G7 and the open questions). Tests use a stand-in `Players`; no test starts a provider.

## Team

The team is small and starts in stages (Table 1). Building stays on Claude, and review is on a different provider so that a reviewer does not share the builder's habits.

**Table 1** *Dinah Games Team*

| Title | Provider and model | Starts | Why |
|---|---|---|---|
| Games Engine Developer | Claude, Opus 5.5 | now | It ports the rules and builds the table; the side-pot and replay work needs the strongest reasoning. |
| Games Mockup Designer | Claude, Opus 5.5 | now | The mockup is the gate on all UI work and must follow PUDL closely. |
| Games Reviewer | Codex, its default model | at the first landing | It reviews each landing independently of the provider that wrote it. |

*Note.* The AI-seat work is done by the Engine Developer once the seam is agreed; a fourth member is added only if the mockup is approved before the engine is ready for the UI.

## Order of work

The engine and the mockup proceed in parallel, and the UI waits on Paul's approval of the mockup (Table 2).

**Table 2** *Order of Work and Timeboxes*

| Step | Owner | Box (agent time) | Ends with |
|---|---|---|---|
| 1. Cards, seeded deal, hand evaluator, Hold 'Em hand rules, with the site's tests ported (2,000 hands conserve chips, side pots, minimum raise, short all-in, odd chip) | Engine Developer | 90 minutes | tests green on a branch |
| 2. Neutral table: seats, turn loop, clocks, views, tagged event log, replay, saving, the optional usage cap, and the pause when the table's window closes; a test-only trick-taking module with partnerships, bidding and a dummy to prove G3 | Engine Developer | 90 minutes | first landing to the Integrator |
| 3. Games section and table mockup in PUDL, clickable, maximised and at the floating window size | Mockup Designer | 90 minutes | mockup to the Director, then Paul |
| 4. Players port built | Dinah Team Lead | 60 minutes of theirs, next in their queue after judged titles | port on master |
| 5. Model seats: request, bio, talk, retry, fallback, usage, against a stand-in | Engine Developer | 90 minutes | second landing |
| 6. Games section and Hold 'Em table built to the approved mockup | Engine Developer and Mockup Designer | 2 hours | third landing; Paul plays |
| 7. Spades, then Bridge, as rules modules only | Engine Developer | 90 minutes each | a landing each |

*Note.* The Director set these boxes on 9 December 2026. A box that runs out is reported with what is left and why. Each landing has a test that fails before it, runs only the suites it touches, goes through one hosted gate by way of the Integrator, and is handed over from a clean clone of the exact commit.

## Questions decided

Paul answered the first two on 9 December 2026, and the Director decided the third. Both of Paul's answers are table settings with a default.

1. (Q34) Should a table have its own usage cap, after which it pauses at the end of the hand? Paul decided that the cap is optional and off by default. A person who sets one when opening the table sees it at the table, and the table pauses at the end of the hand that reaches it.
2. (Q35) Should an AI-only table pause when no window shows it? Paul decided that closing the table's window pauses the table. Whether a window is visible is not tested, and there is no waiting period. As with Pause, the pause takes effect when the hand in progress ends.
3. Should game play count against a provider's shared allowance? The Director decided on 9 December 2026 that it counts in the usage readouts and never blocks a call, since the table's own cap is what stops play and judgements must keep working. The Director will tell Paul, and the decision can be reversed.
