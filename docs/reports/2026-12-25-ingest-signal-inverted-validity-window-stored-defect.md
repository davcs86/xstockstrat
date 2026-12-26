# Defect: A signal whose valid_until is before valid_from is stored

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: dead-data-accepted
**Environment**: dev (main-dev; the Python service at a2fca28 and its Go port behave the same)
**Affected service(s)**: xstockstrat-ingest
**Config-only fix possible**: no

## Observed

`IngestSignal` stores a signal whose validity ends before it starts and answers OK. Such a signal is never active, so
an active-window query never returns it, and the caller is not told. Recorded from the running Python service
(`signals.json`, step `bad_window`: valid from 2024-01-02, valid until 2024-01-01).

The behavior is the Python service's, kept on purpose: feature 397 ports the service without changing its logic.

## Expected

The signal is refused with INVALID_ARGUMENT.

## Reproduction

1. Call `IngestSignal` with `valid_from` 2024-01-02 and `valid_until` 2024-01-01: OK, with a new `signal_id`.

## Evidence

`services/xstockstrat-ingest/internal/signals/ingest.go:90`
> func validate(sig *ingestv1.ExternalSignal) error {

`services/xstockstrat-ingest/internal/testdata/golden/signals.json:734`
>    "id": "bad_window",

## Root cause hypothesis

`validate` checks source, symbol, direction and conviction, not the window.

## Confidence

high
