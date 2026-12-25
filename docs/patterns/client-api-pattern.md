# Client API Pattern

The `xstockstrat-ui` consolidated SvelteKit frontend uses this pattern for the client-side data access of its workspace pages (`/trader`, `/insights`, `/config-ui`). All reads go through `createQuery` modules; all writes go through `createMutation` modules or a record form. Account pages (`/accounts/**`) are loaded on the server and saved by form actions instead — see `services/xstockstrat-ui/CLAUDE.md` § Writing a page.

This follows feature `044-client-api-pattern`, ported to Svelte by feature 391.

---

## Library Stack

| Library | Version | Role |
|---|---|---|
| `@tanstack/svelte-query` | `6.4.12` | Query + mutation management, caching, refetch intervals (`createQuery`, `createMutation`) |
| `@tanstack/query-core` | `5.108.9` | The framework-free core the pure modules import (`queryClient.ts`, `alertShared.ts`), so their tests need no Svelte compiler |
| `@connectrpc/connect-web` | existing | Typed browser clients (unchanged) |

`@connectrpc/connect-query` is **not** used — query modules call the `src/lib/browserClients/` Connect clients inside `queryFn`/`mutationFn`. Cache normalization (`@normy/react-query`) is superseded by feature 391: a mutation invalidates the keys it affects.

---

## Directory Structure

`xstockstrat-ui` uses a single `src/` tree. Every query and mutation module lives in `src/lib/client/`, whichever segment uses it.

```
src/
  lib/
    client/                     # browser state: queries, mutations, forms, streams
      useOrders.ts
      usePortfolio.ts
      usePlaceOrder.ts
      useStrategies.ts
      useAccountPortfolios.ts
      useBacktest.ts
      useConfigKeys.ts
      useSetConfig.ts
      useAuditLog.ts
      useSignalSources.ts
      useSignalSourceMutations.ts
      useInvalidatingMutation.ts  # the one "call an RPC, then read keys again" factory
      recordForm.svelte.ts        # the contract of every Add and Edit form
      stream.svelte.ts            # reconnectingStream
    queryClient.ts              # createQueryClient()
    mutationErrorStore.ts       # the fallback report of a failed write
    browserClients/             # per-(service × segment) Connect clients
      transport.ts
      tradingClient.ts
      portfolioClient.ts
      analysisClient.ts
      configClient.ts
      ingestClient.ts
      marketDataClient.ts
      notifyClient.ts
  routes/
    (app)/+layout.svelte        # creates the QueryClient and renders QueryClientProvider
```

---

## Shared Provider/Config Template

### `src/lib/queryClient.ts`

```ts
import { MutationCache, QueryClient } from '@tanstack/query-core';
import { errMessage } from '@/lib/errMessage';
import { reportMutationError, shouldReportMutationError } from '@/lib/mutationErrorStore';

export function createQueryClient(): QueryClient {
  return new QueryClient({
    mutationCache: new MutationCache({
      onError: (error, _vars, _ctx, mutation) => {
        if (shouldReportMutationError(mutation.options.meta))
          reportMutationError(errMessage(error));
      },
    }),
    defaultOptions: {
      queries: { staleTime: 5_000, retry: 1 },
    },
  });
}
```

### `src/routes/(app)/+layout.svelte`

```svelte
<script lang="ts">
  import { QueryClientProvider } from '@tanstack/svelte-query';
  import { createQueryClient } from '@/lib/queryClient';

  let { data, children } = $props();
  const queryClient = createQueryClient();
</script>

<QueryClientProvider client={queryClient}>
  <!-- AppShell … -->
  {@render children()}
</QueryClientProvider>
```

The client is created **inside the layout component**, one per browser session — never as a module singleton, which on the server would share one person's cache with another. There is one cache for the whole signed-in app, so a segment change keeps it.

---

## Query Module Example

Reference implementation: `services/xstockstrat-ui/src/lib/client/useStrategies.ts`

```ts
import { createQuery } from '@tanstack/svelte-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';

export function useStrategies() {
  return createQuery(() => ({
    queryKey: ['analysis-strategies'],
    queryFn: () => analysisClient.listStrategies({ page: { pageSize: 50 } }),
    refetchInterval: 30_000,
  }));
}
```

Key rules:
- `createQuery` takes a **function** returning the options, so they follow reactive state. An argument that changes is passed to the `use*` function as a function too: `useOrder(() => data.orderId)`, `useOrders(() => ({ mode, selectedAccountId, filters }))`.
- `queryKey` is a stable array — include all variables that affect the query result (e.g. `['orders', mode, selectedAccountId, filters]`). Keep an existing key as it is: other pages invalidate it.
- `queryFn` calls a `src/lib/browserClients/` export directly
- The result type comes from the client (`Awaited<ReturnType<typeof client.method>>` where it must be named) — never `any`
- A proto message kept in component state goes in `$state.raw`, never `$state`

---

## Mutation Module Example

Reference implementation: `services/xstockstrat-ui/src/lib/client/usePlaceOrder.ts`

```ts
import type { Order } from '@xstockstrat/proto/trading/v1/trading_pb';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import { useInvalidatingMutation } from './useInvalidatingMutation';

type PlaceOrderInput = Parameters<typeof tradingClient.placeOrder>[0];

export function usePlaceOrder() {
  return useInvalidatingMutation<PlaceOrderInput, Order>(
    (req) => tradingClient.placeOrder(req),
    [['orders']],
    { meta: { errorHandled: true } },
  );
}
```

Key rules:
- Use `Parameters<typeof client.method>[0]` for the input type — **not** the proto message class directly. Proto message classes extend `Message<...>` (protobuf-es v2) and require a `$typeName` field, making plain object literals incompatible. `Parameters<...>[0]` resolves to the accepted type from the Connect client.
- Build on `useInvalidatingMutation(mutationFn, invalidateKeys, options?)` (`src/lib/client/useInvalidatingMutation.ts`): its `onSuccess` invalidates the keys so dependent queries read again. `invalidateKeys` may be a function of the input and the result (`useCancelOrder` adds `['order', req.orderId]`).
- **A failed write is never silent.** The `MutationCache`'s `onError` reports any failure to `mutationErrorStore`, and the shell toasts it (`toast.failure` in `src/routes/(app)/+layout.svelte`). A write that tells its own failure where it happened sets `meta: { errorHandled: true }` so the fallback stays quiet; a per-call `onError` or a `try`/`catch` does not (UI constitution UI-9).
- `ConnectError` carries `rawMessage` and `code`; handle it explicitly when callers need the gRPC status

### Record forms

An Add or an Edit of a record is a page of its own, and `recordForm(() => ({ save, invalidate, saved, back, … }))` (`src/lib/client/recordForm.svelte.ts`) carries its contract: one submit at a time, the list's keys read again, the sheet closed or the page left, the toast, and the failure shown in the form by the kit's words. Its `save` calls the browser client. `once: true` marks a write that must not repeat (placing an order): an unknown outcome is reported as "no answer", never as "try again".

### Streams

A server stream uses `reconnectingStream(key, open, onItem)` (`src/lib/client/stream.svelte.ts`): backoff on a retryable error, a `terminal` message on one that is not.

---

## Rules

These rules enforce FR-3, FR-4, and FR-10 of feature `044-client-api-pattern`.

1. **A read is a named `use*` function in `src/lib/client/`.** If a component needs data, create or reuse a query module for it; do not build a `createQuery` inline in a page. A write goes through a `use*` mutation or a record form's `save`.

2. **No direct `$effect`+`fetch` for data loading.** Use `createQuery` for reads and `createMutation` for writes. Nothing is fetched on the server for a workspace page.

3. **No `any` on a module's public surface.** Return types must be fully typed. `any` is banned from: exported function signatures, `queryFn` return types, and `mutationFn` parameters. Internal type-guard bodies are exempt.

4. **One file per domain.** Group related queries and mutations for the same entity domain in one file (e.g. `useOrders.ts` exports both `useOrders` and `useOrder`). Do not mix domains.

5. **Query keys must include all variables.** If the result changes when `mode`, `accountId`, or any other param changes, those params must be in the `queryKey` array. Missing query key segments cause stale-cache bugs.

---

## Reference Implementation

| Location | Purpose |
|---|---|
| `services/xstockstrat-ui/src/lib/client/` | Query and mutation modules, `recordForm`, `reconnectingStream`, account state |
| `services/xstockstrat-ui/src/lib/queryClient.ts` | `createQueryClient()` with the `MutationCache` fallback |
| `services/xstockstrat-ui/src/lib/mutationErrorStore.ts` | The slot the fallback failure is reported through |
| `services/xstockstrat-ui/src/routes/(app)/+layout.svelte` | `QueryClientProvider` and the fallback toast |
