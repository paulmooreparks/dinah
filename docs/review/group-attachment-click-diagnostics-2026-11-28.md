# Group attachment click investigation

The hosted browser suite timed out waiting for OpenPath after clicking the notes.txt attachment in message 2. The pushed change was documentation only. Four local copies passed with fourfold CPU throttling. No lost click, resolver failure or slow callback was reproduced, so the hosted failure remains unclassified.

The fixture resolves the document link and opens the system path with immediate async stubs. Extending the existing 30-second wait would not establish why a missing open call was missing. The source delegates attachment clicks through the message list and resolves the file before calling OpenPath. No product change is justified by the available evidence.

This branch adds failure-only observations to that fixture. It records resolver calls alongside existing host-call observations and temporarily captures pointerdown, pointerup and click targets around the attachment click. A failed click or open wait prints the input trace, recorded calls, notices, current address, viewer state and attachment markup, then rethrows the original error. The observer is removed in finally. Capture-phase defaultPrevented is the state before later handlers and must not be interpreted as the final event disposition.

The click, 30-second wait and original path assertion remain unchanged. There is no click retry. Product and vendored source remain unchanged. The diagnostics do not repair the intermittent failure or prove it harmless.

The modified group-attachments suite passed. A temporary control withheld the expected open record after executing the opening path. It failed the wait and printed the click events, resolver input, reached open stub, expected file path and closed viewer state. The control uses a shorter wait only to verify diagnostic output and is absent from the branch. Evidence and temporary sources remain in dinah-group-attachment-click-before and dinah-group-attachment-diagnostics under the temporary directory.

On resumption, this diagnostics-only change was rebased onto origin/master 5a61d6c8. The focused group-attachments suite passed in 7 seconds. The private profile guard passed without skips in 55.923 seconds. There is still no assertion, retry, timeout or product change.
