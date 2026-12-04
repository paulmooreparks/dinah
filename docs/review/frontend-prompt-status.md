# Frontend prompt status

The page consumes the current outstanding native prompt fact from the session host. Preparation, admission reservations, queued work, switch work and notifications outside a prompt do not establish Working. Permission and failure projections retain their Waiting and Stuck presentation independently of that prompt fact.

## Session reduction

Events and catalog results enter the same session-store reducer. The reducer applies session information, Working, queue, background entries and subagents before notifying subscribers. Retained transcript models receive session snapshots through that accepted notification, so a rejected snapshot cannot update an offscreen model first. Unversioned saved-only catalog results cannot supersede a versioned live owner.

A direct session or Team member snapshot already contains the host's execution projection. It takes precedence over the aggregate fallback, whose independently scheduled publication may arrive later. The page no longer infers Working from a background entry whose type happens to be `turn`. Rendering does not invent permission or failure state.

## Owner and version ordering

Versioned session Info includes `stateEpoch`, a positive canonical decimal string identifying owner construction order within the desktop process. The existing StateClock allocates it with one atomic increment. `stateGen` still identifies the owner and `stateVer` orders that owner's snapshots under the conversation mutex. Catalog results and events use the same `InfoVersioned` stamp.

The page compares epochs by decimal length and lexical order, without JavaScript numeric conversion. A lower epoch cannot replace a higher one, even when its generation was unseen or has been evicted from the bounded legacy-generation filter. Equal epochs require the same generation and an advancing version. A reread may apply an equal version. Missing or invalid stamps cannot overwrite an accepted epoch-stamped snapshot. The supplementary legacy filter retains at most eight previous generations per existing ordering record and is cleared when that owner is forgotten; correctness for session snapshots does not depend on that cache.

An attachment change on the same conversation keeps its epoch and advances the existing version counter when a snapshot is taken. Replacing the conversation on that same native attachment allocates a newer epoch. Construction order alone grants no publication authority. The backend's current conversation, attachment and outstanding-prompt observation checks remain necessary and unchanged.

## Host replacement

The normal native entry creates one App and its Wails window within one process lifetime. The external observation browser can survive that host. The shell rotates its authentication cookie, but authentication is not the ordering reset contract.

The existing bridge server epoch is embedded in its generated client script. Before dispatching an EventSource message, the client compares the message cursor's server epoch with that pinned value. On a mismatch it stops dispatch, rejects pending bridge calls, closes the old EventSource and reloads. Subsequent local dispatch and delayed fetch results are refused while navigation starts. The replacement document has fresh reducers and accepts that host's reset owner epochs. Reconnect and resync within the same server epoch keep their existing behavior. This adds no persistent registry or database schema.

## Verification boundary

Invented reducer and browser fixtures cover subscriber observations, catalog/event interleaving, held responses across twelve owner replacements, unseen old generations, malformed stamps, decimal epochs beyond JavaScript safe-integer precision, retained transcript state, and separate permission/failure presentation. Sessionhost tests cover concurrent owner allocation, conversation replacement on the same attachment and stale observation rejection. The bridge regression executes the actual generated client before navigation and then drives a real external browser against a replacement HTTP host.

The external browser regression is selected with `-tags bridgebrowser` and requires Node, Playwright and the configured Windows Edge executable. It does not introduce browser dependencies into the default bridge unit suite. The receiving gate must run that selection explicitly rather than treating the default suite as external-browser coverage.

The fixture surfaces are the window badge, sidebar and Team member state. The actual chat-lookup handler is covered by the backend projection tests. These checks do not establish real Antigravity behavior or the cause of a previously observed live status discrepancy. Integrated receiving must observe a real bus-triggered Antigravity prompt on all four surfaces through request and terminal response, using an isolated profile and an immutable candidate.
