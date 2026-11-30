# Combining runtime event recovery sources

The page may already hold an event that the bounded host recovery log no longer retains. When a read is marked truncated, the sequencer combines the returned entries with held entries at or below that read's head, sorts by event number and applies each number once. A duplicate returned by both sources is delivered once. Held events beyond the captured head keep their normal follow-up read behavior. Nontruncated reads retain the existing gap/retry behavior.

The sequencer reports loss only when the combined truncated prefix has a hole, or its tail cannot reach the reported head. A generation reset still reopens the conversation and does not itself declare loss. This change does not infer completeness of persisted history from the runtime log floor and does not change saved-history recovery.

The source regression reproduces events arriving in order 1, 3, 2 while a recovery read is pending, followed by a truncated response containing only event 3. It requires delivery of 1, 2, 3 without a warning. The paired case omits event 2 and requires the existing warning. The full source suite preserves cache bounds, log recovery and genuine-loss cases; the chat-sequence and chat-snapshot-sequence browser suites preserve generation, retry and snapshot behavior.
