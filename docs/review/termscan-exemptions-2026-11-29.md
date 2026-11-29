# Prepared scanner exemption

The scanner omits complete text file patches only when both paths are under vendor/ or end in .min.js, matching the tracked-file guard. A /dev/null side permits additions and deletions. Renames across the exemption boundary remain scanned. Commit messages and unrecognized patch formats remain scanned, including rename-only and binary summaries without text headers. Quoted Git paths are decoded with Go string escaping before comparison.

The tests cover ordinary source hits, mixed exempt and ordinary patches, similarly named directories, renames out of vendor, minified files and commit messages. The existing private-output and malformed-pattern tests remain in place. This branch is prepared for review only. It is not authorized for merge or handoff until the pending policy decision arrives.
