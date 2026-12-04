# UI state cleanup and duplicate error reports

Software Director relayed Paul's report in message 480. Two cards reported a failure removing ui-state.json.pending, after the new state had already replaced ui-state.json. The cleanup later succeeded. The process holding the file at 14:37:33 is not identified; a scanner is only a hypothesis.

## Repair contract

Successful replacement is the save result. Removing the completed transaction record is cleanup. A failure in that final removal logs a warning and leaves the record for the next read or write to validate and retry. Failure before replacement, invalid pending data and an externally changed target still fail normally. A subsequent write cannot silently replace a still-held pending record; if it cannot establish its own transaction, it remains a genuine save failure.

The library supplies a diagnostic callback so the desktop records deferred cleanup in its application log; other hosts fall back to the standard logger. The callback cannot reenter statefile. It runs after the reporter lock has been released, while the caller's state-file serialization remains in force.

The page previously called settingsStatus with an error and then fail for the same event. The first call created a Settings notification, and the second created another notification. The status line is now quiet, and one plain error message is reported through fail. Raw diagnostic details remain in the application log and do not appear in the notification.

## Verification

The Windows regression uses a temporary file opened without delete sharing, according to [Microsoft's documented sharing contract](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilea). It fails on the prior source with the reported sharing violation even though replacement succeeded. After the repair, finish and the next read succeed, the new state is intact and the pending record remains. Closing the owned handle lets the next read remove the record. A separate test denies deletion on the target itself and verifies that a genuine replacement failure is still returned with the original target and recovery evidence intact.

The statefile package suite passes. Both focused finish tests pass after the added replacement-failure control. Statefile and desktop vet pass. The browser regression fails against the isolated old proof worktree with two notifications, then passes on the repair with one plain notification, diagnostic logging and zero page errors. The proof file is retained in the owned codex-display proof worktree; its failure is intentional.

## Profile-access audit

The lead launched no hidden desktop against Paul's profile during this work. Its page fixtures use a stub bridge, and its native-state tests set configOverride to t.TempDir. The held-file tests operate only in t.TempDir. Renderer and Quality have been assigned read-only audits of their own launch environments and fixture roots around 14:37:33. Those results are pending, so this record does not rule out every other agent or external process. No live UI-state file was read or changed for this repair.

Renderer's audit found that only its full Go gate was active at the reported instant; desktop TestMain redirected config to a temporary root, and the later browser/hidden jobs had not started. Quality's audit found its build ticket waiting, with no host or focused test active at that instant. Its hosts used explicit isolated DINAH_HOME roots. Neither audit found a path to the person's UI-state file in the reviewed activity. No historical file-access trace or inherited environment snapshot exists, so the holding process remains unidentified. This does not establish a scanner as the cause.

Independent source review and composed hidden receiving remain required. No installation, reset or restart is authorized by this record.
