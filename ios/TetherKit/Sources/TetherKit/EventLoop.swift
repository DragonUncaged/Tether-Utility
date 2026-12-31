import Darwin
import Foundation

/// Runs everything of one server on one thread, with kqueue telling which sockets
/// are ready. A thread per connection, as on Android, would not fit into the
/// little memory iOS gives an extension.
final class EventLoop: @unchecked Sendable {
    /// What a socket is watched for, and who is told. Used on the loop's thread only.
    final class Watch {
        fileprivate let id: UInt
        let fd: Int32
        fileprivate let ready: () -> Void
        fileprivate(set) var reading = false
        fileprivate(set) var writing = false

        fileprivate init(id: UInt, fd: Int32, ready: @escaping () -> Void) {
            self.id = id
            self.fd = fd
            self.ready = ready
        }
    }

    private let queue: Int32
    private let lock = NSLock()
    private var posted: [@Sendable () -> Void] = [] // guarded by lock
    private var finished = false // guarded by lock
    private let ended = DispatchSemaphore(value: 0)

    private var watches: [UInt: Watch] = [:]
    private var lastID: UInt = 0
    private var stopping = false

    init() throws {
        queue = kqueue()
        guard queue >= 0 else { throw SocketError(errno) }
        change(ident: 0, filter: EVFILT_USER, flags: EV_ADD | EV_CLEAR)
    }

    /// `tick` runs after every round of events. It returns the longest time in
    /// seconds until it wants to run again, or nil to sleep until something happens.
    func run(tick: @escaping @Sendable () -> TimeInterval?) {
        let thread = Thread { [self] in
            loop(tick)
            lock.withLock {
                finished = true
                posted = []
                Darwin.close(queue)
            }
            ended.signal()
        }
        thread.name = "proxy"
        thread.stackSize = 256 * 1024
        thread.start()
    }

    /// Runs `work` on the loop's thread. Does nothing once the loop has ended.
    func post(_ work: @escaping @Sendable () -> Void) {
        lock.withLock {
            guard !finished else { return }
            posted.append(work)
            change(ident: 0, filter: EVFILT_USER, flags: 0, fflags: UInt32(NOTE_TRIGGER))
        }
    }

    /// Closes all sockets and ends the loop. Call on the loop's thread.
    func stop() {
        stopping = true
        watches.values.forEach { Darwin.close($0.fd) }
        watches = [:] // events of this round may still follow and must find nobody
    }

    func waitUntilEnded(timeout: TimeInterval) { _ = ended.wait(timeout: .now() + timeout) }

    func watch(_ fd: Int32, ready: @escaping () -> Void) -> Watch {
        lastID += 1
        let watch = Watch(id: lastID, fd: fd, ready: ready)
        watches[watch.id] = watch
        return watch
    }

    func update(_ watch: Watch, read: Bool, write: Bool) {
        if watch.reading != read {
            watch.reading = read
            change(ident: UInt(watch.fd), filter: EVFILT_READ, flags: read ? EV_ADD : EV_DELETE, id: watch.id)
        }
        if watch.writing != write {
            watch.writing = write
            change(ident: UInt(watch.fd), filter: EVFILT_WRITE, flags: write ? EV_ADD : EV_DELETE, id: watch.id)
        }
    }

    /// Forgets and closes the socket. Events already on their way find nobody.
    func close(_ watch: Watch) {
        if watches.removeValue(forKey: watch.id) != nil { Darwin.close(watch.fd) }
    }

    private func change(ident: UInt, filter: Int32, flags: Int32, fflags: UInt32 = 0, id: UInt = 0) {
        var event = Darwin.kevent(
            ident: ident, filter: Int16(filter), flags: UInt16(flags), fflags: fflags, data: 0,
            udata: UnsafeMutableRawPointer(bitPattern: id)
        )
        _ = kevent(queue, &event, 1, nil, 0, nil)
    }

    private func loop(_ tick: () -> TimeInterval?) {
        var events = [Darwin.kevent](repeating: Darwin.kevent(), count: 64)
        while !stopping {
            let count: Int32
            if let wait = tick() {
                var time = timespec(tv_sec: Int(wait), tv_nsec: Int((wait - wait.rounded(.down)) * 1e9))
                count = kevent(queue, nil, 0, &events, Int32(events.count), &time)
            } else {
                count = kevent(queue, nil, 0, &events, Int32(events.count), nil)
            }
            for event in events.prefix(Int(max(count, 0))) {
                if event.filter == Int16(EVFILT_USER) {
                    let work = lock.withLock { () -> [@Sendable () -> Void] in
                        defer { posted = [] }
                        return posted
                    }
                    work.forEach { $0() }
                } else {
                    watches[UInt(bitPattern: event.udata)]?.ready()
                }
            }
        }
    }
}

/// The reason a socket call failed.
public struct SocketError: Error, Equatable, CustomStringConvertible {
    public let code: Int32
    init(_ code: Int32) { self.code = code }
    public var description: String { String(cString: strerror(code)) }
}

/// Seconds that also pass while the device sleeps.
func monotonicTime() -> TimeInterval { TimeInterval(clock_gettime_nsec_np(CLOCK_MONOTONIC_RAW)) / 1e9 }

/// Lets this process have `count` files and sockets open, or as many as the system permits.
func allowOpenFiles(_ count: Int) {
    var limit = rlimit()
    guard getrlimit(RLIMIT_NOFILE, &limit) == 0, limit.rlim_cur < rlim_t(count) else { return }
    limit.rlim_cur = min(rlim_t(count), limit.rlim_max)
    setrlimit(RLIMIT_NOFILE, &limit)
}

/// A socket that never blocks and never raises SIGPIPE.
func makeSocket(_ family: Int32, _ type: Int32) throws -> Int32 {
    let fd = socket(family, type, 0)
    guard fd >= 0 else { throw SocketError(errno) }
    prepare(fd)
    if type == SOCK_STREAM { setOption(fd, IPPROTO_TCP, TCP_NODELAY, 1) }
    return fd
}

func prepare(_ fd: Int32) {
    _ = fcntl(fd, F_SETFL, fcntl(fd, F_GETFL) | O_NONBLOCK)
    _ = fcntl(fd, F_SETFD, FD_CLOEXEC)
    setOption(fd, SOL_SOCKET, SO_NOSIGPIPE, 1)
}

@discardableResult
func setOption(_ fd: Int32, _ level: Int32, _ name: Int32, _ value: Int32) -> Bool {
    var value = value
    return setsockopt(fd, level, name, &value, socklen_t(MemoryLayout<Int32>.size)) == 0
}

/// The local end of a socket.
func localEndpoint(_ fd: Int32) -> Endpoint? {
    var storage = sockaddr_storage()
    var length = socklen_t(MemoryLayout<sockaddr_storage>.size)
    let result = withUnsafeMutablePointer(to: &storage) {
        $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { getsockname(fd, $0, &length) }
    }
    return result == 0 ? Endpoint(storage) : nil
}
