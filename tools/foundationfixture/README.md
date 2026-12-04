# Foundation fixture loader

This harness loads copied Markdown through the normal foundation append API. Every Go loader file and command requires the `foundationfixtures` build tag. Normal product binaries contain neither the loader nor its source-data reader.

The loader treats each copied export as one opaque `context` message of kind `markdown`. It preserves the entire file, including ambiguous headings and fences, without claiming to reconstruct original message roles. Separate synthetic chats supply exact structured-message oracles.

## Copying the approved corpus

Run `copy-corpus.ps1` with the approved export root, its manifest and a new empty owned TEMP destination. The helper selects only `chats[].file` primary exports. It does not select conversation or recent alternatives and never opens an old profile.

The helper rejects source escapes and reparse points, opens originals without write sharing, creates destination files without replacing existing files and compares source/destination SHA-256 hashes. The private `copy-inventory.json` records exact selected bytes, counts and identities. Original exports and failed copy attempts remain intact. A retry uses a different empty destination.

## Building and loading

Build this command through the shared test lock:

```powershell
go build -tags foundationfixtures -o "$env:TEMP/foundationfixture.exe" ./tools/foundationfixture
```

Invoke it with explicit owned TEMP paths:

```powershell
& "$env:TEMP/foundationfixture.exe" `
  -profile "$env:TEMP/foundation-run/profile" `
  -corpus "$env:TEMP/foundation-corpus" `
  -workspace "$env:TEMP/foundation-run/workspace" `
  -report "$env:TEMP/foundation-run/load-report.json"
```

The default load includes every copied primary, an 80,000-message synthetic chat and a giant-field chat. The giant text matches the largest copied export's byte count, with additional 8 MiB tool input, output and structured metadata fields. These are ordinary typed text chunks rather than a new payload format. File hashes and synthetic text are generated with bounded buffers.

The command requires a new empty profile and uses `InitFresh` to create its format marker. It refuses paths outside TEMP and does not overwrite a report. Failure preserves the partial profile and evidence. The report separates copied-corpus loading, synthetic loading and giant-field loading. It measures no product startup, rendering or provider behavior.

## Oracles

Small fixture and copy-helper tests run with:

```powershell
go test -tags foundationfixtures ./internal/foundation ./tools/foundationfixture
```

Real-scale oracles operate on the completed owned load:

```powershell
$env:DINAH_FOUNDATION_FIXTURE_PROFILE = "$env:TEMP/foundation-run/profile"
$env:DINAH_FOUNDATION_FIXTURE_CORPUS = "$env:TEMP/foundation-corpus"
go test -tags foundationfixtures ./internal/foundation -run 'TestFoundationFixture80000Messages|TestFoundationFixtureCopiedCorpusRoundTrip' -count=1 -v
```

The 80,000-message oracle walks every page in order, verifies each ordinal and its complete text, checks encoded budgets and exercises duplicate event identities near the beginning, middle and end. The copied-corpus oracle streams every stored file back through text ranges and compares its original copy digest. Both retain private raw results under the owned run directory.

Setting `DINAH_FOUNDATION_FIXTURE_RUN` instead creates a new preserved synthetic profile for the 80,000-message oracle. Without explicit owned paths, the two real-scale tests skip rather than discovering data or accessing a default profile. Independent receiving must invoke them explicitly at the approved scale.

Additional synthetic tests cover scalar boundaries, giant typed fields, incomplete replay refusal, complete replay identity, metadata/escaping budgets, source-copy tampering, export fences and a reentrant export sink with one database connection. A test-only SQL driver decorator verifies that a range uses one ordered query and consumes a bounded number of rows. The decorator records no arguments or returned text.

The implementation owner still supplies the fresh-profile application and capture integration. Independent receiving measures that application's startup, chat open, scrolling and 1/2/4-chat memory on the frozen composition. Loader timing cannot substitute for those results.

## Provider replay boundary

The fixture's event IDs are invented storage-test inputs. Their idempotency tests do not establish provider replay identity and add no adapter identity or parser behavior. foundation.db remains the sole chat record, and reopening displays only its pages.

Provider reattachment requires a documented completed load/replay fence and documented association with a new turn started by Dinah. Replayed history is discarded. A provider without that distinction requires a later stage-2 file handoff on the same stable chat when the person sends; stage 1 cannot implement that handoff early. Interrupted turns remain interrupted in the store and cannot be repaired from replay. The implementation owner's final provider matrix must identify supporting contracts separately from these storage oracles.
