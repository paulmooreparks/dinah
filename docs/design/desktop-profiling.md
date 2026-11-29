# Desktop heap and CPU profiling

The desktop owns an optional loopback profiling server. It starts only when the product's environment prefix followed by DESKTOP_PROFILE is a true boolean at startup. The default is off; an empty or false value creates no listener or receipt. An invalid value reports a startup warning and leaves profiling disabled. There is no page, applet, agent or settings-window control for this setting.

For the default product, set DINAH_DESKTOP_PROFILE=1 before starting a new process. This does not enable profiling in an already running process. Collection from a person's running process remains a separately authorized diagnostic action.

## Listener and access

The listener binds TCP4 127.0.0.1 on an allocated port. A private HTTP mux exposes only GET /debug/pprof/heap and GET /debug/pprof/profile. Every request needs the new process-start bearer token and the exact loopback Host, including its port. Browser Origin, Referer and Fetch Metadata headers are refused. The response has no CORS permission and uses no-store caching. The token never enters ordinary logs, exported diagnostics or an environment variable.

The local receipt is diagnostics/profiling/desktop-profile-PID-NONCE.json under the product state directory. It contains pid, url and token. Its filename nonce is independent of the token; startup logs only that filename. Unix creation uses exclusive mode 0600. Windows creation uses a protected DACL granting the current process user access, rather than relying on Go mode bits to restrict a Windows ACL. Receipt creation failure closes the listener. Normal shutdown removes the receipt, cancels active captures and joins admitted requests. An unexpected process exit can leave a stale private receipt, whose token is never reused on the next start.

The implementation uses runtime/pprof directly. Importing net/http/pprof would register global routes as a package initialization side effect, even when its exported handlers are later called on a private mux. This implementation neither imports that package nor replaces http.DefaultServeMux. Both service and desktop tests require the global mux to return 404 for the profile routes. See [the HTTP profiling package](https://pkg.go.dev/net/http/pprof) and [runtime profiling](https://pkg.go.dev/runtime/pprof).

## Capture contract

The heap route calls Lookup("heap").WriteTo with binary output. It accepts no query options, including gc=0 or gc=1, and never invokes a collection. The snapshot retains the runtime's normal GC-timing limitation. It cannot by itself establish all currently live objects.

The CPU route calls StartCPUProfile and StopCPUProfile. Its seconds option must be a single integer from 1 to 30; omission means 10 seconds. Other options are refused. A process-wide admission slot rejects a second CPU capture with HTTP 409 and a busy explanation, including when another App owns the active capture. A profiler already active outside this server also produces a clear conflict response. Cancellation or App shutdown stops the capture and releases admission. HTTP timeouts bound slow headers and writes.

Both profiles use the standard binary format accepted by go tool pprof. Command-line arguments, goroutine listings, symbols and traces have no HTTP route. Heap and CPU profiling remain opt-in capabilities even though the code ships in ordinary builds.

## Verification

Service tests cover disabled startup without a listener, loopback binding, missing and incorrect tokens, foreign Host and browser headers, route restrictions, untouched DefaultServeMux, refused query options, CPU bounds and admission, token rotation, parent cancellation, shutdown, private receipt permissions and failure cleanup. The no-forced-GC test disables automatic GC for its own fixture interval and verifies that a heap request does not increment the runtime GC counter. It never forces a collection.

Desktop tests cover the environment setting, App lifetime and the global mux with the full desktop dependency graph loaded. The dedicated desktop-profile-hidden.cjs check builds and starts an isolated hidden desktop, captures both profiles and opens each with go tool pprof. Its receipt records no token. It is an explicit profiling-change check, listed outside routine hidden gates so ordinary smoke runs keep profiling off. All profiles and settings used in these checks are invented or freshly created; the person's running desktop and state are outside their scope.

Windows receipt creation follows the documented [CreateFile security attributes](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilew) and [protected DACL string format](https://learn.microsoft.com/en-us/windows/win32/secauthz/security-descriptor-string-format).
