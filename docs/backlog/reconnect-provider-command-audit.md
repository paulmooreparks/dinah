# Provider command state during saved-copy reconnect

The provider menu can retain its enabled entry while a saved chat reconnects, although the live command reports that it is disabled. The differences cover the disabled flag, its explanation and the provider items.

The startup-saved-copy browser fixture reproduces the same differences on master 3de74de5 and candidate d3e35729. The logs are `%TEMP%/fe-startup-reference/baseline/startup-saved-copy.log` and `%TEMP%/fe-startup-second/results/startup-saved-copy.log`. Both saved-copy cases reproduce it, including the case with an unresolved document preview. The no-saved-copy case does not.

The startup regression temporarily filters only these matching provider-menu differences in those two cases. Every other command audit remains active. Repair the command redraw and remove that filter together.
