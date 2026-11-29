# Tool history cache repair

The history cache retained complete tool output allocations after saved rows had been truncated. The legacy path kept every content fragment. The snapshot path kept a small substring that could still refer to the complete output allocation.

Both paths now retain a copied prefix of at most 16 KiB per call. The legacy path separately counts the full content bytes and separators, preserving the saved row's prefix and omitted-byte disclosure when content or titles change. Snapshot replacement and split-token redaction retain their existing behavior. No saved transcript format changes.

The heap regression records 24 distinct large completed results, collects garbage, and keeps the History reachable while measuring retained heap. Before the repair, both paths retained about 25.6 MB and failed the 8 MiB allowance. Both pass after the repair. Compatibility tests compare legacy live and replay recording against the previous complete-string rendering, including empty content, appended content, title changes and terminal rows. A snapshot test verifies authoritative replacement and the exact truncation disclosure in both live and replay paths.

Validation uses Go 1.26.11. The complete internal/sessionhost package passes. The tracked-files guard and commit scan are recorded in the handoff after they run.

This repair bounds cached tool prefixes only. The overall budget for closed chat controllers and the native renderer's memory attribution remain separate work. Installed programs and user settings were not changed. The Integrator should receive this branch and run the hosted gate before integration.
