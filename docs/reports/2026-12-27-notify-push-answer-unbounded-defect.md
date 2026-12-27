# Defect: A push service's answer is read without a size or time limit

**Recorded**: 2026-12-27
**Severity**: SEV-3
**Impact type**: resource-exhaustion
**Environment**: dev (code reading, main-dev at faa34eae8; found while designing feature 408)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

`Push.Post` reads the whole answer body before it judges the status. The only limit is inactivity: each read may take up to 10
seconds. The context of a dispatch has no deadline either. A signed-in user can register a public host of their own that sends one
byte every few seconds; every alert that reaches that user then holds one goroutine and one connection for as long as that host
wants, and the user's other devices, which come next in the same loop, never get the push.

## Expected

One send ends after a fixed total time, and at most a small, fixed part of the answer body is read.

## Reproduction

1. Register a subscription whose endpoint is a public HTTPS host that answers `201` with chunked encoding and one byte every 5 seconds.
2. Emit alerts of severity WARNING targeted at that user.
3. The goroutine count of notify grows by one per alert and does not come down.

## Evidence

`services/xstockstrat-notify/internal/outbound/push.go` (`Post`)
> if _, err := io.Copy(io.Discard, resp.Body); err != nil {

`services/xstockstrat-notify/internal/outbound/push.go`
> const pushInactivityLimit = 10 * time.Second

## Root cause hypothesis

The port kept the inactivity limit of the Node.js web-push library, which was written for trusted push services.

## Confidence

high
