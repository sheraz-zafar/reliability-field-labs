import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:optimistic_repair_lab/main.dart';

void main() {
  testWidgets('coalesces taps and ignores an older rejection', (tester) async {
    final sent = <int>[];
    final requests = <Completer<void>>[];
    await tester.pumpWidget(
      MaterialApp(
        home: RepairDemo(
          saveQuantity: (value) {
            sent.add(value);
            final next = Completer<void>();
            requests.add(next);
            return next.future;
          },
        ),
      ),
    );
    final add = find.text('Add one');
    for (var i = 0; i < 3; i++) {
      await tester.tap(add);
    }
    await tester.pump();
    expect(sent, [1]);
    expect(find.text('Quantity: 3'), findsOneWidget);
    requests[0].completeError(const RejectedWrite());
    await tester.pump();
    expect(sent, [1, 3]);
    expect(find.text('Quantity: 3'), findsOneWidget);
    expect(find.text('Saving…'), findsOneWidget);
    requests[1].complete();
    await tester.pump();
    expect(find.text('Confirmed: 3'), findsOneWidget);
    expect(find.text('Synced'), findsOneWidget);
  });

  testWidgets('latest rejection restores the confirmed value', (tester) async {
    final requests = <Completer<void>>[];
    await tester.pumpWidget(
      MaterialApp(
        home: RepairDemo(
          saveQuantity: (_) {
            final next = Completer<void>();
            requests.add(next);
            return next.future;
          },
        ),
      ),
    );
    final add = find.text('Add one');
    await tester.tap(add);
    requests[0].complete();
    await tester.pump();
    await tester.tap(add);
    await tester.pump();
    expect(find.text('Quantity: 2'), findsOneWidget);
    requests[1].completeError(const RejectedWrite());
    await tester.pump();
    expect(find.text('Quantity: 1'), findsOneWidget);
    expect(find.text('Confirmed: 1'), findsOneWidget);
    expect(find.text('Save rejected. Restored.'), findsOneWidget);
  });

  testWidgets('completion after leaving screen avoids setState', (
    tester,
  ) async {
    final request = Completer<void>();
    await tester.pumpWidget(
      MaterialApp(home: RepairDemo(saveQuantity: (_) => request.future)),
    );
    await tester.tap(find.text('Add one'));
    await tester.pumpWidget(const SizedBox());
    request.complete();
    await tester.pump();
    expect(tester.takeException(), isNull);
  });
}
