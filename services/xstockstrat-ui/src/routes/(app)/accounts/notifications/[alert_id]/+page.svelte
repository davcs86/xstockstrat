<script lang="ts">
  import { page } from '$app/state';
  import { Code, ConnectError } from '@connectrpc/connect';
  import {
    Alert as Notice,
    Badge,
    Card,
    EmptyState,
    Page,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import type { Alert } from '@xstockstrat/proto/notify/v1/notify_pb';
  import { contextEntries, formatWhen, severityLabel, severityTone } from '@/lib/alertShared';
  import { APP_NAME } from '@/lib/app';
  import { notifyClient } from '@/lib/browserClients/notifyClient';
  import { useMarkAlertRead } from '@/lib/client/useAlerts';
  import NeedsJavaScript from '@/lib/components/NeedsJavaScript.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';

  type Status = 'loading' | 'ready' | 'not-found' | 'error';

  let alert = $state.raw<Alert | null>(null);
  let status = $state<Status>('loading');
  let errorText = $state('');
  let markedRead = $state(false);
  const mark = useMarkAlertRead();

  // Opening an alert marks it read from the browser, after it has loaded: never in a load, which a hover preloads.
  $effect(() => {
    const alertId = page.params.alert_id;
    if (!alertId) return;
    let active = true;
    status = 'loading';
    markedRead = false;
    notifyClient
      .getAlert({ alertId })
      .then((found) => {
        if (!active) return;
        alert = found;
        status = 'ready';
        // The id the server returned, never the address's; a failure leaves the page as it is.
        mark.mutate([found.alertId], {
          onSuccess: () => {
            if (active) markedRead = true;
          },
        });
      })
      .catch((e: unknown) => {
        if (!active) return;
        if (ConnectError.from(e).code === Code.NotFound) status = 'not-found';
        else {
          errorText = (e as Error).message;
          status = 'error';
        }
      });
    return () => {
      active = false;
    };
  });

  const entries = $derived(contextEntries(alert?.context));
</script>

<svelte:head><title>Notification · {APP_NAME}</title></svelte:head>

<NeedsJavaScript>
  <Page.Root data-testid="alert-detail">
    <PageHeader
      title={status === 'ready' && alert ? alert.title : 'Notification'}
      back={{ href: '/accounts/notifications', label: 'Notifications' }}
    />
    {#if status === 'ready' && alert}
      <Page.Main>
        <div class="flex flex-wrap items-center gap-2">
          <Badge class={severityTone[alert.severity] ?? 'tone-info'}>
            {severityLabel[alert.severity] ?? 'INFO'}
          </Badge>
          <span class="text-(length:--font-size-meta) text-muted-foreground">{alert.category}</span>
        </div>
        <p class="wrap-anywhere whitespace-pre-wrap">{alert.body}</p>
        <Card.Root>
          <Card.Content>
            <dl
              class="grid grid-cols-[minmax(0,max-content)_minmax(0,1fr)] gap-x-4 gap-y-2 text-(length:--font-size-secondary) wrap-anywhere"
            >
              <dt class="text-muted-foreground">Source service</dt>
              <dd>{alert.sourceService}</dd>
              <dt class="text-muted-foreground">Created</dt>
              <dd>{formatWhen(alert.createdAt)}</dd>
              <dt class="text-muted-foreground">Status</dt>
              <dd data-testid="alert-read-state">{alert.read || markedRead ? 'Read' : 'Unread'}</dd>
              <dt class="text-muted-foreground">Correlation ID</dt>
              <dd>{alert.correlationId || '—'}</dd>
            </dl>
          </Card.Content>
        </Card.Root>
      </Page.Main>
      <Page.Aside>
        <Card.Root>
          <Card.Header><Card.Title>Context</Card.Title></Card.Header>
          <Card.Content>
            {#if entries.length === 0}
              <p class="text-(length:--font-size-secondary) text-muted-foreground">
                No context fields
              </p>
            {:else}
              <dl class="flex flex-col gap-2 text-(length:--font-size-secondary)">
                {#each entries as { key, value } (key)}
                  <div data-testid="alert-context-row">
                    <dt class="text-muted-foreground">{key}</dt>
                    <dd class="wrap-anywhere">{value}</dd>
                  </div>
                {/each}
              </dl>
            {/if}
          </Card.Content>
        </Card.Root>
      </Page.Aside>
    {:else if status === 'not-found'}
      <EmptyState
        title="Alert not found"
        description="This alert does not exist or is not visible to you."
      />
    {:else if status === 'error'}
      <Notice.Root variant="destructive">
        <Notice.Title>Could not load alert</Notice.Title>
        <Notice.Description>{errorText}</Notice.Description>
      </Notice.Root>
    {:else}
      <Skeleton class="h-6 w-1/3" />
      <Skeleton class="h-14 w-full" />
      <Skeleton class="h-14 w-full" />
    {/if}
  </Page.Root>
</NeedsJavaScript>
