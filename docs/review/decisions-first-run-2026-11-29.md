# Decisions hidden check first-run isolation

The hosted failure on the Yavc.App adoption retained an unanswered request, an unselected Decisions list and an open Set Up Dinah window. The earlier first-run repair marked only the Judgements question as already shown. The general setup window has a separate saved flag and opens after a delayed startup offer.

An isolated probe against the adoption binaries created a request, opened Decisions, opened Set Up Dinah and performed the original single row click. The click completed but the row remained unselected and no detail heading appeared. This reproduces the hosted symptom without changing the adoption or product code.

The two Decisions checks now seed setupShown in their isolated home before the program or page starts. The cold-start check retains a fresh home. A regression waits for the actual scheduled SetupShown query to return, requires its result to be true, and verifies the setup window is absent before Decisions interaction. It introduces no retry, forced click or longer deadline. The existing answer, dismissal and navigation assertions remain intact.

The probe is retained locally under quality-decisions-probe-1795944095599 in the temporary directory. Verification outcomes are recorded in the handoff. The installed products and the person's home were not touched.
