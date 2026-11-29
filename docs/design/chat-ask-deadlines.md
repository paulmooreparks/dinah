# Chat ask deadline reports

The asynchronous chat ask keeps its existing deadline and terminal invocation status. An invocation whose deadline passes is still stored as timeout. The completion wording distinguishes the target working on this request from a request waiting for connection, queue admission or steering delivery.

A host-owned deadline notice belongs to the broker execution context. The native ask handler supplies a callback backed by request-specific atomic progress. Admission and reservation alone do not mark the request started. Starting its turn, or confirmed steering delivery into an existing turn, marks it started. Resolving that capture marks it finished. An unrelated active turn cannot satisfy this test.

Either the executing handler or the broker reader can observe expiry first. Both snapshot the same notice into the terminal invocation's Text before persisting it. A report with that text describes the deadline without the generic timeout/error heading. A request that never started retains Timeout in its notice. With no live execution evidence, including recovery after restart, the generic timeout report remains; the host does not infer that another chat is still working.

The notice says whether the request had entered a turn at the time of the check. A still-running request says that it had not answered within the deadline. A request whose capture completed at the boundary says the turn finished but the answer was not returned within the deadline. These are observations at expiry, not live status after the report is delivered.

Expiry retains the existing cancellation and queue-removal behavior. The invocation no longer waits for the answer and cannot deliver a later turn result. Its completion states that limitation. This change introduces no late-answer channel, extends no deadline and restarts no work. Caller cancellation remains cancellation and does not use the deadline notice.

Verification covers the original misleading formatted report, the difference between queued and started requests, confirmed steering, completed captures, and both handler-owned and reader-owned expiry with notice persistence across a broker reopen. Package gates and guard results are listed in the handoff.
