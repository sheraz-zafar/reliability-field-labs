import unittest
from django.db import transaction  # available after installing requirements
from outbox_lab import (Document, Outbox, Receipt, create_schema, create_document,
                        drain_once, deliver_to_simulated_sink)


class OutboxTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        create_schema()

    def setUp(self):
        for model in (Receipt, Outbox, Document):
            model.objects.all().delete()

    def test_rollback_discards_business_row_and_event(self):
        woke = []
        with self.assertRaises(RuntimeError):
            with transaction.atomic():
                create_document("draft", "e1", lambda: woke.append(True))
                raise RuntimeError("rollback")
        self.assertEqual(Document.objects.count(), 0)
        self.assertEqual(Outbox.objects.count(), 0)
        self.assertEqual(woke, [])

    def test_outer_commit_wakes_worker_only_after_commit(self):
        woke = []
        with transaction.atomic():
            create_document("draft", "e1", lambda: woke.append(True))
            self.assertEqual(woke, [])
        self.assertEqual(woke, [True])

    def test_poll_recovers_without_wakeup(self):
        create_document("draft", "e1")
        drain_once()
        self.assertTrue(Outbox.objects.get(event_key="e1").sent)
        self.assertEqual(Receipt.objects.count(), 1)

    def test_lost_local_ack_retries_without_duplicate_receipt(self):
        create_document("draft", "e1")
        def crash():
            raise RuntimeError("lost ack")
        with self.assertRaisesRegex(RuntimeError, "lost ack"):
            drain_once(after_delivery=crash)
        self.assertFalse(Outbox.objects.get(event_key="e1").sent)
        self.assertEqual(Receipt.objects.count(), 1)
        drain_once()
        drain_once()
        self.assertTrue(Outbox.objects.get(event_key="e1").sent)
        self.assertEqual(Receipt.objects.count(), 1)

    def test_sink_failure_leaves_event_pending(self):
        create_document("draft", "e1")
        def unavailable(_):
            raise OSError("sink unavailable")
        with self.assertRaises(OSError):
            drain_once(deliver=unavailable)
        self.assertFalse(Outbox.objects.get(event_key="e1").sent)
        drain_once()
        self.assertEqual(Receipt.objects.count(), 1)

    def test_wrong_payload_with_same_key_fails_closed(self):
        doc = create_document("draft", "e1")
        Receipt.objects.create(event_key="e1", document_id=doc.pk + 1)
        with self.assertRaises(ValueError):
            drain_once()
        self.assertFalse(Outbox.objects.get(event_key="e1").sent)

    def test_worker_rejects_open_transaction(self):
        with transaction.atomic():
            with self.assertRaisesRegex(RuntimeError, "outside"):
                drain_once()


if __name__ == "__main__":
    unittest.main()

