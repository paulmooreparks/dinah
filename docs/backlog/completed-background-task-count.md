# Clear completed background tasks from the active count

Paul deferred this fix on 5 December 2026 until a planned installation was done.

On 4 December 2026 at 11:30:38, the Integrator watcher for run `47258945305` recorded `done`. No `gh` process remained. The chat execution record still counted the watcher as active both before and after the switch to Antigravity.

When work resumes, verify that a completed watcher drops out of the active count without a provider switch and stays out after switching. In a separate control, switch providers while a task is demonstrably running. Check the process and its execution record on both sides of the switch, then let it finish and verify that the count clears. Whether a switch loses a live task remains an open question.

A provider switch now drops the previous provider's background tasks (7 December 2026), which covers the count after a switch; a completed watcher without a switch is still to be checked.
