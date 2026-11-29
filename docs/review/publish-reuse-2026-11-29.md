# Publish after identical-tree reuse

The first master run using reused test results built every platform but skipped publication. Its publish condition had no explicit status function, so GitHub's default success() prevented it from running after skipped ancestor jobs.

Publication now directly requires both build and test-gate. Its condition uses !cancelled() and explicitly requires both results to be success, master as the ref and a non-scheduled event. Skipped reused browser and guard jobs therefore do not block publication after successful builds and proof. A failed or skipped build or proof still blocks it. Existing build steps cannot ignore failures, and their aggregate result gates publication.

The regression reads the actual YAML condition and dependencies. It covers fresh master, reused ancestors, failed or skipped build and proof, cancellation, another branch and nightly execution. It also checks that build failures cannot be ignored. The complete tools/vulnguard package and actionlint passed. The next master execution must verify publication on GitHub; a local test or non-master gate cannot publish.

The status-function behavior is documented in https://docs.github.com/en/actions/reference/workflows-and-actions/expressions#status-check-functions. No hosted run, push, install or release was started while preparing this fix.
