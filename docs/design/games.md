# Games

Status: plan of the Dinah Games Team Lead, accepted by the Software Director on 9 December 2026 and changed the same day by Paul's ruling that Games is a Dinah extension (G8). Decisions still open are listed at the end.

## What Paul asked for

Paul wants Games in Dinah, in which card games are played by AI players made from the providers and models configured in Dinah, with a person able to take a seat or leave every seat to the models. Each AI player invents its own name, personality and strategy, and the players talk to each other during and between hands. No-limit Texas Hold 'Em comes first. Spades and Bridge follow, then a game of our own design, and the engine should not assume that every later game is a card game.

The proven design is the parkscomputing site engine's poker (`Architecture/poker-design.md` in github.com/paulmooreparks/parkscomputing) with its table page, the PUDL applet pudl-poker 0.6.1. We port its rules and its model contract to Go and keep what Paul has already approved there: seats write their own name and bio, a seat sees only its own view, a model gets one retry and then the table checks or folds for it, talk is part of the game and may be false, and End game and Remove after this hand work as they do on the site.

## Decisions

### G1. The table is game-neutral and knows nothing of cards

The table owns seats (person or model), joining and leaving between hands, the turn loop, each seat's clock, pacing for watchers, pause and end, the talk channel, the event log, saving, replay and usage per seat. A rules module owns everything about one game. The table never reads a card, a bid or a chip count; it asks the rules module whom to wait for, what each of them may do, and what each viewer may see.

### G2. Legal moves are a set of options, some with a range

Illegal moves are absent rather than refused. A list cannot express a no-limit raise, whose amount is any whole number between the minimum raise and the stack. So a turn offers a set of options, and an option may carry a range: in Hold 'Em `fold`, `call 40`, and `bet` or `raise to 80..1500`; in Spades a bid of 0 to 13 or nil; in Bridge the contract bids above the last one, pass, and double or redouble where allowed; in trick play the cards that follow suit. A seat's answer is checked against the options, and a person's buttons are drawn from them, so a person can never press an illegal move either. Hold 'Em says `bet` when nobody has bet on the street and `raise` otherwise, which reads more plainly to a model and to a person than the site's single word.

### G3. The seat that acts and the hand it plays from are separate

Bridge needs this: the declarer plays the dummy's cards, and the dummy's hand is shown to everyone after the opening lead. A turn therefore says which seat decides and which hand it plays from, and a rules module's view function decides per viewer what is shown. Partnerships are declared by the rules module as fixed groups of seats, and scoring and the end of the game belong to the rules module. Spades and Bridge then fit without a change to the table.

### G4. The deal is seeded, and the seed is secret until the hand ends

Each hand's shuffle comes from a seed drawn from a cryptographic source. The event log keeps the seed and every move, so a hand replays exactly. Because the seed reveals the whole deck, it is kept out of every seat's view and every log entry a viewer can read until the hand is over. Every log entry is tagged with who may see it (everyone, one seat, a partnership, or a watcher of a table with no person seated), and replay filters by the viewer, so replay can never show a seat what it could not see at the time.

### G5. A model's move is a checked JSON answer, not a tool call

The site's poker asks for the move through an `act` tool and also accepts a JSON object in the text, which is how Codex answers. Dinah's judgement calls already run on every configured provider in a session of their own with every tool refused and nothing reaching a chat, a log or the person, and the player port (below) runs on the same machinery. A model seat's answer is one JSON object with the move, an optional line of talk and, after a hand, optional notes on the other players. This needs no tool exposed to the model, so a seat can do nothing in Dinah except answer. The cost is that a provider's native tool schema, which some models follow more reliably than a described JSON form, is not used; the one retry with the reason absorbs that, as it does for Codex on the site.

### G6. Talk is a channel of its own

A line of talk travels beside a move and never changes it. The table shows it at the seat, puts it in the other model seats' next requests with the bios, and keeps it in the log. Talk between hands costs a model call per seat per hand, so it is a table setting with the cost shown beside it. A rules module may restrict talk (for example, Bridge partners may not describe their hands), and the prompt says so.

### G7. Every model seat shows what it has used

Each model call returns the provider's own cost figure (tokens for most, ACU for Devin, unknown where the provider does not report it), including a call that fails after spending. The table shows it per seat, per hand and for the whole game, because play spends the person's real provider usage. Game play counts in Dinah's usage readouts and never blocks a call; the table's own optional cap is what stops play.

### G8. Games is a Dinah extension

Paul ruled on 9 December 2026 that the games are an extension, the first to use Dinah's extension contract for something other than Git, and that they are not shipped by default in products built on Dinah. Nothing prevents a person from installing them in such a product; we simply do not ship them there. Dinah already has signed extensions with a native backend speaking MCP over stdio and a sandboxed page (`docs/design/extensions.md`, the SDK github.com/paulmooreparks/dinah-extension-go, and the Git extension as the worked example). No change to the product profile is needed.

The consequences are these.

- The engine, the rules modules and the extension's backend live in a repository of their own, `dinah-games`, as a Go module that builds against the public SDK and without Studio's source. Its engine packages use no operating-system service directly, so the backend can later move to the WASM guest that `docs/design/extension-isolation.md` recommends without rewriting the game logic.
- The table's page and the Games list are the extension's views, drawn in its sandboxed frame with the host's PUDL assets, like the Git extension's windows.
- The table window drives play. A host callback is valid only during the action that received it, so the backend cannot ask a model on its own; the window calls an `advance` action for each model move and a `move` action for the person's, and each action saves the table before it returns. Closing the window cancels its pending action and stops the calls, which is Paul's rule that a closed window pauses the table. Because every move is saved, the table resumes where it stopped, mid-hand if need be, when the window opens again.
- One Games extension holds every game for now, with a rules module per game inside it. Whether later games become extensions of their own is an open question below.

### G9. Dinah gives extensions three new host services

The extension needs two things the contract does not yet offer: asking a model as a player, and keeping its own data. They are added to contract 1 as host services, with new permissions that the installation screen shows.

| Service | Input and result | Permission |
| --- | --- | --- |
| `host.models` | Returns the providers and models the person has set up that can play, each with its display name, cost unit and whether it runs on this computer. | `models.ask` |
| `host.ask` | Accepts a provider, a model, a system prompt, an input, whether the answer is JSON, and the most tokens the answer may use; returns the text, the provider, the model and the cost, and the cost also when the call fails. It ends when the action is cancelled or its deadline passes. | `models.ask` |
| `host.data` | Reads, writes, lists and deletes named JSON documents in the extension's private data folder, which Dinah already removes with the extension. | `data.private` |

`host.ask` is the window's side of the player port the Dinah Team Lead built on 9 December 2026 (`internal/players`, commit c995c364): every tool refused, nothing reaching a chat, a transcript, the judge store or the person, two calls at once per provider apart from the judges. The installation screen says that an extension with `models.ask` spends the person's provider usage. The permission names and shapes are proposals for the owner of the SDK to settle. A host built before them refuses a package that asks for them, as the contract already says for new members.

The action that asks a model must be allowed to run for a seat's whole clock, 120 seconds unless the table says otherwise, and the host service work confirms the action deadline allows it.

## Interface

The Go sketch below is the shape the engine is built to. Names may change in review, and the shape may not without a note here.

```go
package games // dinah-games/games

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
    Result() (Result, bool)        // Result is {Game, InPlay, Over, Standings, Summary}
}

type Turn struct {
    Seat    SeatID   // who decides
    Hand    SeatID   // whose hand is played from (Bridge's dummy); usually Seat
    Options []Option // the only legal moves
}

type Option struct {
    Kind     string // fold, call, bet, raise, bid, play, pass, double ...
    Value    string // a card, a bid or a fixed amount, when the option has one
    Min, Max int    // the range of an amount; the option is ranged when Max is above zero
}

type Move struct {
    Kind   string
    Value  string
    Amount int
}

type Viewer struct {
    Seat    SeatID // or NoSeat
    Watcher bool   // a watcher of a table with no person seated may see every hand
}
```

The rules module owns the state that carries from one hand to the next, such as Hold 'Em's stacks and button, a Spades score or Bridge vulnerability, as an opaque JSON value. Each hand's Result holds that value as Game, the seats still in play, whether the game is over, and standings that list every seat the game has had, those that left included. The table saves the value and passes it to the next Deal without reading it. A player who joins between hands is seated by the rules module from its own starting state. The Games Engine Developer proposed this and the change to Deal on 9 December 2026, since the first sketch gave the state no home and gave the deal's events no way out.

The deterministic shuffle draws its numbers from SHA-256 of the seed and a counter, with unbiased rejection sampling of our own. It does not use math/rand, because the Go library promises nothing about its generators or its IntN giving the same stream on a later release, and replay depends on that stream never changing.

The table reaches models and storage through two small interfaces of its own, a player port and a data port. The extension's backend implements them over `host.ask`, `host.models` and `host.data`, and every test uses stand-ins, so no test starts a provider or touches the person's data.

## Team

The team is small and starts in stages (Table 1). Building stays on Claude, and review is on a different provider so that a reviewer does not share the builder's habits.

**Table 1** *Dinah Games Team*

| Title | Provider and model | Starts | Why |
|---|---|---|---|
| Games Engine Developer | Claude, Opus 5.5 | 9 December | It ports the rules and builds the table and the extension's backend. |
| Games Mockup Designer | Claude, Opus 5.5 | 9 December | The mockup is the gate on all UI work and must follow PUDL closely. |
| Games Reviewer | Codex, its default model | at the first landing | It reviews each landing independently of the provider that wrote it. |

*Note.* Paul set both members to Opus 5.5 on 9 December 2026 to save tokens.

## Order of work

The engine and the mockup proceed in parallel, the host services are built by the Dinah side meanwhile, and the views wait on Paul's approval of the mockup (Table 2).

**Table 2** *Order of Work and Timeboxes*

| Step | Owner | Box (agent time) | State or end |
|---|---|---|---|
| 1. Cards, seeded deal, hand evaluator, Hold 'Em hand rules, with the site's tests ported | Engine Developer | 90 minutes | done in about 25 minutes, 19 tests green |
| 1a. Move the engine from Studio into the new `dinah-games` module | Engine Developer | 15 minutes | tests green there |
| 2. Neutral table: seats, turn loop, clocks, views, tagged event log, replay, saving through the data port, the optional usage cap, the `advance` and `move` actions; a test-only trick-taking module with partnerships, bidding and a dummy to prove G3 | Engine Developer | 90 minutes | first review |
| 3. Games list and table mockup in PUDL, clickable, as extension windows, maximised and at the floating window size | Mockup Designer | 90 minutes | mockup to the Director, then Paul |
| 4. Host services `host.models`, `host.ask` and `host.data` in the SDK and in Dinah | Dinah side, placed by the Director | set by the Director | landing in Dinah and an SDK release |
| 5. Model seats: request, bio, talk, retry, fallback, usage, against a stand-in host | Engine Developer | 90 minutes | second review |
| 6. The extension's views built to the approved mockup, signed and installed in Paul's Dinah | Engine Developer and Mockup Designer | 2 hours | Paul plays |
| 7. Spades, then Bridge, as rules modules | Engine Developer | 90 minutes each | a release each |

*Note.* The Director set these boxes on 9 December 2026. A box that runs out is reported with what is left and why. Each landing has a test that fails before it and runs only the suites it touches. Dinah's own changes go through one hosted gate by way of the Integrator and are handed over from a clean clone of the exact commit. The `dinah-games` repository has no remote yet, and nothing of it is pushed until Paul decides where it lives.

## Questions decided

1. (Q34) Should a table have its own usage cap? Paul decided on 9 December 2026 that the cap is optional and off by default. A person who sets one when opening the table sees it at the table, and the table pauses at the end of the hand that reaches it.
2. (Q35) Should an AI-only table pause when no window shows it? Paul decided that closing the table's window pauses the table, with no test of visibility and no waiting period. Under G8 the pause is immediate, and the table resumes from its last saved move.
3. Should game play count against a provider's shared allowance? The Director decided on 9 December 2026 that it counts in the usage readouts and never blocks a call.
4. Should the games ship in products built on Dinah? Paul decided on 9 December 2026 that they are an extension that such products do not ship by default, and that nothing should stop a person installing it.

## Open questions

1. Should every game stay inside one Games extension, or should each game become an extension of its own? I recommend one Games extension for now. A game of its own needs Dinah to gather several extensions into one Games list, which is new host contract, and splitting later changes only how the games are packaged.
2. Should the `dinah-games` repository be private or public on GitHub? I recommend private until the first playable release, as pudl-poker is, and public afterwards beside the SDK and the Git extension.
