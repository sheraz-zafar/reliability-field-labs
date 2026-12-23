# Django: the lost-acknowledgement outbox drill

A product write succeeds, but the process dies before its background task can be enqueued. Or the downstream service accepts a request, but the worker crashes before acknowledging it. How do you keep the work recoverable without sending the same logical event twice?

[Django transaction callbacks](https://docs.djangoproject.com/en/5.2/topics/db/transactions/#performing-actions-after-commit) defer a callback until commit; [Celery's Django integration](https://docs.celeryq.dev/en/stable/django/first-steps-with-django.html) addresses the worker-before-commit race. Neither hook by itself makes delivery durable across a crash between database commit and enqueue. This small original example adds a persisted outbox and a polling fallback, then models a second failure window using a unique downstream idempotency key.

## Quickstart

From this directory, with Python 3.12:

```sh
python -m venv .venv
. .venv/bin/activate
pip install -r requirements.txt
python -m unittest -v
python outbox_lab.py
```

Expected demo output with the default fresh in-memory database:

```
Pending after lost acknowledgement: 1
Pending after retry: 0
Receipts: 1
```

The business row and outbox record commit together. A worker can poll unsent records even if the wakeup never occurs. A simulated accepted delivery commits a unique receipt before the local sent flag is updated. Repeating the event key with a different document ID fails closed.

## Scope

Synthetic, single-worker SQLite exercise. The receipt table is a local stand-in for a remote idempotent endpoint, not a real broker or HTTP integration. No concurrent claim logic, retry backoff, dead-letter queue, retention, external exactly-once guarantee, or production load testing. In production, use an appropriate database, migrations, durable polling/leases, bounded retry and observability, and a sink that actually honors stable idempotency keys. Set LAB_DB to a dedicated scratch database only if you want to retain state between runs.


## Separate-process restart check

For an on-disk database in a disposable scratch path, run three independent processes. The second terminates after the simulated sink commits its receipt, before the worker writes its acknowledgement.

```sh
export LAB_DB="$(mktemp)"
python -c 'from outbox_lab import *; create_schema(); create_document("document","event-1"); print("Committed pending:",Outbox.objects.filter(sent=False).count())'
python -c 'from outbox_lab import *; import os; drain_once(after_delivery=lambda: os._exit(17))'
# Expected exit code: 17. Launch a new process:
python -c 'from outbox_lab import *; assert Receipt.objects.count()==1 and Outbox.objects.filter(sent=False).count()==1; drain_once(); assert Receipt.objects.count()==1 and Outbox.objects.filter(sent=False).count()==0; print("Restart recovery passed: one receipt")'
rm -f "$LAB_DB"
unset LAB_DB
```
