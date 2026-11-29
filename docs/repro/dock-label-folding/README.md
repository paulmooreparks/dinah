# Dock label folding probe

Run the saved two-strip resize case from the repository root:

```powershell
pwsh cmd/dinah-desktop/frontend/e2e/run.ps1 -Only dock-label-folding,chats-busy-count -Out dock-folding-results
```

The dock-label-folding suite retains the original two-tab left and right dock case at widths 1800, 1440, 1100, 1000, 900 and 800. Its tabs are idle, matching the original recorded measurements; persistent busy badges are covered separately by chats-busy-count. It loads pudl-settle.js before the other PUDL scripts. Geometry and overflow checks wait for both Dinah's queues and pudlSettled(), whose contract includes fonts, reported PUDL work and a quiet rendering frame. See [PUDL's settled contract](https://github.com/paulmooreparks/pudl/blob/main/docs/SETTLED.md).

The settled strip must fit without any pixel allowance. Its bounds, folding attributes and selected labels must remain unchanged across a second completion read. The suite also proves that narrow strips actually hide labels. The Chats badge suite uses the same completion boundary and retains its existing badge, selection and motion assertions.

## Known resize flash

PUDL 0.113.1 schedules dock label fitting from ResizeObserver into the next animation frame. During resize, a frame can show an unfolded strip before fitting completes. This remains an accepted known item for the next ordinary upstream release, recorded on 30 November 2026. It is separate from settled overflow, which still fails the suite.

The probe independently records the first three animation-frame observations after each viewport change. A transient overflow prints a KNOWN line and remains in dock-folding-results.json. Those observations do not decide readiness or add a frame delay to the settled assertions. A run without the flash records that absence rather than requiring the defect to recur. Screenshots show the settled layout at every width. These samples describe observed DOM state and do not independently prove which pixels the compositor presented.

The earlier unmodified driver and its JSON captures remain preserved as historical reproduction evidence. This named suite is the current folding probe; it has no absolute dependency on a separate checkout.
