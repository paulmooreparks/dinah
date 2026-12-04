# Dormant restored recipients and startup warming

The application restore audit found that GroupChats excluded removed recipients but included a closed restored recipient still present in recipient_recycle. Startup could therefore reopen it because of old group activity even though its retained queue remained dormant.

GroupChats now applies the same recipient-recycle exclusion as the delivery wake paths. Manual registration or a new accepted addressed message removes the existing restored marker and restores ordinary group eligibility. The change is one query predicate in internal/bus/bus.go and preserves group membership and message bytes.

The new invented regression failed against the prior query in 0.244 seconds. Focused group, bin and dormant-restore tests pass from the final source in 0.692 seconds through the shared wrapper. The regression covers active membership, binning, closed Restore, a second bus handle simulating restart, new addressed input and explicit manual registration.

This is a bus metadata fix. It does not call a provider or enable public foundation deletion. Application bin mutation and recovery integration remain unfinished. No live-profile changes, installation, reset or restart occurred.
