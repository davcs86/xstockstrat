# Test-Data Inventory — xstockstrat-identity

The catalog of centralized mocked/dummy domain data for the identity unit tests (`node --test`).
System rules live in `docs/patterns/test-data-inventory.md` (Constitution C-13); this file is the
**live catalog** — keep it in the same commit as any fixture change.

## Canonical fixtures

| Domain entity | Fixture symbol(s) | Module | Shape source | Consumed by |
|---|---|---|---|---|
| User row (snake_case `identity.users` columns) | `USER_ROW` | `src/__tests__/fixtures/users.ts` | `migrations/001_identity_tables.up.sql` (`identity.users`) | `identityServiceImpl.test.ts`, `externalIdentity.test.ts`, `roleWire.test.ts` |
