import 'dart:async';
import 'package:flutter/material.dart';

void main() {
  var failFirst = true;
  runApp(
    MaterialApp(
      home: RepairDemo(
        saveQuantity: (quantity) async {
          await Future<void>.delayed(const Duration(milliseconds: 700));
          if (failFirst) {
            failFirst = false;
            throw const RejectedWrite();
          }
        },
      ),
    ),
  );
}

class RejectedWrite implements Exception {
  const RejectedWrite();
}

class RepairDemo extends StatefulWidget {
  const RepairDemo({super.key, required this.saveQuantity});
  // For this lab, rejection is definite. A timeout needs separate reconciliation.
  final Future<void> Function(int quantity) saveQuantity;
  @override
  State<RepairDemo> createState() => _RepairDemoState();
}

class _RepairDemoState extends State<RepairDemo> {
  int _confirmed = 0, _visible = 0, _revision = 0;
  bool _saving = false, _failed = false;

  void _increment() {
    setState(() {
      _visible++;
      _revision++;
      _failed = false;
    });
    if (!_saving) unawaited(_drain());
  }

  Future<void> _drain() async {
    setState(() => _saving = true);
    try {
      while (mounted && _visible != _confirmed) {
        final target = _visible;
        final sentRevision = _revision;
        try {
          await widget.saveQuantity(target);
        } on RejectedWrite {
          if (!mounted) return;
          if (sentRevision == _revision) {
            setState(() {
              _visible = _confirmed;
              _failed = true;
            });
          }
          // An older rejection cannot erase newer edits.
          continue;
        }
        if (!mounted) return;
        _confirmed = target;
      }
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('Optimistic quantity repair')),
    body: Center(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text('Quantity: $_visible'),
          Text('Confirmed: $_confirmed'),
          Text(
            _saving
                ? 'Saving…'
                : _failed
                ? 'Save rejected. Restored.'
                : 'Synced',
          ),
          FilledButton(onPressed: _increment, child: const Text('Add one')),
        ],
      ),
    ),
  );
}
