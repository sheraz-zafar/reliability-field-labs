import 'dart:async';
import 'dart:io';

import 'dart_offline_outbox.dart';

void check(bool condition, String message) {
  if (!condition) throw StateError(message);
}

final class FakeServer {
  final Map<String, String> stored = {};
  int effects = 0;
  Outcome apply(Mutation m) {
    final old = stored[m.operationId];
    if (old != null)
      return old == m.payload ? Outcome.alreadyApplied : Outcome.conflict;
    stored[m.operationId] = m.payload;
    effects++;
    return Outcome.applied;
  }
}

final class FailingJournal implements Journal {
  List<Mutation> data = [];
  bool fail = false;
  List<Mutation> recover() => List.of(data);
  void store(List<Mutation> pending) {
    if (fail) throw FileSystemException('simulated journal failure');
    data = List.of(pending);
  }
}

Future<void> main() async {
  final root = Directory.systemTemp.createTempSync('outbox-test-');
  var passed = 0;
  Future<void> test(
    String label,
    Future<void> Function(FileJournal) body,
  ) async {
    await body(FileJournal(File('${root.path}/test-${passed}.json')));
    passed++;
    print('PASS $label');
  }

  try {
    await test('journal survives restart; replay same ID', (j) async {
      final server = FakeServer();
      Outbox(
        j,
        (m) async => server.apply(m),
      ).enqueue(const Mutation('a', 'qty+1'));
      final resumed = Outbox(j, (m) async => server.apply(m));
      await resumed.drain();
      check(server.effects == 1 && j.recover().isEmpty, 'recovery failed');
    });
    await test('timeout AFTER server commit; restart retries exact ID', (
      j,
    ) async {
      final server = FakeServer();
      final late = Completer<Outcome>();
      final o = Outbox(j, (m) {
        server.apply(m);
        return late.future;
      }, timeout: const Duration(milliseconds: 10));
      o.enqueue(const Mutation('a', 'qty+1'));
      await o.drain();
      check(j.recover().single.operationId == 'a', 'ambiguous result deleted');
      final resumed = Outbox(j, (m) async => server.apply(m));
      await resumed.drain();
      late.complete(Outcome.applied);
      check(server.effects == 1 && j.recover().isEmpty, 'duplicate effect');
    });
    await test('timeout before commit; late original overlaps retry', (
      j,
    ) async {
      final server = FakeServer();
      final late = Completer<Outcome>();
      final o = Outbox(
        j,
        (m) => late.future,
        timeout: const Duration(milliseconds: 10),
      );
      const m = Mutation('a', 'qty+1');
      o.enqueue(m);
      await o.drain();
      await Outbox(j, (m) async => server.apply(m)).drain();
      late.complete(server.apply(m));
      check(
        server.effects == 1 && j.recover().isEmpty,
        'late effect duplicated',
      );
    });
    await test('64 drain requests share one transport call', (j) async {
      var calls = 0;
      final gate = Completer<Outcome>();
      final o = Outbox(j, (m) {
        calls++;
        return gate.future;
      });
      o.enqueue(const Mutation('a', 'x'));
      final requests = List.generate(64, (_) => o.drain());
      check(
        requests.every((f) => identical(f, requests.first)),
        'not single flight',
      );
      gate.complete(Outcome.applied);
      await Future.wait(requests);
      check(calls == 1 && j.recover().isEmpty, 'extra transport');
    });
    await test('enqueue during inflight request is durable and ordered', (
      j,
    ) async {
      final gate = Completer<Outcome>();
      final calls = <String>[];
      final o = Outbox(j, (m) {
        calls.add(m.operationId);
        return m.operationId == 'a'
            ? gate.future
            : Future.value(Outcome.applied);
      });
      o.enqueue(const Mutation('a', 'one'));
      final drain = o.drain();
      o.enqueue(const Mutation('b', 'two'));
      check(j.recover().length == 2, 'second mutation not saved');
      gate.complete(Outcome.applied);
      await drain;
      check(calls.join(',') == 'a,b' && j.recover().isEmpty, 'FIFO loss');
    });
    await test('retryLater and conflict retain FIFO head', (j) async {
      var outcome = Outcome.retryLater;
      final calls = <String>[];
      final o = Outbox(j, (m) async {
        calls.add(m.operationId);
        return outcome;
      });
      o.enqueue(const Mutation('a', 'one'));
      o.enqueue(const Mutation('b', 'two'));
      await o.drain();
      outcome = Outcome.conflict;
      await o.drain();
      check(
        calls.join(',') == 'a,a' && j.recover().length == 2,
        'conflict skipped head',
      );
    });
    await test('duplicate pending ID accepted only for identical payload', (
      j,
    ) async {
      final o = Outbox(j, (m) async => Outcome.applied);
      o.enqueue(const Mutation('a', 'one'));
      o.enqueue(const Mutation('a', 'one'));
      try {
        o.enqueue(const Mutation('a', 'two'));
        throw Exception('should reject');
      } on StateError {
        check(j.recover().single.payload == 'one', 'corrupted payload');
      }
    });
    await test('failed journal acknowledgement leaves mutation replayable', (
      j,
    ) async {
      final f = FailingJournal();
      final server = FakeServer();
      final o = Outbox(f, (m) async => server.apply(m));
      o.enqueue(const Mutation('a', 'one'));
      f.fail = true;
      try {
        await o.drain();
        throw Exception('should fail');
      } on FileSystemException {}
      check(o.pending.length == 1 && f.recover().length == 1, 'premature ack');
      f.fail = false;
      await o.drain();
      check(
        server.effects == 1 && f.recover().isEmpty,
        'duplicate after failed ack',
      );
    });
    print('$passed tests passed');
  } finally {
    root.deleteSync(recursive: true);
  }
}
