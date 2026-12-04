# Live transcript redraw cost

The comparison uses the frozen Sunday `432a5566` and close-completion candidate `e5dec12ac7d113c2769764000a2be3faa94df5db`. Both programs run in owned hidden native hosts, with a headless Edge shell client. No installed profile or open customer window is changed. Each run uses the same invented warmup and eight-tool workload. The source correction branches remain separate from this measurement record.

The external comparison runners are `redraw-sunday.cjs` and `redraw-current.cjs` in `<temp>/dinah-jumping-20261203`. Their whole-run layout and screencast capture begin before warmup. They explicitly identify the drawable log and distinguish warmup, deliberate scroll transition, baseline and second turn. Each sample records the log object identity and admitted DOM tool-row count. Replacement counts compare adjacent identities, including a return to an earlier identity. Counts by tool-row bucket measure the admitted display steps and not provider-native step timings; the count-zero bucket includes initial reply work. Frame observation can miss a replacement which occurs and disappears between frames. A scrollback reader may intentionally admit no additional tool rows at all.

The earlier `ef552a04` fixture was executed against the current candidate, without modifying that fixture or the paused receiving branch. The resulting 47-pixel extent contraction equals the measured pin height plus its margins and the exact counterfactual change. Client height, text, log identity and hidden dock all remain unchanged. Artifacts under `<temp>/dinah-hidden-restore-20261203/scroll-transition-e5` retain geometry and every sampled transition frame. The current live top run also records that 47-pixel contraction as its pin hides, with no log identity change. The transition remains part of the whole-run evidence and is excluded only from the subsequent reader-position assertion by its explicit phase.

The current scrollback run admits eight tool rows to storage and completes with its reading position unchanged, zero log replacements during the second turn, 309 recorded frames and zero page errors. Its warmup has 41 observed replacements. Sunday also preserves the reading position and has no replacements during either turn, with all eight tool rows admitted to the DOM in the second turn and 367 recorded frames. The two runs preserve reader position through different admission behavior.

| Run | Warmup replacements | Tool-turn replacements | Recorded frames |
| --- | ---: | ---: | ---: |
| Sunday tail | 0 | 0 | 326 |
| Current tail | 33 | 22 | 431 |
| Sunday scrollback | 0 | 0 | 367 |
| Current scrollback | 41 | 0 | 309 |

| Admitted tool count | 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Sunday tail replacements | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| Current tail replacements | 7 | 2 | 2 | 2 | 2 | 2 | 2 | 1 | 2 |

All four runs complete with no page errors or dropped screencast frames. No sampled stream frame uses a hidden log or shows a height contraction exceeding two pixels. Both reader runs stay at scroll top zero. Current tail following stays within two pixels of the end, compared with 67 pixels in the Sunday tail capture. The current tail verifies the full stored, model and rendered replies, including the warmup. Different provider outputs preclude comparing elapsed turn duration as renderer cost.

The current tail run records 146 display reads and 142 admission checks across warmup and stream. Each admitted full copy can replace the visible log through `refreshDisplay` and `presentHistory`; the source still protects final admission and avoids replacing the scrollback reader's page. The replacement counts expose remaining renderer work even where the visible position stays stable. They do not measure CPU time or establish compositor flicker. A future optimization should reconcile changed rows in place while preserving the existing admission fence and terminal reconciliation contract. It requires its own failing-before fixture and measured comparison. This record ships no renderer correction.

All four original run folders, including their phase-marked layout JSON, feed, receipt, screenshots and complete timed frame sequence, are retained under the jumping evidence root with names `redraw-sunday-tail-01`, `redraw-e5-tail-01`, `redraw-sunday-top-01` and `redraw-e5-top-01`. The analysis script, full replacement event counts and inspected contact sheet are `analyze-redraw.py`, `redraw-comparison.json` and `redraw-contact.png` under the hidden-restore evidence root. Native WebView compositor acceptance is separate.
