package com.dragonuncaged.tetherutility.proxy

import java.util.concurrent.CountDownLatch

/**
 * Runs [work] once, later, on a thread that is started right away. A phone that has
 * run out of memory for threads can then still clean up.
 */
class Reserved(
    name: String,
    newThread: (Runnable) -> Thread = { Thread(it, name).apply { isDaemon = true } },
    work: () -> Unit,
) {
    private val go = CountDownLatch(1)

    init {
        newThread {
            go.await()
            work()
        }.start()
    }

    /** Lets the work begin and returns at once. */
    fun run() = go.countDown()
}
