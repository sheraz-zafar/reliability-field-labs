# Kotlin/JVM session refresh gate

A small reproducible concurrency lab: when a mobile app foregrounds and dozens of API calls encounter an expired session at once, only one caller should trigger renewal. A late response from a previous account session must never restore it.

The lock linearizes request, completion, login and logout. Each renewal ticket identifies a login epoch and attempt; a mismatched response cannot modify the current state. Failed or invalid renewal applies a monotonic cooldown, and an expired lease is never served. No lock is held across network requests.

## Run

Requires Kotlin/JVM 2.x and JDK 17+; no third-party libraries or network access at runtime.

```sh
kotlinc KotlinSessionRefreshGate.kt KotlinSessionRefreshGateTest.kt -include-runtime -d /tmp/session-refresh-tests.jar
java -jar /tmp/session-refresh-tests.jar
```

Tests cover 64 concurrent requesters (one leader, 63 same-ticket followers), expiry boundaries, previous-login fencing, cooldown, stale failed attempts, duplicate completion, logout, and cross-coordinator ticket rejection.

## Integration boundary

`Start` means the caller owns the network operation; `Join` means it should await that ticket using an application-level future. `Use` means the gate returned a valid lease; `Backoff` is the earliest retry time, and `SignedOut` requires login. Use a monotonic millisecond clock, such as elapsedRealtime on Android. The lease is illustrative metadata, not an access token; a real adapter must commit actual credentials and validate account identity atomically with the gate's state transition, wake followers on completion/logout, enforce a network timeout, and ensure no sensitive values enter logs. It should never retry unauthenticated mutation requests unless their effects are known to be idempotent.

This is a synthetic, in-process JVM reference, not an Android UI app, distributed coordinator, or client production implementation. Network, secure storage, cancellation and process-death recovery are deliberately outside this lab.
