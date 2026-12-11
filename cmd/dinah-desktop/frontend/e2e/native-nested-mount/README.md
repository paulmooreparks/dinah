# Native saved-chat presentation regression

This regression checks the native WebView2 page preview when many saved chats are restored into overlapping windows. A visible transcript and an unrelated Notifications rail can lose painted glyphs even when the page reports unchanged geometry, correct DOM content and correct hit-test ownership. The saved-chat window keeps its outer body and nests the applet mount so the parked status belongs to that body. The test must also prove the status and lazy-history contract.

## Test boundary

Use an invented profile only. Run the isolated, hidden desktop helper with an independently built desktop executable and stand-in provider. Never capture the person's desktop, read the person's chat history, use real provider credentials or install a test binary. Keep the test home, built executables, Wails staging copies, reference pictures, captured PNG files and receipts in a fresh directory outside the source tree.

The capture source is WebView2's page preview. It is not a recording of Windows' final desktop presentation. The probe records dispatch/completion times and pre/post page snapshots; only stable eligible brackets are scored. A passing result means the sampled preview pixels meet the gate. It does not establish continuity across blind intervals or clear another machine's desktop presentation.

## Functional check

Run the normal hidden browser suite `nested-chat-mount.js`. It checks a partly exposed parked status, the hidden waiting mount, a stable outer body, startup history admission, actual keyboard input, transcript-only scrolling and preserved reading anchor/focus across resize and cover/reveal. Retain the existing startup-history, covered-window, saved-chat and scroll tests.

## Pixel references

Generate references independently of the candidate under test. Use the same native WebView2 build, physical 3840 by 2079 preview, CSS viewport 3072 by 1663 at DPR 1.25, theme, font and invented marker. Generate a readable small three-window stack with a genuine stand-in provider update. The visible foreground text must be `Invented ticking-work control.`. Confirm that its DOM Range is inside the intended foreground chat and inspect the captured glyphs. Use the reviewed physical crop for the exact text and record the rectangle. Independently generate a readable static Notifications rail with the `What's New` heading. Record the physical crop and offset from the rail body. Do not use a blank or suspect frame as a reference. The analyzer writes the reference hashes and the chosen rectangles into its receipt.

The reproduced fixture's physical reference boxes are `[1491,1308,1757,1331]` for the local text and `[3330,230,3485,280]` for the rail heading, with offset `[65,126]` relative to the rail body. These are parameters for an identical fixture, not general screen coordinates or assumptions about another display. If the reference geometry changes, review it independently and supply explicit rectangles.

## Analysis

Run `native-nested-mount-glyphs.py` with Python 3, Pillow and NumPy. Use a fresh output directory for each run.

```powershell
python cmd/dinah-desktop/frontend/e2e/native-nested-mount-glyphs.py `
  <run-directory> <analysis-directory> `
  --local-reference <reviewed-local-preview.png> `
  --rail-reference <reviewed-rail-preview.png>
```

The analyzer requires equivalent pre/post DOM Range geometry, visibility and foreground ownership, matched topology/viewport/rail and an enclosing successful preview call. It scores local text and the unrelated rail separately, comparing actual glyph shape to the references. It reports inclusion/exclusion, observed event sequence coverage, phase counts and capture gaps. Exit 0 indicates sampled clean with adequate coverage, exit 1 indicates wrong pixels, and exit 2 indicates inadequate evidence. Inspect the output receipt and contact sheet; an inconclusive run does not clear the gate.

## Regression acceptance

Run original, nested mount and original again using freshly seeded copies of the same invented profile, provider peer, fixture layout and capture settings. The original and reverted runs must reproduce the wrong-pixel signature, while the nested run must satisfy the same unchanged analyzer. Actual provider text and tool completion must be observed in all arms. Keep the rail selection, foreground placement, actual body geometry and sample gaps in the record. A newly exposed body may legitimately start its applet; a wholly covered body must not read its history. Do not start every covered chat to obtain a passing image.

## Reproduce the capture

The fixture uses the pinned Wails v2.13.0 and go-webview2 v1.0.22 modules and the repository's normal hidden-desktop and browser-lock helpers. Install the locked browser test dependencies first; the fixture also needs Go, Node, PowerShell and the WebView2 runtime. The included source-only instrumentation patch and vendor overlays are applied to temporary archives of the selected revisions. The shared module cache and the checked-out product remain unchanged. Go overlay sources carry the `.go.fixture` suffix and acquire `.go` only in the temporary archive; they are not Go packages in the repository. No probe is compiled into an ordinary product build.

From a checkout of the reviewed candidate, choose a fresh absolute output directory outside the repository:

```powershell
$test = Join-Path $PWD 'cmd/dinah-desktop/frontend/e2e/native-nested-mount/run.ps1'
$out = Join-Path ([IO.Path]::GetTempPath()) 'dinah-native-nested-replay'
& $test -Out $out -Stage Build
& $test -Out $out -Stage References
& $test -Out $out -Stage Compare
```

The build stage pins the original revision `67635a7e13c1fc082c18dff2884a2ee7cbd87712` and uses the current committed checkout as the candidate. Override `-CandidateRevision` explicitly when checking another committed revision. It records both revisions and executable hashes. It prepares one invented 38-chat Foundation seed and a distinct workspace inside the output directory. Every capture run receives its own fresh copy of that seed. The provider is an isolated stand-in executable whose discovery is limited to its own directory; it emits the invented local marker and tool completion.

The reference stage produces `presentation-r1-3-baseline-cold-nested-ref` and `presentation-r1-3-baseline-cold-rail-ref`. Review the raw `preview` images alongside their `snapshot-*-pre.json` and `snapshot-*-post.json` records. Select the readable local text preview whose stable DOM Range belongs to the foreground chat. Select the readable rail heading from the rail reference. Record the file names, crop rectangles and hashes; do not assume a frame index from another run. The comparison stage produces `presentation-r1-38-baseline-cold-nested-A`, `presentation-r1-38-baseline-cold-nested-B` and `presentation-r1-38-baseline-cold-nested-A2`. A2 uses the exact A executable and a new seed copy. All three arms retain the raw preview call brackets, page snapshots, peer and engine event receipts, and runtime version.

Run the analyzer for each arm using the same reviewed references and explicit crop parameters if required. Expect exit codes 1, 0, 1 in order. A reference or workload failure must be investigated before relying on the result. Do not modify the pixel threshold or silently discard samples to obtain a pass. The original failure has been demonstrated on a physical 3840 by 2079 preview; the analyzer rejects different viewports rather than rescaling the oracle.
