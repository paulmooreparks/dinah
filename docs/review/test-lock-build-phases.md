# Test-lock build phases

The browser lock contract suite previously started its fixed 20-second wrapper completion wait while the wrapper was still compiling its process supervisor. A completion timeout with no child output could therefore come from compilation or a later admission/startup phase. Existing passing reruns did not distinguish those cases.

The suite now builds one supervisor before starting the wrapper and passes its absolute path through `-Supervisor`. The build has a separate 20-second bound and a build-specific error label. The wrapper's 20-second completion bound is unchanged. A build timeout ends that owned build tree, and no retry is added.

The wrapper retains its normal build path for other callers. It emits supervisor build start and finish markers, including elapsed milliseconds and exit code. A caller supplying a supervisor receives a reuse marker instead. Admission emits a lease marker with whether the lease was borrowed. The supervisor emits the actual child PID and start time after resuming the child in its owned Windows job. The new option is explicit and uses no persistent binary cache; its caller is responsible for providing a supervisor from the matching source tree.

The suite requires the reuse, lease and child markers and rejects an unexpected rebuild. An invalid supplied path fails before admission and never builds a replacement. A failed build records its completion status without admitting a lease; an exception before the build returns records `not_returned` instead of a stale exit code.

Local `go build ./...`, `go vet ./...` and the locked profile suite passed, with the private forbidden-terms guard enabled. The focused `browser-lock` suite passed with the original 20-second completion bound, and all nine wrapper contract tests passed, including failed-build attribution and rejection of an invalid supplied supervisor. The local locked run does not reproduce the hosted failures or establish their cause; future hosted failures will have separate phase evidence.
