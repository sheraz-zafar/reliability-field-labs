import 'dart:async';
import 'dart:convert';
import 'dart:io';

/// A single-writer, restartable mutation outbox. Each operation ID is generated
/// externally and must be unique for the authenticated principal.
final class Mutation {
  final String operationId, payload;
  const Mutation(this.operationId, this.payload);
  Map<String, Object> toJson() => {'id': operationId, 'payload': payload};
  factory Mutation.fromJson(Map<String, dynamic> json) =>
      Mutation(json['id'] as String, json['payload'] as String);
}

enum Outcome { applied, alreadyApplied, conflict, retryLater }

typedef Transport = Future<Outcome> Function(Mutation);

abstract interface class Journal {
  List<Mutation> recover();
  void store(List<Mutation> pending);
}

/// Atomic replacement for single-process restart recovery on the same local
/// filesystem. No cross-process lock or power-loss durability claim.
final class FileJournal implements Journal {
  final File file;
  const FileJournal(this.file);
  @override
  List<Mutation> recover() {
    if (!file.existsSync()) return [];
    final data = jsonDecode(file.readAsStringSync()) as List<dynamic>;
    return data
        .map((e) => Mutation.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  @override
  void store(List<Mutation> pending) {
    final temp = File('${file.path}.next');
    temp.writeAsStringSync(
      jsonEncode(pending.map((m) => m.toJson()).toList()),
      flush: true,
    );
    temp.renameSync(file.path);
  }
}

final class Outbox {
  final Journal journal;
  final Transport transport;
  final Duration timeout;
  List<Mutation> _pending;
  Future<void>? _drain;

  Outbox(
    this.journal,
    this.transport, {
    this.timeout = const Duration(seconds: 2),
  }) : _pending = journal.recover() {
    if (_pending.map((m) => m.operationId).toSet().length != _pending.length) {
      throw StateError('duplicate operation IDs in recovered journal');
    }
  }
  List<Mutation> get pending => List.unmodifiable(_pending);
  void _replace(List<Mutation> next) {
    journal.store(next); // no visible queue change until journal write succeeds
    _pending = next;
  }

  void enqueue(Mutation m) {
    if (m.operationId.isEmpty) throw ArgumentError('empty operation ID');
    final existing = _pending.where((x) => x.operationId == m.operationId);
    if (existing.isNotEmpty) {
      if (existing.first.payload != m.payload)
        throw StateError('id reused with different payload');
      return;
    }
    _replace([..._pending, m]);
  }

  /// Reconnect/lifecycle listeners share this one draining future. A timeout
  /// says nothing about server commitment, so preserve the exact head ID.
  Future<void> drain() {
    if (_drain case final active?) return active;
    final completion = Completer<void>();
    _drain = completion.future;
    Future<void> run() async {
      try {
        while (_pending.isNotEmpty) {
          final head = _pending.first;
          Outcome result;
          try {
            result = await transport(head).timeout(timeout);
          } on TimeoutException {
            break;
          } on IOException {
            break;
          }
          if (result != Outcome.applied && result != Outcome.alreadyApplied)
            break;
          // enqueue may have appended while awaiting: retain those entries.
          _replace(_pending.skip(1).toList());
        }
        completion.complete();
      } catch (error, stack) {
        completion.completeError(error, stack);
      } finally {
        _drain = null;
      }
    }

    unawaited(run());
    return completion.future;
  }
}
