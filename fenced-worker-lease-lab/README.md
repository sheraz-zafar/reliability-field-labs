# Fenced worker lease lab (Rust)

An expired worker can resume after a long pause and try to write a result after another worker took ownership. This dependency-free deterministic model issues a strictly increasing generation and checks the active lease and deadline before committing a single result. The commit and lease check must be atomic in real storage.

Run: `cargo test`, `cargo run`.

Expected demo: paused worker Err(Stale); stored result Some("replacement").
Tests cover old generations, overlapping claims, the exact deadline, completed jobs, clock regression, duration overflow and token overflow.

This is an in-memory, single-authority illustration, not a distributed lock or production database implementation. Use a durable monotonically increasing fencing token, transactional compare-and-set at the same resource, authoritative time and appropriate recovery after process restart. External side effects need a resource that itself rejects stale generations, or independent idempotency/outbox design. No external side effects are performed here. Synthetic example only.
