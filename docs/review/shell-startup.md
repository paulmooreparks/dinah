# Shell and directory startup

The first usable endpoint contains the existing shell, stored UI preferences and the first bounded directory pages. A directory is ready when its catalog requests finish and its scheduled row rendering completes. The startup cover then lifts at a rendering opportunity. Restored transcripts and service completion have separate checkpoints.

The existing minimal saved/default window placement occurs before this endpoint, so the directory rows are visible in the proper pane. Transcript restoration and full view settling remain deferred. The 30-second watchdog continues to require full restored-view readiness even after the usable shell has appeared; a later shell-only report cannot overwrite an already completed full report.

The first state request uses a lightweight settings snapshot. Bus-backed identity, account lookup and missing-workspace probing run with the later full State request. Before the shell appears, the page holds service queries behind one page-lifetime promise. Stored UI state and directory reads proceed immediately. After the first rendering opportunity, that promise releases, the existing services start through the owned background-work runner, and restored views continue. Explicit actions after that point use their existing service paths.

The startup report distinguishes shell/directory readiness, restored-view settling and deferred-service completion. First-call and directory-call timestamps share the Go-main timeline. One diagnostic warm run also records process launch and initialization tracing. WebView2 environment creation uses the existing toolkit diagnostic event when available; unsupported precision is reported rather than inferred from another checkpoint.

The directory endpoint does not wait for applet/extension discovery, bus initialization, provider discovery, diagnostics or update work. Deferred failures retain their existing service error paths and diagnostics. The initial settings and bounded directory failure paths remain visible through the existing error presentation.

The shell font check uses FontFaceSet.ready after requesting layout through the CSSOM geometry API. CSS Font Loading Level 3 defines that promise after font loads and layout complete: https://www.w3.org/TR/css-font-loading/. The existing three-second missing-font bound is retained. Restored-view geometry continues to use its existing settling checks.
