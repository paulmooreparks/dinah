# Games

Status: plan of the Dinah Games Team Lead, accepted by the Software Director on 9 December 2026 and changed the same day by Paul's ruling that Games is a Dinah extension (G8). The decisions Paul and the Director made on the way are listed at the end.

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

- Each game is an extension of its own (Paul, 9 December 2026), so Hold 'Em, Spades and Bridge install, update, disable and remove separately. They share the table engine as a Go library.
- The engine and every game live in one public repository, `github.com/paulmooreparks/dinah-games`, which Paul wants as the showcase for Dinah extensions. It builds against the public SDK and without Studio's source, under the Apache 2.0 licence, as the SDK is, with Paul Parks as the copyright holder. Its engine packages use no operating-system service directly, so a backend can later move to the WASM guest that `docs/design/extension-isolation.md` recommends without rewriting the game logic.
- A game's windows are its extension's views, drawn in its sandboxed frame with the host's PUDL assets, like the Git extension's windows. Each game's own window lists its tables and opens a new one, so no extension has to own a Games list that spans the others.
- The table window drives play. A host callback is valid only during the action that received it, so the backend cannot ask a model on its own; the window calls an `advance` action for each model move and a `move` action for the person's, and each action saves the table before it returns. Closing the window cancels its pending action and stops the calls, which is Paul's rule that a closed window pauses the table. Because every move is saved, the table resumes where it stopped, mid-hand if need be, when the window opens again.

### G9. Dinah gives extensions three new host services

The extension needs two things the contract does not yet offer: asking a model as a player, and keeping its own data. They are added to contract 1 as host services, with new permissions that the installation screen shows.

| Service | Input and result | Permission |
| --- | --- | --- |
| `host.models` | Returns the providers and models the person has set up that can play, each with its display name, cost unit and whether it runs on this computer. | `models.ask` |
| `host.ask` | Accepts a provider, a model, a system prompt, an input, whether the answer is JSON, and the most tokens the answer may use; returns the text, the provider, the model and the cost, and the cost also when the call fails. It ends when the action is cancelled or its deadline passes. | `models.ask` |
| `host.data` | Reads, writes, lists and deletes named JSON documents in the extension's private data folder, which Dinah already removes with the extension. | `data.private` |

`host.ask` is the window's side of the player port the Dinah Team Lead built on 9 December 2026 (`internal/players`, commit c995c364): every tool refused, nothing reaching a chat, a transcript, the judge store or the person, two calls at once per provider apart from the judges. The installation screen says that an extension with `models.ask` spends the person's provider usage. The permission names and shapes are proposals for the owner of the SDK to settle. A host built before them refuses a package that asks for them, as the contract already says for new members.

The Dinah Team Lead built the services on 9 December 2026 for SDK v0.1.4, where the types are `AskInput`, `AskResult`, `DataInput` and `DataResult` in `host.go`. `host.ask` takes `{provider, model, system, input, json, maxTokens}` and returns `{text, provider, model, cost, error}`, with the cost present when the call fails; `maxTokens` defaults to 1024 and is capped at 32768. `host.data` takes `{op, name, document}` with `op` one of read, write, list or delete; a name is letters, digits, dots, hyphens and underscores, a document is JSON of at most 1 MiB, and an extension keeps at most 1,000 of them. An extension action may now run for 4 minutes, so a seat's clock of 120 seconds fits within one `advance`.

### G10. Games are found in the launcher under Games, and an open game adds its own menu

Dinah's rules for menus (`docs/design/menus.md`) put what opens a window in the launcher and keep commands in the bar, so a game is an entry in the launcher and the bar gains no Games menu. The launcher's categories are fixed in Dinah today, and an extension's views all land under Tools. An optional view member, `category`, lets a view say which launcher category it belongs in, from a list Dinah owns: Games is added to that list, and Tools remains the category of a view that gives none. A category Dinah does not know is refused when the package is installed, as unknown members already are, and the launcher hides Games while nothing is in it, as it hides Tools. Once a table is open, its window adds its own menu, Table, with Pause, End Game and Add a Player, as other windows add theirs; the site's table had the same menu.

### G11. A pack installs several extensions together

A publisher may bundle several extensions as a pack, such as a collection of card games. A pack is an archive holding the members' own signed packages and a small pack manifest, signed with the same publisher key, that gives the pack's name and its members. Installing it shows one consent screen listing every member and every permission they ask for, and then installs each member as an ordinary extension, which the person can still disable or remove alone. Settings shows the members under the pack's name; the launcher shows each game by its own name. The pack format is additive to contract 1 and changes nothing about a single extension, so it is built when the second game exists and not before.

### G12. Dinah warns before an extension first spends the person's model usage

Paul sees Dinah as a kind of operating system for AI: an application on a computer uses the computer's power, and an extension that asks models uses the person's tokens. That should be obvious and often is not. So the installation screen says that an extension with `models.ask` spends provider usage, and the first time such an extension asks a model in a run of Dinah, a toast says which extension is about to spend usage and on which providers, with a "Don't show this again" choice that Dinah remembers per extension. This is new UI and is mocked up before it is built.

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

Every game has a hand limit, a table setting kept by the table so that it works the same for every game. The game ends at the end of the hand that reaches it, and the game's rules give the final standings, highest score first, with level scores sharing the win. Each game gives its own default: Spades 100 hands, because nothing in its standard rules forces a game to end and a model that plays badly could otherwise keep a table going; Hold 'Em none, because its chips only move and a player who busts leaves. Spades is played to Pagat's standard rules, to 500 with no lower limit, with our own decisions marked where Pagat is silent.

The deterministic shuffle draws its numbers from SHA-256 of the seed and a counter, with unbiased rejection sampling of our own. It does not use math/rand, because the Go library promises nothing about its generators or its IntN giving the same stream on a later release, and replay depends on that stream never changing.

The table has no loop, timer or window signal of its own. Each `advance` makes one step and each `move` makes the person's move, and each saves the table before it returns; a second step while one runs is refused as busy, and pause, end and the other controls never wait for a thinking model. When too few players remain, the game's rules decide what follows: Hold 'Em ends the game, as the site does and Paul approved, while a game such as Bridge may say it needs a seat, and the table pauses until someone sits down. A cancelled step cannot save the usage its model call had already spent, because the host callback has ended, so the backend keeps open tables in memory and saves that usage with the next step. If the backend restarts first, the table loses that one call's figure; Dinah's own usage readout still counts it. When the rules give several turns at once, the table asks them one at a time in order, which Hold 'Em, Spades and Bridge never need.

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
| 1a. Move the engine from Studio into the new `dinah-games` module | Engine Developer | 15 minutes | done with step 2 |
| 2. Neutral table: seats, turn loop, clocks, views, tagged event log, replay, saving through the data port, the optional usage cap, the `advance` and `move` actions; a test-only trick-taking module with partnerships, bidding and a dummy to prove G3 | Engine Developer | 90 minutes | done in about 45 minutes with step 1a, 34 tests green (dinah-games 7cac47a); in review |
| 3. Mockup in PUDL, clickable, maximised and at the floating window size: the Hold 'Em window with its tables and a new table, the table with its Table menu, the launcher's Games category, and the usage toast with "Don't show this again" | Mockup Designer | 90 minutes | mockup to the Director, then Paul |
| 4. Host services `host.models`, `host.ask` and `host.data`, the view member `category` with Games, and the usage toast, in the SDK and in Dinah | Dinah side, placed by the Director | set by the Director | landing in Dinah and an SDK release |
| 5. Model seats: request, bio, talk, retry, fallback, usage; the Hold 'Em extension backend with its actions, against a stand-in host | Engine Developer | 90 minutes | second review |
| 6. The Hold 'Em extension's views built to the approved mockup, signed and installed in Paul's Dinah | Engine Developer and Mockup Designer | 2 hours | Paul plays |
| 7. Spades, then Bridge, each an extension of its own; the pack format once Spades exists | Engine Developer, and the Dinah side for packs | 90 minutes each | a release each |

*Note.* The Director set these boxes on 9 December 2026. A box that runs out is reported with what is left and why. Each landing has a test that fails before it and runs only the suites it touches. Dinah's own changes go through one hosted gate by way of the Integrator and are handed over from a clean clone of the exact commit. The `dinah-games` repository is pushed to its public GitHub home by the Integrator after the first review, with the forbidden-terms guard run on it first, since everything in it is public.

## Questions decided

1. (Q34) Should a table have its own usage cap? Paul decided on 9 December 2026 that the cap is optional and off by default. A person who sets one when opening the table sees it at the table, and the table pauses at the end of the hand that reaches it.
2. (Q35) Should an AI-only table pause when no window shows it? Paul decided that closing the table's window pauses the table, with no test of visibility and no waiting period. Under G8 the pause is immediate, and the table resumes from its last saved move.
3. Should game play count against a provider's shared allowance? The Director decided on 9 December 2026 that it counts in the usage readouts and never blocks a call.
4. Should the games ship in products built on Dinah? Paul decided on 9 December 2026 that they are an extension that such products do not ship by default, and that nothing should stop a person installing it.
5. Should every game be inside one Games extension? Paul decided on 9 December 2026 that each game is an extension of its own and that several may be bundled as a pack (G11).
6. Should the `dinah-games` repository be private or public? Paul decided on 9 December 2026 that it is public, as the showcase for Dinah extensions.
7. Should the bar have a Games menu? My answer, under Dinah's menu rules, is no: games are in the launcher under Games, and an open table adds its own Table menu (G10).


## Window decisions

Paul decided four questions on the mockups on 9 December 2026, and they cover all three games.

1. A table window opens maximised, and the tables list opens at the floating size.
2. The usage toast's wording stands: "Hold 'Em is using your models. Its players' moves count toward your Claude, Codex and Ollama usage." It shows once per extension in each run of Dinah, until the person ticks "Don't show this again".
3. Each model seat shows its usage on its plate.
4. Devin is offered as a player model like any other configured provider. Dinah is a general-purpose application, and other people using Devin may not have the restrictions Paul has.
