# Native startup observation

The hidden desktop test hook can retain the actual WebView2 shell document. This mode is opt-in and does not launch external Edge. Normal startup and the original external-browser test hook retain their behavior.

Set `DINAH_NATIVE_STARTUP_PROBE=1`, select a marked fresh profile through an absolute `DINAH_HOME`, and set `DINAH_SHELL_ENTRY_FILE` to an absolute receipt path outside that profile. Its parent directory must exist. The entry file contains PID-matched, content-free JSON instead of an external-browser sign-in URL. Normal page bindings do not expose the reporting method.

The receipt records Go main start, marker validation, app construction, shell listening, the native bootstrap and bounded bridge-call timings. The native page reports resolved UI state, completed layout/restored-chat settling and the startup cover hidden. It also records frontend phase timings, navigation timing and document visibility. The probe does not infer visible paint from a hidden window or flush OS caches.

The existing `hiddenDesktop` helper accepts `nativeStartupProbe: true`. Its `start` method waits for the owned child's native readiness report; `browser` and `page` remain null. It records process spawn to observed readiness with 100 ms polling resolution. A second start after stop reuses the same selected profile and WebView data for a warm process run. Preserve the prior report before relaunching.

Optional `initTrace: true` enables Go's documented initialization trace for attribution. Exclude traced runs and other diagnostic browser flags from acceptance timing samples. Report sample counts and distinguish process-cold starts from OS-cold or cache-flushed starts.

The initial diagnostic cold/warm smoke runs reached actual native readiness in approximately 3.14 and 2.34 seconds from Go main. They had initialization tracing enabled and are not acceptance samples. Bridge call maxima were below 48 ms in the cold run. Most frontend time occurred between state readiness and layout readiness. Startup remains under investigation; these observations do not clear the two-second target.
