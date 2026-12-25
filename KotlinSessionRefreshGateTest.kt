import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicLong
import kotlin.concurrent.thread

fun main() {
    var passed = 0
    fun test(name: String, fn: () -> Unit) {
        fn()
        passed++
        println("PASS: $name")
    }
    val tick = AtomicLong(100)
    val gate = SessionRefreshGate(tick::get, 25)
    fun leader() = (gate.request() as SessionRefreshGate.Decision.Start).ticket
    test("signed-out state blocks refresh") {
        check(gate.request() == SessionRefreshGate.Decision.SignedOut)
    }
    test("64 concurrent callers get exactly one owner") {
        gate.login()
        val ready = CountDownLatch(64)
        val release = CountDownLatch(1)
        val results = ConcurrentLinkedQueue<SessionRefreshGate.Decision>()
        val threads = List(64) { thread {
            ready.countDown()
            release.await()
            results.add(gate.request())
        } }
        ready.await()
        release.countDown()
        threads.forEach { it.join() }
        val start = results.filterIsInstance<SessionRefreshGate.Decision.Start>().single()
        val joins = results.filterIsInstance<SessionRefreshGate.Decision.Join>()
        check(joins.size == 63 && joins.all { it.ticket == start.ticket })
        check(gate.complete(start.ticket, 200, 1) == SessionRefreshGate.Completion.ACCEPTED)
        check(gate.request() == SessionRefreshGate.Decision.Use(SessionRefreshGate.Lease(1, 200)))
    }
    test("expiry boundary begins new attempt") {
        tick.set(200)
        val t = leader()
        check(gate.request() == SessionRefreshGate.Decision.Join(t))
        check(gate.complete(t, 300, 2) == SessionRefreshGate.Completion.ACCEPTED)
    }
    test("logout and relogin fence off delayed response") {
        tick.set(300)
        val old = leader()
        gate.logout()
        gate.login()
        val current = leader()
        check(gate.complete(old, 1000, 999) == SessionRefreshGate.Completion.STALE)
        check(gate.request() == SessionRefreshGate.Decision.Join(current))
        check(gate.complete(current, 400, 3) == SessionRefreshGate.Completion.ACCEPTED)
        check(gate.request() == SessionRefreshGate.Decision.Use(SessionRefreshGate.Lease(3, 400)))
    }
    test("invalid completion enforces retry cooldown") {
        tick.set(400)
        val t = leader()
        check(gate.complete(t, 400, 4) == SessionRefreshGate.Completion.INVALID)
        check(gate.request() == SessionRefreshGate.Decision.Backoff(425))
        tick.set(424)
        check(gate.request() == SessionRefreshGate.Decision.Backoff(425))
        tick.set(425)
        val next = leader()
        check(gate.complete(t, 1000, 999) == SessionRefreshGate.Completion.STALE)
        check(gate.complete(next, 500, 5) == SessionRefreshGate.Completion.ACCEPTED)
    }
    test("duplicate completion cannot replace accepted state") {
        tick.set(500)
        val t = leader()
        check(gate.complete(t, 600, 6) == SessionRefreshGate.Completion.ACCEPTED)
        check(gate.complete(t, null) == SessionRefreshGate.Completion.STALE)
        check(gate.request() == SessionRefreshGate.Decision.Use(SessionRefreshGate.Lease(6, 600)))
    }
    test("completion after logout cannot resurrect session") {
        tick.set(600)
        val t = leader()
        gate.logout()
        check(gate.complete(t, 1000, 7) == SessionRefreshGate.Completion.STALE)
        check(gate.request() == SessionRefreshGate.Decision.SignedOut)
    }
    test("ticket from a different coordinator is rejected") {
        gate.login()
        val t = leader()
        val other = SessionRefreshGate(tick::get, 25)
        other.login()
        val foreign = (other.request() as SessionRefreshGate.Decision.Start).ticket
        check(gate.complete(foreign, 1000, 8) == SessionRefreshGate.Completion.STALE)
        check(gate.request() == SessionRefreshGate.Decision.Join(t))
    }
    println("$passed tests passed")
}
