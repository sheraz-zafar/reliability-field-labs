<?php
declare(strict_types=1);

namespace Reliability\ScheduledWindows;

use DateTimeImmutable;
use DateTimeZone;
use InvalidArgumentException;
use PDO;
use RuntimeException;
use Throwable;

/**
 * SQLite reference for durable scheduling intent, NOT report generation.
 * A cursor identifies the earliest unrecorded UTC day.
 */
final class WindowCatchUp
{
    public function __construct(private PDO $db)
    {
        $this->db->setAttribute(PDO::ATTR_ERRMODE, PDO::ERRMODE_EXCEPTION);
        $this->db->exec('PRAGMA busy_timeout = 3000');
    }

    public function initialize(string $firstDate): void
    {
        $date = self::parseDay($firstDate);
        $this->db->exec('CREATE TABLE IF NOT EXISTS report_cursor (
            id INTEGER PRIMARY KEY CHECK (id = 1),
            next_day TEXT NOT NULL
        )');
        $this->db->exec('CREATE TABLE IF NOT EXISTS report_windows (
            utc_day TEXT PRIMARY KEY
        )');
        // Initialization never resets an existing checkpoint.
        $stmt = $this->db->prepare(
            'INSERT INTO report_cursor (id, next_day) VALUES (1, ?)
             ON CONFLICT(id) DO NOTHING'
        );
        $stmt->execute([$date->format('Y-m-d')]);
    }

    /** Record at most $limit closed UTC days, oldest first. */
    public function run(DateTimeImmutable $now, int $limit): array
    {
        if ($limit < 1 || $limit > 366) {
            throw new InvalidArgumentException('limit must be 1..366');
        }
        $today = $now->setTimezone(new DateTimeZone('UTC'))->format('Y-m-d');
        $recorded = [];
        while (count($recorded) < $limit) {
            $this->db->beginTransaction();
            try {
                // SQLite: a first write acquires the database's write lock.
                // No network or long-running work occurs inside this transaction.
                $this->db->exec('UPDATE report_cursor SET next_day = next_day WHERE id = 1');
                $day = $this->db->query(
                    'SELECT next_day FROM report_cursor WHERE id = 1'
                )->fetchColumn();
                if ($day === false) {
                    throw new RuntimeException('initialize the cursor first');
                }
                $date = self::parseDay((string) $day);
                if ($day >= $today) {
                    $this->db->commit();
                    break;
                }
                $stmt = $this->db->prepare('INSERT INTO report_windows (utc_day) VALUES (?)');
                $stmt->execute([$day]);
                $stmt = $this->db->prepare('UPDATE report_cursor SET next_day = ? WHERE id = 1');
                $stmt->execute([$date->modify('+1 day')->format('Y-m-d')]);
                $this->db->commit();
                $recorded[] = $day;
            } catch (Throwable $failure) {
                if ($this->db->inTransaction()) {
                    $this->db->rollBack();
                }
                throw $failure;
            }
        }
        return $recorded;
    }

    private static function parseDay(string $value): DateTimeImmutable
    {
        $date = DateTimeImmutable::createFromFormat('!Y-m-d', $value, new DateTimeZone('UTC'));
        if ($date === false || $date->format('Y-m-d') !== $value) {
            throw new InvalidArgumentException('expected a valid YYYY-MM-DD UTC day');
        }
        return $date;
    }
}
