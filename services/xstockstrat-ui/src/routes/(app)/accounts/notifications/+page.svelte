<script lang="ts">
  import { Alert, Badge, Button, Card, EmptyState, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { formatWhen, severityLabel, severityTone } from '@/lib/alertShared';
  import { APP_NAME } from '@/lib/app';
  import { useAlertList, useMarkAlertRead } from '@/lib/client/useAlerts';
  import NeedsJavaScript from '@/lib/components/NeedsJavaScript.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import PushToggle from './PushToggle.svelte';

  // The inbox reads and marks through the notify Connect client, and the push switch is a browser API.
  let { data } = $props();

  const list = useAlertList();
  const mark = useMarkAlertRead();
  let markError = $state('');

  const alerts = $derived(list.data?.alerts ?? []);
  const unreadCount = $derived(list.data?.unreadCount ?? 0);
  const unreadIds = $derived(alerts.filter((a) => !a.read).map((a) => a.alertId));
  const error = $derived(markError || (list.error?.message ?? ''));

  async function markRead(alertIds: string[]) {
    if (alertIds.length === 0) return;
    markError = '';
    try {
      await mark.mutateAsync(alertIds);
    } catch (e) {
      markError = (e as Error).message;
    }
  }
</script>

<svelte:head><title>Notifications · {APP_NAME}</title></svelte:head>

<NeedsJavaScript>
  <Page.Root>
    <PageHeader title="Notifications">
      {#snippet actions()}
        <Badge
          role="status"
          aria-label="Unread count"
          class={unreadCount > 0 ? 'tone-warning' : ''}
        >
          {unreadCount} unread
        </Badge>
        <Button
          variant="outline"
          disabled={unreadIds.length === 0}
          onclick={() => markRead(unreadIds)}
        >
          Mark all <span class="sr-only">notifications</span> read
        </Button>
      {/snippet}
    </PageHeader>
    <Page.Main>
      {#if list.isLoading}
        <Skeleton class="h-14 w-full" />
        <Skeleton class="h-14 w-full" />
        <Skeleton class="h-14 w-full" />
      {:else if error}
        <Alert.Root variant="destructive">
          <Alert.Title>Could not load notifications</Alert.Title>
          <Alert.Description>{error}</Alert.Description>
        </Alert.Root>
      {:else if alerts.length === 0}
        <EmptyState title="No notifications" description="Alerts you receive will appear here." />
      {:else}
        <ul class="flex flex-col gap-2" data-testid="alert-inbox-list">
          {#each alerts as a (a.alertId)}
            <li
              data-testid="alert-row"
              data-read={a.read ? 'true' : 'false'}
              class="flex flex-col gap-1 rounded-(--radius-card-item) border bg-card p-3 text-(length:--font-size-secondary)"
            >
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex flex-wrap items-center gap-2">
                  {#if !a.read}<Badge>Unread</Badge>{/if}
                  <Badge class={severityTone[a.severity] ?? 'tone-info'}>
                    {severityLabel[a.severity] ?? 'INFO'}
                  </Badge>
                  <span
                    class="text-(length:--font-size-meta) text-muted-foreground"
                    data-testid="alert-module"
                  >
                    {a.category}
                  </span>
                </div>
                <span class="text-(length:--font-size-meta) text-muted-foreground">
                  {formatWhen(a.createdAt)}
                </span>
              </div>
              <a
                href="/accounts/notifications/{a.alertId}"
                class={[
                  'flex min-h-11 items-center wrap-anywhere hover:underline',
                  !a.read && 'font-semibold',
                ]}
              >
                {a.title}
              </a>
              {#if a.body}
                <p
                  class="text-(length:--font-size-meta) wrap-anywhere text-muted-foreground"
                  data-testid="alert-body"
                >
                  {a.body}
                </p>
              {/if}
              {#if !a.read}
                <Button variant="ghost" class="self-start" onclick={() => markRead([a.alertId])}>
                  Mark <span class="sr-only">notification {a.title}</span> read
                </Button>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </Page.Main>
    <Page.Aside>
      <Card.Root>
        <Card.Header>
          <Card.Title>Push notifications</Card.Title>
          <Card.Description>
            Install xstockstrat and enable notifications to receive alerts on this device even when
            the app is closed. Notifications are per-device — enable it on each device you want
            alerts on.
          </Card.Description>
        </Card.Header>
        <Card.Content>
          <PushToggle vapidPublicKey={data.vapidPublicKey} />
        </Card.Content>
      </Card.Root>
    </Page.Aside>
  </Page.Root>
</NeedsJavaScript>
