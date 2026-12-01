# Interim startup painting for open chat windows

The startup paint set comes from Dinah's saved layout after dinahUIState.ready. Every chat-session key in open is started unless the same saved layout lists it in min. The startup code does not consult PUDL's current state, seen or shown to select this set. The existing layout-settlement boundary, scoped rendering/picture waits and ten-second overall startup limit remain in place.

This intentionally constructs fully covered non-minimized windows as well as partly visible ones. It trades additional startup memory for correct painting until the documented content-visibility query is adopted. Minimized quiet windows and chats absent from the saved open list remain lazy. Existing queued/interrupted work behavior is unchanged. The separate visibility-based candidate b818bff3 remains the eventual replacement.

The new startup-open-windows browser fixture restores a partly covered window, a fully covered window, a minimized window and a front window; a fifth chat is absent from the saved open list. It checks the overlap preconditions, verifies the old seen policy excludes the partial window, checks saved rows without raising either covered window, and asserts no minimized/closed view or history read. The three existing lazy-background fixtures now explicitly minimize their background chat, preserving their intended ingestion, wake and Diagnostics coverage under this interim startup policy.

Browser verification is pending. The candidate is based on 55e8635a and changes no dependency pin, Go method or profile data.
