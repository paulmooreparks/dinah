# Hosted test selection

This branch removes duplicate hosted execution and selects expensive checks from changed paths. It changes no product code or test assertion. The upstream smoke set and local lock priority are delivered separately.

## Changes

- The Windows guards job retains ESLint, npm audit and the listed-test check. It consumes terminal Go test outcomes and browser suite outcomes from the full jobs instead of running those tests again. Missing, failed, unexpectedly skipped or duplicate outcomes fail validation. Linux Go guards retain their existing execution.
- The skin-paints suites and group-controls use Standard and Bevel on ordinary runs. They retain all skins for PUDL, theme, skin, appearance or CSS changes and nightly runs. Local runs default to the full set. The reduced-motion axis is removed from appearance-followup, companion-themes, group-controls, skins and web-skins, while their assertions and remaining axes are unchanged.
- Vulnerability scans run on every master run, nightly, when module or package files change, and when change selection is unavailable. Their platform matrix is unchanged.
- The five-platform build matrix runs on master only. Nightly runs test without publishing. The nightly schedule is 02:17 Singapore time.
- A master push may reuse the browser, guards and cold-start results from a successful Build workflow's identical Git tree. The full Go suite remains unconditional and master vulnerability scans run even when other results are reused. The proof also binds the extension revision, required checks and appearance and vulnerability coverage. Every extension checkout uses the revision resolved by the plan job. A sample-only proof cannot satisfy a full appearance run, and an unscanned proof cannot satisfy a required scan.

The planner searches the latest 20 successful workflow runs. It rejects foreign repositories, fork pull requests, missing or expired artifacts and incompatible proofs. An unavailable proof runs the selected tests. An unavailable extension revision fails planning. The final gate rejects failed or unexpectedly skipped jobs; it emits a proof only after a fresh successful test set. Reused runs do not mint another proof. Builds retain direct dependencies on every original blocking job and the final gate. The first deployment therefore runs tests because older runs have no proof artifact.

The outcome artifacts contain only test identity and terminal status. Existing native diagnostic extraction, staging and upload boundaries are unchanged. Local private guards and the local full-run behavior remain in place.

## Verification

The seven affected suites passed with sample selection in 84 seconds: skin-paints, skin-paints-2, group-controls, appearance-followup, companion-themes, skins and web-skins. Their report is in the local temporary directory dinah-hosted-cuts-appearance-sample.

Nine Node contract tests passed. Seven offline planner scenarios exercised successful reuse and rejection for a different tree, foreign repository, fork, expired artifact, changed extension and skipped check. ESLint passed. Actionlint 1.7.12 accepted the workflow. The older validator did not recognize the existing macos-15-intel runner label, so validation used the current version. The private profile guard and commit scan are recorded in the handoff.

No hosted workflow, complete Go suite or full nightly appearance matrix was run for this branch. The change needs its first hosted execution after integration. No push, install, tag or release was performed here.

## References

The workflow uses documented [job dependencies](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-jobs), [workflow run metadata](https://docs.github.com/en/rest/actions/workflow-runs) and [artifact metadata](https://docs.github.com/en/rest/actions/artifacts). The selector and gate have offline failure-path coverage so missing metadata cannot silently grant reuse.

The runner on this branch retained its original null-safe Only condition. Added selection contracts confirm that the default lists every suite and all eight shards partition that inventory once. Hosted guards run these contracts before handoff integration.

The initial hosted candidate exposed two existing workflow guards that require unconditional Go execution and direct blocking scan dependencies. The workflow now preserves both rules, with no change to tools/vulnguard. The final-gate tests reject a failed fresh Go or scan job even during reuse.

The repair passed go test -count=1 ./tools/vulnguard with the guards unchanged, all eleven Node contracts, offline planner checks for master scanning and gate-branch selection, and actionlint. The complete local scripts/guards.ps1 run passed, including its 69 browser suites in 121 seconds. The separate private profile run passed without skips in 10.638 seconds.
