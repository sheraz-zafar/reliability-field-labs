// In-memory draft sync for one document. Call from one serialized event loop.
class DraftSync(initialText: String, initialRevision: Long, private val session: String) {
    init { require(initialRevision >= 0 && session.isNotBlank()) }

    data class Write(val key: String, val expectedRevision: Long, val text: String)
    data class Conflict(val revision: Long, val remoteText: String)
    var text = initialText
        private set
    var serverRevision = initialRevision
        private set
    var conflict: Conflict? = null
        private set
    private var committedText = initialText
    private var active: Write? = null
    private var sequence = 0L
    val dirty: Boolean get() = text != committedText

    fun edit(value: String) { text = value }

    // A transport timeout does not prove the server never applied the write.
    fun nextWrite(): Write? {
        if (conflict != null) return null
        active?.let { return it }
        if (!dirty) return null
        sequence = Math.addExact(sequence, 1L)
        return Write("$session:$sequence", serverRevision, text).also { active = it }
    }

    fun accepted(key: String, revision: Long): Boolean {
        val sent = active ?: return false
        if (sent.key != key || revision <= sent.expectedRevision) return false
        serverRevision = revision
        committedText = sent.text
        active = null
        return true
    }

    fun rejected(key: String, revision: Long, remoteText: String): Boolean {
        val sent = active ?: return false
        if (sent.key != key || revision <= sent.expectedRevision) return false
        conflict = Conflict(revision, remoteText)
        active = null
        return true
    }

    fun resolve(mergedText: String? = null): Boolean {
        val remote = conflict ?: return false
        serverRevision = remote.revision
        committedText = remote.remoteText
        text = mergedText ?: remote.remoteText
        conflict = null
        return true
    }
}

fun main() {
    fun fresh() = DraftSync("original", 10, "session-a")

    run {
        val d = fresh()
        check(!d.dirty && d.nextWrite() == null)
        d.edit("draft one")
        d.edit("draft two")
        val w = checkNotNull(d.nextWrite())
        check(w.text == "draft two" && w.expectedRevision == 10L)
    }
    run {
        val d = fresh()
        d.edit("sent")
        val w = checkNotNull(d.nextWrite())
        d.edit("new edit")
        check(d.nextWrite() == w)
        check(d.accepted(w.key, 11))
        val next = checkNotNull(d.nextWrite())
        check(next.key != w.key && next.text == "new edit" && next.expectedRevision == 11L)
        check(!d.accepted(w.key, 12) && !d.rejected(w.key, 99, "stale conflict"))
        check(d.nextWrite() == next && d.conflict == null)
        check(d.accepted(next.key, 12) && !d.dirty)
    }
    run {
        val d = fresh()
        d.edit("temporary")
        val w = checkNotNull(d.nextWrite())
        d.edit("original")
        check(!d.dirty && d.nextWrite() == w)
        check(d.accepted(w.key, 11))
        check(d.dirty && d.nextWrite()?.text == "original")
    }
    run {
        val d = fresh()
        d.edit("local")
        val w = checkNotNull(d.nextWrite())
        check(!d.accepted(w.key, 10) && !d.rejected(w.key, 9, "old"))
        check(d.nextWrite() == w && d.serverRevision == 10L)
    }
    run {
        val d = fresh()
        d.edit("local before conflict")
        val w = checkNotNull(d.nextWrite())
        check(d.rejected(w.key, 14, "remote"))
        d.edit("local after conflict")
        check(d.conflict?.remoteText == "remote" && d.nextWrite() == null)
        check(!d.accepted(w.key, 15))
        check(d.resolve(d.text))
        val rebased = checkNotNull(d.nextWrite())
        check(rebased.key != w.key && rebased.expectedRevision == 14L && rebased.text == "local after conflict")
    }
    run {
        val d = fresh()
        d.edit("local")
        val w = checkNotNull(d.nextWrite())
        check(d.rejected(w.key, 12, "remote"))
        check(d.resolve() && !d.dirty && d.nextWrite() == null)
        check(d.text == "remote" && d.serverRevision == 12L)
    }
    println("6 draft sync scenarios passed")
}
