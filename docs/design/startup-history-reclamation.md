# Startup history reclamation

The host runs one release sweep 30 seconds after App.startup completes. This is a host bootstrap signal, not a claim that every provider replay has finished. The sweep ignores recent access age while retaining the existing checks for leases, work, queued prompts, replay, permissions, invocations and unpublished history. Ordinary idle release continues to use the single five-minute IdleHistoryAfter constant.

The startup worker belongs to App. Shutdown cancels its timer and joins any sweep before closing shared services. Starting it twice has no effect. The sweep requests runtime/debug.FreeOSMemory once after checking all chats, including when no chat could be released, to return temporary startup allocations. It holds no history or registry mutex during that call.

Config options, available commands and session-info notifications change small session metadata. Handler and transcript capture bypass history acquisition for these three protocol kinds. They do not end a replay. Other update kinds retain reload-before-apply behavior. Title notifications derive applet-context replacements from resident rows or retain the cached clean display title when released; they never read a saved transcript. Ordinary explicit title queries retain their existing file fallback.

The controlled comparison uses invented text in 38 conversations, 8,700 rows and 3,347 tool rows. Agent rows contain 64 KiB and tool rows contain 16 KiB; the first conversation has larger 512 KiB agent rows. This matches the row counts of the operational reading but does not reproduce its content distribution. The measurement launches no desktop or WebView. Three chats remain working. A sweep at 30 seconds releases the other 35, followed by metadata notifications to all chats.

The first comparison on the implementation before its move onto the lazy-restore base measured one-minute private memory of 758,915,072 bytes without the sweep and 160,411,648 bytes with it. HeapAlloc was 663,095,824 and 102,947,392 bytes respectively. Peak private memory was about 759 MB for both. The explicit memory-return call took 53.4064 ms. The candidate performs an explicit collection; the initial external harness's generic explicitGC=false label is incorrect for its sweep mode. Original evidence remains preserved under the external measurement directory.

This interim change reclaims startup allocations after loading them. Starting every history released remains separate work. Native one-minute memory must be measured after installation; the component figures do not establish native main-process memory or page-renderer memory.

The store port must preserve the metadata bypass and the same one-shot startup trigger while loading released histories through the repository. It must carry the previously required tool-layout block and StartupChatWork query. Those ports are separate from this store-off candidate.
