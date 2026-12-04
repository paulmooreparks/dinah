# Bus startup preparation

The bus creates its initial tables and indexes in one SQLite transaction. Each CREATE previously ran in autocommit, so initial preparation could wait for many separate durable commits while page calls waited for the shared bus handle. The transaction retains the configured WAL mode, synchronization behavior and busy timeout.

SQLite user_version identifies completed schema preparation. Version zero runs the existing schema and upgrade steps, then publishes version 1 only after all preparation succeeds. A supported matching version skips CREATE and upgrade work. Newer unsupported or negative versions refuse. The existing removal of obsolete plaintext web credentials still runs on the matching-version path.

Future bus DDL must increase busSchemaVersion and prepare the new shape before publishing that version. The version is the schema contract. Ordinary SQLite errors still propagate. The fast path does not scan messages or provider history.

The tests cover rollback of initial schema creation when an incompatible table causes failure, absence of version publication on failure, successful publication, newer-version refusal and a matching reopen that commits no database changes as observed through a separate connection's data_version. The fresh/existing-open benchmark separates first preparation from reopening. It does not measure application readiness or native browser memory.
