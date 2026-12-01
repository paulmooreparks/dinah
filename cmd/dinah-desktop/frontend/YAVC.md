# yavc.app content release

<!-- upstream-adoption:start -->
The current applet release is v0.2.129. Its bundled PUDL version is 0.114.0; the host supplies 0.114.2.

Equal versions require identical PUDL bytes. A patch difference requires the same major and minor versions. Release provenance and attestation status are retained in `upstream-releases.json`; product checks and installation are separate.
<!-- upstream-adoption:end -->

`yavc/` holds the portable Editor, Docs, Diagrams and Slides applets from yavc.app, as one release set, unchanged. The plan for adopting them is [docs/design/content-applets.md](../../../docs/design/content-applets.md).

| Item | Value |
| --- | --- |
| Producer | https://github.com/paulmooreparks/yavc.app |
| Release | v0.2.129, commit `3e50815e9f0d9f541b48b78afc30ba101b210f53`, [release](https://github.com/paulmooreparks/yavc.app/releases/tag/v0.2.129); GitHub attestation verified |
| Manifest digest | `dcd770c766cf8f9669e8a91032398125b0fd152d574d437ef604faf8edd14dcf` |
| Applets | Editor 46.37.67, Docs 1.37.69, Diagrams 0.46.17, Slides 0.65.12 |
| PUDL | 0.114.0 at applet build; host 0.114.0 |

The release's own `manifest.json` is kept beside it. Dinah ships the release's `content/`, `support/` and `LICENSE`. It leaves out the release's `pudl/`, because the applets load Dinah's copy, and its demonstration hosts (`lab/`, `workspace-lab/`) with their `go.mod` and `go.sum`. `yavc_release_test.go` checks the aggregate digest, and the length and SHA-256 of every file, against Dinah's tree. The PUDL release in the table is compared with `pudl/VERSION`. Their major and minor versions must match. Equal versions also require every bundled PUDL file to match byte for byte; different patch versions do not use the applet release's PUDL hashes. Independent PUDL adoption still verifies the upstream distribution before replacement, and the editor and document smoke suites cover the temporary patch difference.

To take another release, download its three assets (`yavc-content-VERSION.zip`, `.manifest.json` and `.sha256`) from the release at https://github.com/paulmooreparks/yavc.app/releases, check the ZIP's SHA-256 against the published one, extract it into an empty folder, compare the archive's `manifest.json` with the published manifest and verify the digest and every file, then replace `yavc/` whole with the same parts and change the digest in `yavc_release_test.go` and the table above. yavc.app's `docs/content-release-downloads.md` describes the assets. Nothing in `yavc/` is edited by hand; a change goes to yavc.app.
