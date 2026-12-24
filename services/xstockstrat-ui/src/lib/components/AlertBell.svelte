<script lang="ts">
  import { untrack } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { page } from '$app/state';
  import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
  import { Alert as Notice, Badge, Button, Sheet } from '@hom3lab/tenant-kit-ui';
  import Bell from '@lucide/svelte/icons/bell';
  import BellOff from '@lucide/svelte/icons/bell-off';
  import type { Alert } from '@xstockstrat/proto/notify/v1/notify_pb';
  import { notifyClient } from '@/lib/browserClients/notifyClient';
  import {
    ALERT_UNREAD_COUNT_KEY,
    UNREAD_PAGE_SIZE,
    drainUnread,
    invalidateAlertReadModels,
    mergeUnread,
    pruneStreamed,
    severityLabel,
    severityTone,
  } from '@/lib/alertShared';
  import { reconnectingStream } from '@/lib/client/stream.svelte';

  // The shell's bell: the stored unread alerts merged with the live stream, and their mark-read.
  const queryClient = useQueryClient();
  let open = $state(false);
  let streamed = $state.raw<{ alert: Alert; seq: number }[]>([]);
  const readIds = new SvelteSet<string>();
  let pending = $state(false);
  let markNotice = $state<null | 'capped' | 'error'>(null);
  // pruneStreamed needs the sequence of the fetch that produced a result.
  let seq = 0;

  const unreadQuery = createQuery(() => ({
    queryKey: ALERT_UNREAD_COUNT_KEY,
    queryFn: async () => {
      const mine = ++seq;
      const res = await notifyClient.listAlerts({ unreadOnly: true, limit: UNREAD_PAGE_SIZE });
      return { alerts: res.alerts, seq: mine };
    },
  }));

  $effect(() => {
    const data = unreadQuery.data;
    if (!data) return;
    const resultIds = new Set(data.alerts.map((a) => a.alertId));
    streamed = pruneStreamed(
      untrack(() => streamed),
      resultIds,
      data.seq,
    );
  });

  const refreshUnread = () => queryClient.invalidateQueries({ queryKey: ALERT_UNREAD_COUNT_KEY });

  const markReadMutation = createMutation(() => ({
    mutationFn: (alertIds: string[]) => notifyClient.markAlertRead({ alertIds }),
    meta: { errorHandled: true },
    onSuccess: () => void invalidateAlertReadModels(queryClient),
  }));

  // A reconnect may deliver an alert again: one entry per alertId.
  const stream = reconnectingStream<Alert>(
    () => 'alerts',
    (signal) =>
      notifyClient.streamAlerts(
        { categories: [], severities: [], includeAcknowledged: false },
        { signal },
      ),
    (alert) => {
      if (streamed.some((e) => e.alert.alertId === alert.alertId)) return;
      streamed = [{ alert, seq }, ...streamed].slice(0, UNREAD_PAGE_SIZE);
    },
  );

  const merged = $derived(
    mergeUnread(
      unreadQuery.data?.alerts ?? [],
      streamed.map((e) => e.alert),
      readIds,
    ),
  );
  const unread = $derived(merged.length);
  const hasHighSeverity = $derived(merged.some((a) => a.severity >= 3));

  async function markRead(alert: Alert) {
    pending = true;
    markNotice = null;
    try {
      await markReadMutation.mutateAsync([alert.alertId]);
      readIds.add(alert.alertId);
    } catch {
      markNotice = 'error';
      void refreshUnread();
    }
    pending = false;
  }

  async function clearAll() {
    pending = true;
    markNotice = null;
    const result = await drainUnread({
      list: (req) => notifyClient.listAlerts(req),
      mark: (req) => notifyClient.markAlertRead(req),
      cutoff: merged[0],
    });
    for (const id of result.markedIds) readIds.add(id);
    pending = false;
    if (result.outcome !== 'done') markNotice = result.outcome;
    await invalidateAlertReadModels(queryClient);
  }

  function show() {
    open = true;
    void refreshUnread();
  }

  // The sheet closes when the page changes under it: an alert's link leads to its page.
  $effect(() => {
    void page.url.pathname;
    open = false;
  });
</script>

{#if stream.disconnected}
  <span
    data-testid="alert-stream-disconnected"
    class="text-(length:--font-size-meta) text-destructive max-md:sr-only"
  >
    Live alerts disconnected
  </span>
{/if}
<!-- The count is visible text, so it is part of the name (WCAG 2.5.3): "Alerts, 5 unread". -->
<Button
  variant="outline"
  size="icon"
  class="relative"
  title="Alerts"
  aria-haspopup="dialog"
  onclick={show}
>
  {#if stream.disconnected}<BellOff aria-hidden="true" />{:else}<Bell aria-hidden="true" />{/if}
  <span class="sr-only">
    {stream.disconnected ? 'Alerts — live alerts disconnected' : 'Alerts'}{unread > 0 ? ',' : ''}
  </span>
  {#if unread > 0}
    <span
      data-testid="alert-unread-count"
      class={[
        'absolute -top-1 -right-1 grid h-5 min-w-5 place-items-center rounded-(--radius-pill) px-1 text-(length:--font-size-meta-sm) font-semibold',
        hasHighSeverity
          ? 'bg-destructive text-destructive-foreground'
          : 'bg-primary text-primary-foreground',
      ]}
    >
      {unread > 9 ? '9+' : unread}
    </span>
    <span class="sr-only">unread</span>
  {/if}
</Button>

<Sheet.Root bind:open>
  <Sheet.Content side="right">
    <Sheet.Header>
      <Sheet.Title>Alerts</Sheet.Title>
      <Sheet.Description class="sr-only">Unread alerts, newest first.</Sheet.Description>
    </Sheet.Header>
    {#if merged.length > 0}
      <Button variant="ghost" class="self-start" disabled={pending} onclick={() => void clearAll()}>
        Clear all
      </Button>
    {/if}
    {#if unreadQuery.isError || markNotice === 'error'}
      <Notice.Root variant="destructive">
        <Notice.Description>
          {markNotice === 'error' ? 'Could not mark alerts read' : 'Could not load alerts'}
        </Notice.Description>
      </Notice.Root>
    {/if}
    {#if markNotice === 'capped'}
      <Notice.Root>
        <Notice.Description>Some alerts are still unread — Clear all again</Notice.Description>
      </Notice.Root>
    {/if}
    {#if merged.length === 0}
      <p class="py-6 text-(length:--font-size-secondary) text-muted-foreground">No alerts</p>
    {:else}
      <ul class="flex flex-col gap-2">
        {#each merged as a (a.alertId)}
          <li
            class="flex flex-col gap-1 rounded-(--radius-card-item) border bg-card p-3 text-(length:--font-size-secondary)"
          >
            <div class="flex items-center justify-between gap-2">
              <Badge class={severityTone[a.severity] ?? 'tone-info'}>
                {severityLabel[a.severity]}
              </Badge>
              <span class="text-(length:--font-size-meta) text-muted-foreground">{a.category}</span>
            </div>
            <a
              href="/accounts/notifications/{a.alertId}"
              class="flex min-h-11 items-center font-semibold wrap-anywhere hover:underline"
            >
              {a.title}
            </a>
            {#if a.body}
              <p class="text-(length:--font-size-meta) wrap-anywhere text-muted-foreground">
                {a.body}
              </p>
            {/if}
            <Button
              variant="ghost"
              class="self-start"
              disabled={pending}
              aria-label="Mark read: {a.title}"
              onclick={() => void markRead(a)}
            >
              Mark read
            </Button>
          </li>
        {/each}
      </ul>
    {/if}
  </Sheet.Content>
</Sheet.Root>
