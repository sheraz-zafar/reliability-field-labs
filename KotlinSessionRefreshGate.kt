import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

/**
 * Token-free coordinator for single-flight session renewal.
 * Your networking layer holds sensitive credentials separately; this gate
 * only publishes an immutable authorization result under the same lock.
 */
class SessionRefreshGate(private val clock: () -> Long, private val cooldownMs: Long) {
    init { require(cooldownMs >= 0) }
    class Ticket internal constructor(val epoch: Long, val id: Long)
    data class Lease(val version: Long, val expiresAt: Long)
    sealed interface Decision {
        data class Start(val ticket: Ticket) : Decision
        data class Join(val ticket: Ticket) : Decision
        data class Use(val lease: Lease) : Decision
        data class Backoff(val until: Long) : Decision
        data object SignedOut : Decision
    }
    enum class Completion { ACCEPTED, STALE, INVALID }
    private val lock = ReentrantLock()
    private var epoch = 0L
    private var sequence = 0L
    private var active = false
    private var lease: Lease? = null
    private var pending: Ticket? = null
    private var retryAt: Long? = null

    fun login() = lock.withLock {
        epoch = Math.addExact(epoch, 1)
        active = true
        pending = null
        lease = null
        retryAt = null
    }

    fun logout() = lock.withLock {
        epoch = Math.addExact(epoch, 1)
        active = false
        pending = null
        lease = null
        retryAt = null
    }

    fun request(): Decision = lock.withLock {
        if (!active) return Decision.SignedOut
        val now = clock()
        lease?.takeIf { now < it.expiresAt }?.let { return Decision.Use(it) }
        pending?.let { return Decision.Join(it) }
        retryAt?.takeIf { now < it }?.let { return Decision.Backoff(it) }
        sequence = Math.addExact(sequence, 1)
        val ticket = Ticket(epoch, sequence)
        pending = ticket
        Decision.Start(ticket)
    }

    /** Only the exact currently outstanding attempt can publish or fail. */
    fun complete(ticket: Ticket, expiresAt: Long?, version: Long? = null): Completion = lock.withLock {
        if (!active || ticket != pending || ticket.epoch != epoch) return Completion.STALE
        val now = clock()
        pending = null
        if (expiresAt == null || version == null || expiresAt <= now || version < 0) {
            retryAt = try { Math.addExact(now, cooldownMs) } catch (_: ArithmeticException) { Long.MAX_VALUE }
            lease = null
            return Completion.INVALID
        }
        retryAt = null
        lease = Lease(version, expiresAt)
        Completion.ACCEPTED
    }
}
