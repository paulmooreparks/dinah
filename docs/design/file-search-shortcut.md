# Find and Open shortcut choice

Paul chose the key on 29 November 2026, through Software Director (Decisions request 13917): "Ctrl+Shift+F for file search, and move the Docs and Slides stylesheet keys to another key." Find and Open therefore uses Ctrl+Shift+F, and Command+Shift+F on a Mac, as one `Mod+Shift+F` registry entry. The audit below found that Docs and Slides register their stylesheet commands on that chord, so Yavc.App moves them to a new shared key first. Dinah binds `Mod+Shift+F` only in a build that carries a Yavc.App release with the stylesheet keys moved, so the two never clash in an installed build. The B and T choices below were the original proposal and are kept as the record of the audit.

The original proposal follows. No command binding changes in this record. The audit uses host revision `5a61d6c8`, PUDL 0.112.0 and Yavc.App 0.2.126.

## Choices

| Choice | Windows | Mac | Assessment |
|---|---|---|---|
| Recommended | Ctrl+Shift+B | Command+Shift+B | B suggests browsing files. It is free in the bundled command registries and focused editors and sends no terminal input. |
| Alternative | Ctrl+Shift+T | Command+Shift+T | It has the same application clearance. T is a weaker mnemonic, and browser users may associate it with reopening a tab. |

Neither choice appears as a global Windows or Mac system shortcut in the documented shortcut lists. Finder uses Command+Shift+T for its own tab bar while Finder is active; that is an application-scoped command. The proposed host command runs while this product is active. Microsoft documents the Favorites Bar and Restore Last Closed Tab functions behind Ctrl+Shift+B and Ctrl+Shift+T as unavailable in WebView2. This conclusion uses the documented embedding contract, rather than assuming that headless Chromium represents native browser chrome.

## Audit boundary

The hidden headless audit reads `dinahCommands.searchable()`, `pudlMenubar.shortcuts()` and `pudlCommands.list()` after loading Docs, Editor, Diagrams and Slides, including hidden and disabled commands. It also inspects CodeMirror keymaps and source handlers outside the registries. The shared host and a downstream host were checked independently with Windows and Mac modifier branches. The Mac branch is simulated on Windows; this is not native Mac execution.

Focused editor checks test whether either chord is consumed outside the registry. A real terminal instance records its input events. Chat prompt handlers are checked separately, alongside the host registry. The remaining bundled windows use the shared registry; their local navigation handlers do not claim either chord. No custom extension or user keymap is part of this inventory.

The implementation uses one `Mod+Shift+F` registry entry, as Paul chose. The current Ctrl+P binding stays unchanged until approval. The later regression must exercise opening and closing from a chat prompt, each editor and a terminal, in both ribbon modes, and require no terminal input or unrelated edit. It must run `keyboard` and `host-menus-order` before handoff.

## Rejected candidates

| Candidate | Reason for rejection |
|---|---|
| Ctrl+P or Command+P | The chord reads as Print, and Ctrl+P is a documented WebView2 Print accelerator. |
| Mod+Shift+F | Docs and Slides register their stylesheet commands on this chord. |
| Mod+Shift+O | The focused Windows Editor consumes it despite no matching command-registry row. |
| Mod+Shift+A | The focused Windows Editor and Diagrams consume it. |
| Mod+Shift+D | The focused Windows Editor and Diagrams consume it. |
| Mod+Shift+U | Diagrams consumes it in both modifier branches. |
| Mod+Shift+Y | Windows Diagrams consumes it as Redo. |
| Mod+Shift+M | CodeMirror's lint keymap uses it. |
| Mod+Shift+J | WebView2 documents Ctrl+Shift+J as Open DevTools Console. |
| Mod+Shift+X | The Launcher already owns it. |

## Sources

The application sources are `commands.js`, `find-applet.js`, `chat-applet.js`, `composer.js`, `terminal-applet.js`, PUDL's menubar registry and Yavc.App's text-workspace, Diagrams and Slides command tables and editor keymaps. Registry observations and physical-key results are kept in the temporary directory's `file-search-shortcut-research` folder.

The external contracts are [Windows keyboard shortcuts](https://support.microsoft.com/en-us/accessibility/windows/keyboard-shortcuts-in-windows), [Mac keyboard shortcuts](https://support.apple.com/en-us/102650) and [WebView2 shortcut behaviour](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/browser-features#additional-keyboard-shortcuts-information).
