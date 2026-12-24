# Recover only the incomplete tail — C++20 framed journal

A process can stop halfway through a write. Recovery must preserve the valid prefix, not discard a complete record whose CRC fails. This dependency-free C++20 CLI distinguishes a plausible incomplete tail from known corruption, rejects unbounded record lengths, and makes repair explicit.

## Wire format

| Field (little endian) | Bytes |
|---|---:|
| Magic JNL1 | 4 |
| Payload length (max 1 MiB) | 4 |
| Bitwise inverse length | 4 |
| Payload (binary-safe, possibly empty) | length |
| IEEE CRC-32 of header and payload | 4 |

The scanner reads one bounded frame at a time. It checks known header prefixes and any available CRC bytes before classifying a partial tail. A valid record advances the committed byte boundary. If a complete frame fails validation, recovery stops without changing any bytes. It never scans ahead for another magic sequence.

```sh
g++ -std=c++20 -O2 -Wall -Wextra -Werror cpp_framed_journal.cpp -o /tmp/journal
python3 test_cpp_framed_journal.py /tmp/journal
/tmp/journal append /tmp/example.jnl 'order-1'
/tmp/journal append /tmp/example.jnl 'order-2'
/tmp/journal inspect /tmp/example.jnl
# Simulate a truncated final record (use a disposable file only).
python3 -c "from pathlib import Path; p=Path('/tmp/example.jnl'); p.write_bytes(p.read_bytes()[:-2])"
/tmp/journal inspect /tmp/example.jnl  # partial; exit 2
/tmp/journal repair /tmp/example.jnl
/tmp/journal inspect /tmp/example.jnl  # clean, one record
```

## Verified scenarios

Tests exercise the actual CLI in separate processes: all 47 possible cut positions across two 23-byte frames, all 368 single-bit mutations, maximum-length and arbitrary binary payloads, oversized length headers, known-invalid short header/CRC prefix refusal, missing/non-regular-file errors, repair refusal for known corruption and append after explicit repair. The Python zlib encoder independently verifies the wire format.

## Limits

This is a synthetic local-file lab, not a production WAL. The process flushes/closes writes but does not fsync, lock against concurrent writers, guarantee atomic appends, or claim power-loss durability. Use exclusively owned regular files. A syntactically plausible truncated tail can be indistinguishable from some multi-bit corruption; incomplete payload integrity cannot be verified before its CRC exists. CRC detects accidental corruption, not malicious modification. Back up valuable data before any repair. Partial-tail repair is explicit and truncates only to the last verified frame boundary. Real workloads additionally need locking, durability policy and application-level idempotency.

