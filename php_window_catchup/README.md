# PHP: Catching up on missed reporting windows

A scheduler can miss an invocation during downtime. Preventing overlapping runs is useful, but it doesn't durably record which calendar days still need work.

This **synthetic PHP 8.3 / PDO SQLite lab** records closed UTC date windows, starting at a persistent checkpoint. It creates work *intent*, not completed reports.

## Reproduce

Requires PHP 8.1+ and the `pdo_sqlite` extension. No Composer or services required.

```sh
php -l WindowCatchUp.php
php -l WindowCatchUpTest.php
php WindowCatchUpTest.php
```

Example: the first unrecorded date is 2026-12-24 and the scheduler returns on 2026-12-28. A two-window cap gives:

| invocation | records | next date |
| --- | --- | --- |
| 1 | Dec 24, Dec 25 | Dec 26 |
| 2 | Dec 26, Dec 27 | Dec 28 |
| 3 | none | Dec 28 |

The current UTC day remains excluded; an operator's local timezone does not alter the boundary.

## What makes it safe

- `report_cursor.next_day` identifies the first unrecorded date.
- One short SQLite write transaction serializes each intent insertion and cursor advance.
- A database primary key prevents duplicate date rows. If an invariant breaks, a constraint failure stops processing instead of silently skipping a date.
- An exception after inserting a date but before updating the cursor rolls back both writes. Previously committed dates remain intact.
- Initialization cannot reset the checkpoint.
- The per-invocation limit bounds committed windows and leaves the next run at the earliest unrecorded day.

For a real report, a worker could consume each durable intent, claim it with a lease, record success/failure separately, and make report artifacts idempotent. This lab does not implement workers, external effects, retry backoff, a distributed scheduler, or a production-grade outbox. A busy database can reject a transaction after its timeout; retry the invocation. SQLite's database-level writer serialization is not a row-locking recipe for another DB engine.

## Laravel integration sketch

An Artisan command can perform the catch-up on a regular schedule; the durable cursor remains the source of truth. For instance, register your own command in `routes/console.php`:

```php
Schedule::command('reports:catch-up')
    ->everyMinute()
    ->withoutOverlapping()
    ->onOneServer();
```

Configure a shared supported cache store if using scheduler locking across multiple servers. In a real Laravel implementation, create the cursor and unique window constraint using migrations, and implement insertion + cursor advance with a database transaction and a locking strategy appropriate to the selected DB. A queue worker and transactional outbox may be necessary; a broker enqueue is not atomic with a DB commit simply because it runs after that commit.

This is a standalone PHP reference, not an installed Laravel application. The Laravel sketch, multi-host scheduler behavior, and distributed load were not executed.

Official references: [Laravel 12 task scheduling](https://laravel.com/docs/12.x/scheduling), [database transactions](https://laravel.com/docs/12.x/database#database-transactions), [jobs and database transactions](https://laravel.com/docs/12.x/queues#jobs-and-database-transactions).

## Verification

PHP 8.3.32: both source files lint clean; all 8 deterministic scenarios pass. Tests use fresh synthetic in-memory or disposable SQLite databases: downtime, repeat invocation, durable reopen, bounded catch-up, rollback, UTC boundary, leap/year boundaries, and invalid input/future cursor. No client data, production deployment, or live report generation.
