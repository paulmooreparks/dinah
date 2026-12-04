# Foundation ordinary-message presentation

Foundation display previously took its preview from the first stored chunk only. A message streamed in small fragments could therefore expose just its first fragment. Any remaining text selected the ranged plain-text presenter, including ordinary Markdown responses shorter than the existing large-message threshold.

The display adapter now assembles one message when its complete text fits the existing 16,384 UTF-16-unit threshold. It reads at most one 64 KiB range and fences the result to the byte count captured with the message metadata. A later live append cannot widen that result. Text longer than the threshold keeps its existing preview and text-source reference. Messages with more than 49,152 UTF-8 bytes cannot fit the threshold, so the adapter does not read their bodies.

The existing encoded page admission remains in place after text assembly. A page may contain fewer rows when complete ordinary messages fill its byte allowance; the existing sequence cursor returns the remainder on subsequent reads. No schema, profile marker, capture format or whole-history reader changes.

Each displayed row also names the provider from its stored provider attachment. Attachment lookups are cached within the bounded page, and a later switch does not relabel older rows as the current provider.

## Verification

Focused regressions cover small streamed Markdown, ASCII/CJK/astral characters on both sides of the UTF-16 threshold, giant-message preview bounds, encoded page-budget admission and complete cursor traversal. A metadata-fence test appends more text after reading metadata and requires the earlier prefix. The same test switches provider through the supported store switch interface and requires the older row to retain its original provider.

The first focused run passed the text and page cases but exposed a fixture setup error: adding another attachment through the initial-attachment API is refused. The corrected fixture uses the supported switch interface. The corrected focused tests and the existing picture-cursor regression passed in 2.631 seconds under the shared test lock.

The complete build and vet passed. Profile tests initially skipped the private-term check because its environment was absent. The configured uncached rerun passed in 23.977 seconds with no skips. Browser and installed acceptance remain outside this backend checkpoint.

## Remaining rendering work

This change supplies complete ordinary text and provider attribution to the existing wire contract. Frontend receiving restores role-specific presentation. Missing historical kind uses generic tool counts and the stored title; missing elapsed duration uses Worked without an invented duration. Grouping covers only the admitted page rows, with a call starting from its first visible update when its earlier records are outside the page. Optional durable additions require separate approval.

## Existing presentation identities

The follow-up display projection adds providerSessionId and hostTurn from existing stored attachment and metadata fields. Host turns remain decimal strings, preserving the full unsigned integer range. Tools also expose toolCallId from the existing typed field, recorded title/status from the capture header and a small command when the existing typed input contains one. These fields enable page-local reduction without a history scan. Result content cannot override header status.

Typed fields are projected only for complete records and when the entire value fits the existing 8 KiB metadata allowance. Missing or oversized identities remain absent; identities are never truncated into a key that could merge unrelated calls. Call identity includes provider attachment and host turn. No category is inferred from title/command, and no duration is estimated from timestamps. Thought content remains in its stored logical row, which capture already joins until a role, tool or turn boundary.

The final focused group passed in 2.794 seconds, including full-range unsigned turn identity, repeated call IDs, status/result separation, missing/oversized/partial tool identity, ordinary text and picture cursor coverage. Build, vet and the configured uncached profile/private guard passed. The guard group took 11.056 seconds with no skips. No desktop application was launched for these backend checks.

## Live completion correlation

The runtime foundation terminal event now includes providerSessionId and decimal-string hostTurn from the same state used by message capture. The turn runner still owns its submission gate at CommitTurn, before the next StartTurn. A delayed display refresh can therefore associate a known duration with its recorded group without guessing from timestamps or the most recently visible turn. The caller's event map remains unchanged.

These fields extend only the runtime event projection. They add no duration to foundation message storage and change no profile marker, schema or capture format. Missing historical durations retain the untimed Worked label. Frontend duration retention must remain bounded and keyed by attachment plus host turn.

The terminal identity and existing foundation reply race tests passed in 6.414 seconds. They compare the terminal identity with captured metadata across consecutive turns at the upper unsigned integer boundary and preserve a known zero-second duration. Build, vet and the configured uncached profile/private guard passed; the guard group took 11.174 seconds with no skips.

The explicit delayed-emission regression starts and captures the next turn before emitting the previous terminal. The emitted terminal retains its original attachment, turn and duration. Both terminal regressions passed with the race detector in 1.441 seconds.
