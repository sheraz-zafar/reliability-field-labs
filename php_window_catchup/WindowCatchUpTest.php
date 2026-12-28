<?php
declare(strict_types=1);

require_once __DIR__ . '/WindowCatchUp.php';

use Reliability\ScheduledWindows\WindowCatchUp;

function fixture(string $start): array {
    $db = new PDO('sqlite::memory:');
    $runner = new WindowCatchUp($db);
    $runner->initialize($start);
    return [$db, $runner];
}
function same(mixed $expected, mixed $actual): void {
    if ($expected !== $actual) {
        throw new RuntimeException('expected ' . json_encode($expected) . ', got ' . json_encode($actual));
    }
}
function pending(PDO $db): string {
    return $db->query('SELECT next_day FROM report_cursor WHERE id = 1')->fetchColumn();
}
function days(PDO $db): array {
    return $db->query('SELECT utc_day FROM report_windows ORDER BY utc_day')->fetchAll(PDO::FETCH_COLUMN);
}
function now(string $text): DateTimeImmutable {
    return new DateTimeImmutable($text, new DateTimeZone('UTC'));
}
function expectException(string $type, callable $fn): void {
    try {
        $fn();
    } catch (Throwable $error) {
        if ($error instanceof $type) {
            return;
        }
        throw $error;
    }
    throw new RuntimeException('Expected ' . $type);
}

$tests = [
    'downtime catches up all closed UTC days' => function (): void {
        [$db, $runner] = fixture('2026-12-24');
        $want = ['2026-12-24', '2026-12-25', '2026-12-26', '2026-12-27'];
        same($want, $runner->run(now('2026-12-28T06:30:00Z'), 10));
        same($want, days($db));
        same('2026-12-28', pending($db));
    },
    'repeat invocation and reinitialization never duplicate or reset' => function (): void {
        [$db, $runner] = fixture('2026-12-26');
        $runner->run(now('2026-12-28'), 10);
        // A new service instance reuses durable database state.
        $next = new WindowCatchUp($db);
        $next->initialize('2026-12-01');
        same([], $next->run(now('2026-12-28'), 10));
        same(['2026-12-26', '2026-12-27'], days($db));
    },
    'database checkpoint survives closing and reopening connection' => function (): void {
        $path = tempnam(sys_get_temp_dir(), 'window-catchup-');
        if ($path === false) {
            throw new RuntimeException('failed to create temporary database');
        }
        try {
            $db = new PDO('sqlite:' . $path);
            $runner = new WindowCatchUp($db);
            $runner->initialize('2026-12-24');
            same(['2026-12-24'], $runner->run(now('2026-12-28'), 1));
            unset($runner, $db);
            $db = new PDO('sqlite:' . $path);
            $runner = new WindowCatchUp($db);
            same(['2026-12-25', '2026-12-26', '2026-12-27'], $runner->run(now('2026-12-28'), 5));
            same(['2026-12-24', '2026-12-25', '2026-12-26', '2026-12-27'], days($db));
            unset($runner, $db);
        } finally {
            unlink($path);
        }
    },
    'cap resumes at first unrecorded day' => function (): void {
        [$db, $runner] = fixture('2026-12-22');
        same(['2026-12-22', '2026-12-23'], $runner->run(now('2026-12-28'), 2));
        same('2026-12-24', pending($db));
        same(['2026-12-24', '2026-12-25'], $runner->run(now('2026-12-28'), 2));
        same(['2026-12-26', '2026-12-27'], $runner->run(now('2026-12-28'), 2));
        same([], $runner->run(now('2026-12-28'), 2));
    },
    'rollback after insert preserves cursor and retries gap' => function (): void {
        [$db, $runner] = fixture('2026-12-24');
        // Force the checkpoint write to fail AFTER the window was inserted.
        $db->exec("CREATE TRIGGER reject_advance BEFORE UPDATE ON report_cursor
            WHEN OLD.next_day = '2026-12-25' AND NEW.next_day = '2026-12-26'
            BEGIN SELECT RAISE(ABORT, 'synthetic failure'); END");
        expectException(PDOException::class, fn() => $runner->run(now('2026-12-28'), 5));
        same(['2026-12-24'], days($db));
        same('2026-12-25', pending($db));
        $db->exec('DROP TRIGGER reject_advance');
        same(['2026-12-25', '2026-12-26', '2026-12-27'], $runner->run(now('2026-12-28'), 5));
    },
    'UTC boundary excludes the current day regardless of offset' => function (): void {
        [$db, $runner] = fixture('2026-12-27');
        same([], $runner->run(now('2026-12-28T01:00:00+05:00'), 10));
        same(['2026-12-27'], $runner->run(now('2026-12-28T05:00:00+05:00'), 10));
        same([], $runner->run(now('2026-12-28T23:59:59Z'), 10));
        same(['2026-12-28'], $runner->run(now('2026-12-29T00:00:00Z'), 10));
        same(['2026-12-27', '2026-12-28'], days($db));
    },
    'leap day and year boundary advance continuously' => function (): void {
        [, $runner] = fixture('2024-02-28');
        same(['2024-02-28', '2024-02-29', '2024-03-01'], $runner->run(now('2024-03-02'), 10));
        [, $runner] = fixture('2026-12-31');
        same(['2026-12-31', '2027-01-01'], $runner->run(now('2027-01-02'), 10));
    },
    'invalid cap, invalid date and future cursor are handled' => function (): void {
        [$db, $runner] = fixture('2026-12-29');
        expectException(InvalidArgumentException::class, fn() => $runner->run(now('2026-12-28'), 0));
        expectException(InvalidArgumentException::class, fn() => $runner->run(now('2026-12-28'), 367));
        expectException(InvalidArgumentException::class, fn() => $runner->initialize('2026-02-30'));
        same([], $runner->run(now('2026-12-28'), 10));
        same([], days($db));
        same('2026-12-29', pending($db));
    },
];

foreach ($tests as $name => $test) {
    $test();
    echo "PASS $name\n";
}
echo count($tests) . " scenarios passed\n";
