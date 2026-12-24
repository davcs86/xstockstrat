<script lang="ts">
  import { Alert, Badge, Button, Input, Sheet } from '@hom3lab/tenant-kit-ui';
  import Send from '@lucide/svelte/icons/send';
  import X from '@lucide/svelte/icons/x';
  import { ledgerClient } from '@/lib/browserClients/ledgerClient';
  import { useOpportunities } from '@/lib/client/useOpportunities';
  import {
    COPILOT_EVENT_TYPE,
    COPILOT_MCP_TOOL_COUNT,
    COPILOT_STREAM_PREFIX,
    buildConcentrationFlag,
    buildQueueSummary,
  } from '@/lib/copilot';

  // Copilot (beta): two templated reads of the queue, no model behind them, and a note thread kept on the ledger.
  // The BFF rewrites any copilot-prefixed stream key to the person's own thread; the browser never has the user id.
  const CLIENT_STREAM_KEY = `${COPILOT_STREAM_PREFIX}me`;
  const WIDE = '(min-width: 768px)';

  let { open = $bindable(false) }: { open?: boolean } = $props();

  // The queue page's own first page, by the same key: one ListOpportunities read for both.
  const opportunities = useOpportunities();
  const queue = $derived(
    opportunities.data?.pages.flatMap((p) =>
      p.opportunities.map((o) => ({
        symbol: o.symbol,
        action: o.action,
        conviction: o.conviction,
      })),
    ) ?? null,
  );
  const summary = $derived(queue === null ? 'Reading the queue…' : buildQueueSummary(queue));
  const flag = $derived(queue === null ? null : buildConcentrationFlag(queue));

  let thread = $state<{ text: string; sequence: number }[]>([]);
  let draft = $state('');
  let sending = $state(false);
  let wide = $state(false);

  async function loadThread() {
    try {
      const resp = await ledgerClient.queryEvents({
        streamKey: CLIENT_STREAM_KEY,
        eventType: COPILOT_EVENT_TYPE,
      });
      thread = resp.events
        .map((e) => ({
          text: String((e.payload as Record<string, unknown> | undefined)?.text ?? ''),
          sequence: Number(e.sequence),
        }))
        .filter((m) => m.text)
        .sort((a, b) => a.sequence - b.sequence);
    } catch {
      // Not fatal: the rail still shows the reads of the queue.
    }
  }

  async function send(event: SubmitEvent) {
    event.preventDefault();
    const text = draft.trim();
    if (!text || sending) return;
    sending = true;
    try {
      await ledgerClient.appendEvent({
        eventType: COPILOT_EVENT_TYPE,
        streamKey: CLIENT_STREAM_KEY,
        payload: { role: 'user', text },
      });
      draft = '';
      await loadThread();
    } catch {
      // Not fatal: the draft stays, to send again.
    } finally {
      sending = false;
    }
  }

  $effect(() => {
    if (open) void loadThread();
  });

  $effect(() => {
    const media = matchMedia(WIDE);
    const read = () => (wide = media.matches);
    read();
    media.addEventListener('change', read);
    return () => media.removeEventListener('change', read);
  });
</script>

{#snippet body()}
  <section class="rounded-(--radius-card-item) border bg-background p-3">
    <h3 class="mb-1 text-(length:--font-size-meta) font-semibold text-muted-foreground">
      Read of the queue
    </h3>
    <p class="text-(length:--font-size-secondary)" data-testid="copilot-queue-summary">{summary}</p>
  </section>
  {#if flag}
    <Alert.Root data-testid="copilot-concentration">
      <Alert.Title>{flag.level === 'watch' ? 'Concentration: watch' : 'Concentration'}</Alert.Title>
      <Alert.Description>{flag.text}</Alert.Description>
    </Alert.Root>
  {/if}
  <section>
    <h3 class="mb-1.5 text-(length:--font-size-meta) font-semibold text-muted-foreground">
      Asked earlier
    </h3>
    {#if thread.length === 0}
      <p class="text-(length:--font-size-meta) text-muted-foreground">
        No notes yet. Jot a thought below — it's saved to your append-only thread.
      </p>
    {:else}
      <ul class="flex flex-col gap-1.5">
        {#each thread as message (message.sequence)}
          <li
            class="rounded-(--radius-compact) bg-muted px-2.5 py-1.5 text-(length:--font-size-secondary) wrap-anywhere"
            data-testid="copilot-message"
          >
            {message.text}
          </li>
        {/each}
      </ul>
    {/if}
  </section>
  <form class="mt-auto flex items-center gap-2" onsubmit={send}>
    <Input bind:value={draft} placeholder="Jot a note…" aria-label="Copilot note" />
    <Button type="submit" size="icon" disabled={sending} aria-label="Save note" title="Save note">
      <Send aria-hidden="true" />
    </Button>
  </form>
  <p class="text-(length:--font-size-meta-sm) text-muted-foreground" data-testid="copilot-footer">
    MCP · {COPILOT_MCP_TOOL_COUNT} tools · read-only unless you confirm
  </p>
{/snippet}

{#if wide}
  {#if open}
    <!-- Under the header row (16 px of the page's padding and its 48 px): the toggle stays in reach. -->
    <aside
      aria-label="Copilot"
      data-testid="copilot-rail"
      class="fixed top-16 right-0 bottom-0 z-40 flex w-78 flex-col gap-3.5 overflow-y-auto rounded-tl-(--radius-card-section) border-t border-l bg-card px-4 pt-4 pb-5 text-card-foreground"
    >
      <div class="flex items-center justify-between gap-2">
        <h2 class="flex items-center gap-2 text-(length:--font-size-section) font-semibold">
          Copilot <Badge>Beta</Badge>
        </h2>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Close copilot"
          title="Close copilot"
          onclick={() => (open = false)}
        >
          <X aria-hidden="true" />
        </Button>
      </div>
      {@render body()}
    </aside>
  {/if}
{:else}
  <Sheet.Root bind:open>
    <Sheet.Content side="right" closeLabel="Close copilot" data-testid="copilot-rail">
      <Sheet.Header>
        <Sheet.Title>Copilot <Badge>Beta</Badge></Sheet.Title>
        <Sheet.Description class="sr-only">A read of the queue, and your notes.</Sheet.Description>
      </Sheet.Header>
      {@render body()}
    </Sheet.Content>
  </Sheet.Root>
{/if}
