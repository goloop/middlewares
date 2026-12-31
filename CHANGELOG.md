# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.2.1] - 2026-12-31

`Recoverer` removes Content-Length, Content-Encoding, Content-Range, Cache-Control, ETag and Last-Modified set before the panic: with the old length the client saw a broken 500 response. A refused `Hijack` under `Compress` no longer loses the status code the handler sets afterwards.

## [1.2.0] - 2026-12-29

Group an IPv6 client by its /64 network in `KeyByIP`, and count an IPv4 address in its IPv6 form as that address. Leave partial content uncompressed and do not guess a content type on a flush before the first byte. Log a request whose handler panics. Read forwarded entries that carry a port or brackets. Match a configured CORS origin whatever its case or trailing slash.

## [1.1.0] - 2026-11-26

Read all forwarded address header lines and allow disabling the X-Real-IP fallback. Vary CORS responses by the request headers that determine them. Add an optional capacity limit for the in-memory rate limiter.

## [1.0.0] - 2026-10-18

Respect gzip quality values and preserve response status and cache variation. The v1 release keeps the existing import path and public API. Future incompatible changes require a new major version.

## [0.3.3] - 2026-09-21

Patch release.

### Fixed
- `MemoryRateLimitStore` shared by several `RateLimit` middlewares with
  different windows no longer lets one reset the other. The sweep that drops
  idle buckets judged every key by the window of the request that triggered
  it, so a request on a route with a short window deleted the bucket of a key
  an hourly limit was still holding, and the next attempt on that key got a
  fresh budget. Each bucket now records when it is back to full, from its own
  limit and window, and is dropped only after that.

## [0.3.2] - 2026-08-11

Patch release: the reference catches up with v0.3.0.

### Documentation
- `DOC.md` and `DOC.UK.md` now cover `RateLimit` (the store, the fail-closed
  default and its reason, the token-bucket memory reference, the RealIP
  caveat), `WithContextLogger`/`LoggerFrom`, and `WithHSTSPolicy`. Until now
  these lived only in the godoc.

## [0.3.1] - 2026-08-11

Patch release: documentation, prompted by a defect it went on to find.

### Documentation
- `RealIP` and `RealIPFrom` now say explicitly that the context is the only
  place the resolved address is written, and that `Request.RemoteAddr` is left
  untouched. The previous wording was true and easy to read past: a project
  keyed its rate limit on `RemoteAddr` believing the middleware had normalized
  it, and behind nginx that gave the whole userbase one shared bucket - the
  failure is silent, and only shows up in production because a developer
  hitting the API directly never goes through the proxy.
- A test pins the promise, so the sentence cannot quietly become untrue.

## [0.3.0] - 2026-08-11

Minor release: rate limiting, correlated logs and a full HSTS policy. All
additive.

### Added
- `RateLimit` limits how often one caller may return, with `RateLimitStore` as
  the decision point, `KeyByIP`/`KeyByHeader` for grouping, and 429 plus
  `Retry-After` and the `X-RateLimit-*` headers on the way out. Three projects
  wrote this for themselves and two found races in their own versions, which is
  the argument for it living here.
- When the store cannot answer, the request is refused with 503 by default
  rather than served. A limiter usually sits in front of sign-in, password
  reset and one-time codes, and a store outage that quietly removed the limit
  from exactly those routes would turn an availability problem into a security
  one. `WithFailOpen` chooses the other trade explicitly.
- `NewMemoryRateLimitStore` is a token bucket, not a fixed window: a window
  that resets on a schedule serves a full budget on each side of the boundary,
  which is twice the limit in an instant. It counts only what this process saw,
  and says so.
- `WithContextLogger` and `LoggerFrom` put a logger carrying the request
  identifier, method and path into the request context, so handler logs
  correlate with the request line by default instead of by everyone
  remembering. It is opt-in because it allocates per request.
- `WithHSTSPolicy` and `HSTS` carry `includeSubDomains` and `preload`, which a
  real policy almost always wants. `preload` is emitted only alongside
  `includeSubDomains`, since the browser lists reject it otherwise and a header
  that cannot be honoured is worse than an honest one. `WithHSTS(seconds)` is
  unchanged.

### Documentation
- `RealIP` now states what its safe default costs: behind a reverse proxy with
  no trusted-proxy policy, every client resolves to the proxy, so anything
  keyed by address - rate limits, audit trails, ban lists - silently becomes
  one budget shared by everyone. The default is still right; it is only correct
  once `WithTrustedProxies` names the proxy.
- The package documentation contrasts `RateLimit` with `Throttle` directly,
  since the two answer different questions and a service in front of expensive
  work usually wants both.

## [0.1.1] - 2026-07-10

### Documentation
- Documented the `compressWriter` and `responseWriter` `Write`/`WriteHeader`
  methods (status latching and buffering behaviour).

## [0.1.0]

Initial v0 release: a dependency-free set of HTTP middleware for `net/http`.

### Added

- `Middleware` type, `Chain` and `Handler` composition helpers.
- `RequestID` with a random generator, context accessor `RequestIDFrom`, and
  opt-in trusted inbound identifiers.
- `RealIP` with a trusted-proxy policy and context accessor `RealIPFrom`.
- `Recoverer` with a committed-response guard and configurable handler/logger.
- `Logger` built on `log/slog`, with skip and level options.
- `Timeout` built on `http.TimeoutHandler`.
- `Compress` (gzip) with size, type and level options and safe skip rules.
- `Throttle` in-process concurrency limiter.
- `CORS` with safe defaults and construction-time validation.
- `SecurityHeaders` and `MaxBytes`.
- Internal response-writer wrapper that preserves `Flush`, `Hijack` and
  `ReadFrom`.

### Fixed

- `Compress` no longer neutralizes an outer `Recoverer`: on a handler panic it
  discards the buffered partial response and re-panics, so `Recoverer` still
  sends a 500 instead of a 200 with a truncated body.
- `WithCompressLevel` validates the gzip level and ignores an out-of-range
  value, so a configuration mistake can no longer become a deferred nil-pointer
  panic on the first large request.
- The response-writer and compress wrappers implement `Unwrap`, so
  `http.ResponseController` (e.g. `SetWriteDeadline`) works through `Logger`,
  `Recoverer` and `Compress`.
- Informational 1xx responses (e.g. `103 Early Hints`) are forwarded without
  latching the status, so the final status is preserved.
- `RealIP` reads `X-Forwarded-For` from right to left, skipping trusted
  proxies, so a client-supplied left-most entry can no longer spoof the
  resolved address.
