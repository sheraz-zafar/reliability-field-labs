# Dart offline mutation outbox: ambiguous acknowledgements

Mobile apps frequently reconnect after a network failure or a foreground transition. A client timeout is not proof that the server did not process a request: retrying a **new operation ID** can replay a non-idempotent business action.

This dependency-free Dart lab demonstrates the state transitions independently of a Flutter UI or a real network:

1. Persist a mutation before exposing it to the drain loop.
2. Use one in-process drain future across connectivity and lifecycle events.
3. Reuse the immutable operation ID and payload on every retry.
4. Keep the FIFO head after timeout, transient I/O failure, retry-later or conflict.
5. Delete a mutation only after an applied/already-applied acknowledgement is persisted locally.

```text
enqueue → persist → transport ─┬─ applied / alreadyApplied → persist removal
                              ├─ timeout / retryLater → preserve → same ID retry
                              └─ conflict → preserve / operator resolution
```

## Run the reference

Requires Dart 3.14.5 (tested Linux x86_64), no third-party packages.

```sh
dart analyze dart_offline_outbox.dart dart_offline_outbox_test.dart
dart run dart_offline_outbox_test.dart
```

Eight executable scenarios cover restart recovery, timeout after server commitment, late original request overlapping a retry, 64 simultaneous drain callers, enqueue during an active drain, FIFO blocking on conflict and retry-later, operation identifier reuse, and a failed local acknowledgement write.

## Production boundary

- The test transport uses an in-memory simulated server ledger; server idempotency must be implemented atomically with the actual business effect, scoped to authenticated principal and operation ID, with a payload hash and sufficient retention period. A client ID alone is not an exactly-once guarantee.
- The file journal models same-filesystem atomic replacement and **single writer/process restart** recovery. It is not a power-loss guarantee, transactional database, cross-process/isolate lock, or encrypted storage. The caller must generate stable unique IDs and segregate users; never put secrets into this lab's journal.
- The demonstration does not use Flutter widgets, native lifecycle callbacks, an actual HTTP service or physical mobile device. In Flutter, call the shared outbox from repository/lifecycle adapters, use a transactional local store such as SQLite in production, and implement explicit backoff, conflict resolution, account isolation, and transport cancellation where supported.
- A conflict intentionally blocks subsequent mutations. Choose a domain-specific resolving/replace policy instead of silently dropping the operation.
- No proprietary code or claims of production deployment.

This reference uses Dart's Future.timeout semantics: the source future can complete later and the timeout does not cancel server processing.
