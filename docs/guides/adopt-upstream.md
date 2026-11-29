# Adopting upstream UI releases

The integrator runs `pwsh scripts/adopt-upstream.ps1 -Library pudl -Version 0.112.1` or the equivalent command with `-Library yavc`. The version is a stable `x.y.z` number without a leading `v`. The command needs Python 3.11 or later, PowerShell, Git, Go, authenticated GitHub CLI 2.104.0 or later, the sibling extension checkout and the module dependencies already cached locally. It runs from the repository root on clean `master`, equal to local `origin/master`. It fetches no branch or module dependency.

Add `-DryRun` to perform the same release, archive, pin, notices and output-boundary verification in temporary storage. Dry run changes no working-tree file, index, branch or commit. Both modes download the requested release assets and release-verification metadata. Temporary clones contain only tracked source; local extension sources must also have no tracked changes.

## Combined adoption

Run `pwsh scripts/adopt-upstream.ps1 -Library pudl+yavc -Version <pudl> -YavcVersion <yavc>` to take both releases in one commit. `-YavcVersion` is required for combined mode and refused for a single-library run. Both versions must be stable and cannot downgrade their existing pins.

The command verifies both releases with the same checks and attestation requirements as their single-library paths. The tracked PUDL requirement remains in force. It then requires the applet release to name the exact PUDL version being adopted and contain the same distribution paths, lengths and SHA-256 values as the verified PUDL payload. An omitted, extra or different file refuses the pair. Neither release is applied until both verifications finish. The two PUDL destinations and the applet destination are prepared in one staging checkout; records and notices are generated there before the bounded diff is applied.

The combined receipt has `library: "pudl+yavc"`, `version` for PUDL and `yavcVersion` for the applet release. Its `previous`, `digestOld`, `digestNew` and `attestation` fields are objects keyed by `pudl` and `yavc`. It has one `commit` and one combined `files` list. The commit body records both release URLs and attestation outcomes. `-DryRun` verifies the pair and prepares the same receipt with `commit: null`, without changing the live checkout or index.

## Verification and policy

PUDL's tag must resolve to the source commit named by its distribution manifest. The archive must match its published checksum, GitHub's asset digest and length. The distribution manifest must match GitHub's digest. Every extracted distribution file is checked against its declared length, SHA-256 and SHA-384, with no missing or extra distribution files. Both proposed vendor copies are checked against that verified payload. VERSION is host metadata in addition to the released files.

Yavc.App requires its release record and content archive to have verifying GitHub attestations bound to the repository, content-release workflow, tag and source commit. The record checksum, published and internal manifests, aggregate digest and every archive file are verified. Dinah keeps content, support, LICENSE and manifest.json; the bundled PUDL and declared demonstration hosts are not shipped twice. Equal PUDL versions require equal bytes. Patch differences require the same major and minor versions. A minor upgrade uses combined adoption so that the host and applet PUDL change together.

`cmd/dinah-desktop/frontend/upstream-releases.json` holds the current release pins and `pudlAttestationRequired`. Before the first attested PUDL adoption, an absent attestation is reported as `not published`. A present attestation must always verify. Both the ZIP and distribution manifest must be attested together, with signer `paulmooreparks/pudl/.github/workflows/release-attest.yml`, source ref `refs/heads/main` and the exact release commit. Self-hosted signers are refused. A partly attested release is refused. A successful attested adoption sets the tracked requirement to true. Later missing attestations are refused. The command never turns the requirement off; doing that requires a visible hand edit. API, authentication and network failures are errors, not proof that an attestation is absent. Yavc.App always requires attestation.

## Prepared update

All release checks, record changes and notice generation finish in a private staging checkout before the live checkout is touched. Notice generation uses cached Go dependencies with network module downloads disabled. The command rechecks the original HEAD, branch, index and tracked working tree before applying the prepared changes. Untracked files colliding with a vendor or record output are refused.

The output allowlist contains the desktop and bus PUDL folders, the applet folder, upstream-releases.json, PUDL.md, YAVC.md, content-applets.md, the release-test digest and the two generated notice files. The staged diff must match the prepared path list before commit. A write or commit error leaves any partial local diff for inspection; the command never resets or stashes it.

The command creates one adoption commit with the release URL and attestation outcome. It runs no tests, pushes nothing, installs nothing and creates no tag or release. The integrator runs the guard, scan, extension check and prescribed release/smoke checks afterwards under the merge guide.

The final stdout line is JSON with `library`, `version`, `previous`, `commit`, `digestOld`, `digestNew`, `attestation` and `files`. The commit is null in dry run, or if nothing changed. For Yavc.App the digests are the content-manifest aggregate. For PUDL they are SHA-256 of the compact, path-sorted distribution inventory using path, bytes and sha256 fields, excluding host VERSION metadata. The tracked PUDL record separately retains the upstream manifest and archive digests.

## Script checks

Run `python scripts/test_adopt_upstream.py` for offline verifier tests. They cover attestation policy and its one-way latch, API errors, path traversal, aliases, corrupt/missing/extra ZIP entries, link rejection, SHA-384, checksum mismatch, pin compatibility, output boundaries and checkout preconditions. Combined tests cover a matching pair in one commit, a mismatched bundle, missing attestations on each required subject, required version arguments and a write-free dry run. Tests use invented bytes and isolated Git repositories. No browser suite is needed for this command because it changes no product UI.
