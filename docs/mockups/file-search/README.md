# Find and Open review mockup

Open [index.html](index.html) in a browser from this checkout. The page loads the checked-in PUDL and host styles. It reads no workspace files and sends no service or agent requests. Every file, path, chat and workspace in the fixture is invented.

The review controls above the search window select a proposed stage and an index state. They are mockup controls, not proposed product controls. The product controls keep the existing Find and Open heading, search input, two-column result grid and Close action. The review canvas uses a nonmodal instance of the stock dialog so its scenario controls remain reachable.

## Review journey

1. Start in Names everywhere with All workspaces selected. Three files share the name `plan.md`. Their workspace, source folder and relative path distinguish them. Two workspaces also share the name Atlas, so the distinct source-folder labels remain visible. Absolute roots appear only in details and the simulated opened workspace.
2. Search for `release/plan`. Open the Beacon result with Open in Workspace. The preview shows the workspace and file opening together, without starting a chat. Return with Find and Open.
3. Choose Inside files and search for `handover`. Change workspace, type and modified-date filters. The Contents mode searches excerpts, while Names and paths searches file names and relative paths. An empty ordinary name search retains the recent document first.
4. Choose Indexing or Folder offline in the review controls. Details explains coverage and distinguishes a watched folder from one maintained by rescans. An empty result set with incomplete coverage does not claim that the files do not exist.
5. Choose Deliverables. Review pack remains listed as Missing file, while Archive summary says Folder offline. Neither offers Open. Details retains the marked date, revision metadata and originating chat where available. Open Chat simulates opening the surviving chat without sending an agent request.

The filters use 28 November 2026 as the fixture's current date. Dates are formatted locally. Search mode, query, scope and filters are represented in the mockup URL; a file preview can also be reopened from its URL. No real workspace is opened or changed.

## Result contract

The mockup follows the companion [file-search design](../../design/file-search.md). A result carries an opaque ID, kind, title, workspace identity and name, source identity and name, relative path, file type, modified time, availability and host-supplied actions. Content results add an excerpt. Deliverables add their ID, revision ID, marked time and optional originating-chat reference. Labels are never used as identifiers.

Availability distinguishes available, confirmed missing and offline. The source name and folder identify equal workspace names. The fixture offers only actions valid for the displayed state; missing and offline files have no file-opening action.

## Verification

Run `node docs/mockups/file-search/check.cjs` from the repository with the frontend browser dependencies available. The driver uses the shared browser-test lock and hidden headless Edge. Its 19 checks cover scope, path search, duplicate names, a closed workspace, content search and filters, incomplete coverage, source maintenance mode, deliverable availability, originating-chat details and narrow layout. It also rejects page errors.

The driver writes screenshots and `results.json` under the temporary directory's `file-search-mockup` folder. Light and dark desktop captures and a 390-pixel-wide capture were visually reviewed. The mockup uses stock PUDL controls and local layout CSS. It provides no production index, registration API, filesystem watcher or installed-program acceptance.
