"""Single-worker SQLite demonstration; no network calls."""
import os
import django
from django.conf import settings

if not settings.configured:
    settings.configure(DATABASES={"default": {"ENGINE": "django.db.backends.sqlite3",
                                             "NAME": os.environ.get("LAB_DB", ":memory:")}},
                       INSTALLED_APPS=[], SECRET_KEY="synthetic-local-lab",
                       DEFAULT_AUTO_FIELD="django.db.models.AutoField")
django.setup()

from django.db import models, transaction, connection


class Document(models.Model):
    title = models.CharField(max_length=100)
    class Meta:
        app_label = "lab"


class Outbox(models.Model):
    event_key = models.CharField(max_length=100, unique=True)
    document_id = models.PositiveIntegerField()
    sent = models.BooleanField(default=False)
    class Meta:
        app_label = "lab"


class Receipt(models.Model):
    # Stand-in for an external API accepting an idempotency key.
    event_key = models.CharField(max_length=100, unique=True)
    document_id = models.PositiveIntegerField()
    class Meta:
        app_label = "lab"


def create_schema():
    with connection.schema_editor() as schema:
        for model in (Document, Outbox, Receipt):
            if model._meta.db_table not in connection.introspection.table_names():
                schema.create_model(model)


@transaction.atomic
def create_document(title, event_key, wake=lambda: None):
    doc = Document.objects.create(title=title)
    Outbox.objects.create(event_key=event_key, document_id=doc.pk)
    # This is only a latency optimization; periodic polling is the fallback.
    transaction.on_commit(wake, robust=True)
    return doc


def deliver_to_simulated_sink(event):
    receipt, _ = Receipt.objects.get_or_create(
        event_key=event.event_key, defaults={"document_id": event.document_id})
    if receipt.document_id != event.document_id:
        raise ValueError("idempotency key reused for a different document")


def drain_once(*, deliver=deliver_to_simulated_sink, after_delivery=lambda: None):
    if connection.in_atomic_block or not connection.get_autocommit():
        raise RuntimeError("run worker outside a database transaction")
    # Deliberately one worker; this is not a distributed claim/lease algorithm.
    for event in Outbox.objects.filter(sent=False).order_by("pk").iterator():
        deliver(event)
        after_delivery()  # crash window: sink accepted; local ack absent
        Outbox.objects.filter(pk=event.pk).update(sent=True)


if __name__ == "__main__":
    create_schema()
    import uuid
    create_document("Synthetic document", uuid.uuid4().hex)
    def crash():
        raise RuntimeError("simulated lost acknowledgement")
    try:
        drain_once(after_delivery=crash)
    except RuntimeError:
        print("Pending after lost acknowledgement:", Outbox.objects.filter(sent=False).count())
    drain_once()
    print("Pending after retry:", Outbox.objects.filter(sent=False).count())
    print("Receipts:", Receipt.objects.count())

