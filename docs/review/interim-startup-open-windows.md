# Interim startup painting for open chat windows

The startup paint set comes from Dinah's saved layout after dinahUIState.ready. Every chat-session key in open is started unless the same saved layout lists it in min. The startup code does not consult PUDL's current state, seen or shown to select this set. The existing layout-settlement boundary, scoped rendering/picture waits and ten-second overall startup limit remain in place.

This intentionally constructs fully covered non-minimized windows as well as partly visible ones. It trades additional startup memory for correct painting until the documented content-visibility query is adopted. Minimized quiet windows and chats absent from the saved open list remain lazy. Existing queued/interrupted work behavior is unchanged. The separate visibility-based candidate b818bff3 remains the eventual replacement.

The new startup-open-windows browser fixture restores a partly covered window, a fully covered window, a minimized window and a front window; a fifth chat is absent from the saved open list. It checks the overlap preconditions, verifies the old seen policy excludes the partial window, checks saved rows without raising either covered window, and asserts no minimized/closed view or history read. The three existing lazy-background fixtures now explicitly minimize their background chat, preserving their intended ingestion, wake and Diagnostics coverage under this interim startup policy.

Browser verification is pending. The candidate is based on 55e8635a and changes no dependency pin, Go method or profile data.

Verification passed on clean 61e2f843 with the sibling dependency fixed at 444129580fb6f8f8d3ce3248a09f8df97c6699ac. Local and clean-clone go build ./..., go vet ./..., product/fixture ESLint and JavaScript syntax checks passed. The new browser fixture ran alone through scripts/with-test-lock.ps1 in ticket 8096, acquired at 21:12:40 and passed at 21:12:47, with the profile package also passing.

Focused ticket 8097 acquired at 21:13:05, produced phase output immediately and completed at 21:14:35 with all eight suites green: startup-open-windows, startup-hidden-wake, startup-unbuilt-traffic, chat-residency-diagnostics, startup-saved-copy, startup-layout, startup-stable and startup-pictures. Both wrappers joined their owned processes and released their leases. The exact candidate, scripts, logs and invented-fixture artifacts are preserved under the temporary directory fe-startup-open-windows-61e2f843. No live window, profile data or native visible instance was used.

The receiving reviewer should take frontend/startup-open-windows, whose final follow-up changes only this record after the measured code commit. Full-suite, hosted and installation checks remain receiving work. The fully covered startup memory tradeoff is intentional and remains until the visibility-based replacement is adopted.
