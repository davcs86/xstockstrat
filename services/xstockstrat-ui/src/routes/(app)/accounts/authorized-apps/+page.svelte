<script lang="ts">
  import { onDestroy } from 'svelte';
  import { applyAction } from '$app/forms';
  import {
    Alert,
    AlertDialog,
    Badge,
    Button,
    Card,
    EmptyState,
    FormActions,
    Page,
    PageHeader,
    RowList,
    SENTENCES,
    loadAgain,
    postAction,
    saveFailure,
    stillAt,
    toast,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import ConnectorUrlField from '@/lib/components/ConnectorUrlField.svelte';
  import LocalTime from '@/lib/components/LocalTime.svelte';
  import RowMenu from '@/lib/components/RowMenu.svelte';
  import SsoAppsCard from './SsoAppsCard.svelte';

  // With JavaScript, Disconnect is in the row's menu and posts the action after its dialog; without it, each
  // row has a form that posts, and the answer comes back as form.
  let { data, form } = $props();

  type App = (typeof data.apps)[number];

  const CONSEQUENCE = 'It will lose access until you re-authorize it.';
  const REVOKE = '/accounts/authorized-apps?/revoke';
  const said = (name: string) => `${name} disconnected`;

  let asking = $state<App | null>(null);
  let busy = $state(false);
  let failure = $state<string>();
  let signedOut = $state(false);

  let left = false;
  onDestroy(() => (left = true));

  function ask(app: App) {
    if (busy) return;
    failure = undefined;
    asking = app;
  }

  async function disconnect() {
    if (busy || !asking) return;
    const { clientId, clientName } = asking;
    busy = true;
    failure = undefined;
    signedOut = false;
    const online = navigator.onLine;
    const here = stillAt();
    const result = await postAction<{ revoked?: string }, { message?: string }>(REVOKE, {
      clientId,
      clientName,
      confirmed: 'yes',
    });
    try {
      const failed = saveFailure(result, online);
      // Nothing is being saved here, so the sentences are those of an action.
      if (failed?.outcome === 'offline') failure = SENTENCES.offline;
      else if (failed?.outcome === 'server-error') failure = SENTENCES.serverError;
      else if (failed?.outcome === 'signed-out') failure = SENTENCES.sessionEnded;
      else if (failed) failure = `${failed.title} ${failed.sentence}`;
      else if (result.type === 'failure') failure = result.data?.message ?? 'Failed to disconnect';
      // Somebody who has left stays where they are, and a toast says what became of it.
      signedOut = failed?.offer === 'sign-in';
      const away = !(await here()) || left;
      // Without an answer the list shows what is stored.
      if (result.type === 'success' || failed?.outcome === 'no-answer') loadAgain();
      if (away) {
        if (failure) toast.failure(failure);
        else toast(said(clientName));
      } else if (result.type === 'success') {
        asking = null;
        toast(said(clientName));
      } else if (!failure) await applyAction(result);
    } finally {
      busy = false;
    }
  }

  const uid = $props.id();
  const confirmTitle = `${uid}-confirm`;
</script>

<svelte:head><title>My Authorized Apps · {APP_NAME}</title></svelte:head>

{#snippet failed(message: string | undefined, offerSignIn = false)}
  {#if message}
    <Alert.Root variant="destructive">
      <Alert.Description>{message}</Alert.Description>
      <!-- A new tab, so the page and its question stay here. -->
      {#if offerSignIn}<Button variant="outline" href="/login" target="_blank">Sign in</Button>{/if}
    </Alert.Root>
  {/if}
{/snippet}

<Page.Root>
  {#if data.sso}
    <PageHeader title="My Authorized Apps" />
    <SsoAppsCard
      issuerUrl={data.sso.issuerUrl}
      clientIds={data.sso.clientIds}
      agentUrl={data.agentUrl}
    />
  {:else}
    <PageHeader
      title="My Authorized Apps"
      description="OAuth apps (e.g. Claude.ai) you have connected to the xstockstrat MCP agent. Disconnecting an app revokes its refresh token; its existing access token expires shortly after."
    />
    {#if form?.revoked}
      <Alert.Root>
        <Alert.Description>{said(form.revoked)}</Alert.Description>
      </Alert.Root>
    {/if}
    <Page.Main>
      {#if form?.confirm}
        <Card.Root role="group" aria-labelledby={confirmTitle}>
          <Card.Header>
            <Card.Title id={confirmTitle}>Disconnect {form.confirm.clientName}?</Card.Title>
            <Card.Description>{CONSEQUENCE}</Card.Description>
          </Card.Header>
          <Card.Content class="flex flex-col gap-3.5">
            {@render failed(form.message)}
            <form method="POST" action={REVOKE}>
              <input type="hidden" name="clientId" value={form.confirm.clientId} />
              <input type="hidden" name="clientName" value={form.confirm.clientName} />
              <input type="hidden" name="confirmed" value="yes" />
              <FormActions>
                <Button type="submit" variant="destructive">Disconnect</Button>
                <Button href="/accounts/authorized-apps" variant="outline">Cancel</Button>
              </FormActions>
            </form>
          </Card.Content>
        </Card.Root>
      {/if}
      {#if data.apps.length === 0}
        <EmptyState
          title="You haven’t authorized any apps yet"
          description="Use “Connect a new app” to connect one."
        />
      {:else}
        <RowList.Root aria-label="Authorized apps">
          {#each data.apps as app (app.clientId)}
            <RowList.Row title={app.clientName}>
              {#snippet detail()}
                <span class="font-mono">{app.clientId}</span>
                <span>Authorized <LocalTime iso={app.authorizedAt} /></span>
                <span>Last refreshed <LocalTime iso={app.lastUsedAt} /></span>
              {/snippet}
              <div class="noscript:hidden">
                <RowMenu
                  label="Actions for {app.clientName}"
                  disabled={busy}
                  actions={[{ label: 'Disconnect', destructive: true, onSelect: () => ask(app) }]}
                />
              </div>
              <noscript>
                <form method="POST" action={REVOKE} class="contents">
                  <input type="hidden" name="clientId" value={app.clientId} />
                  <input type="hidden" name="clientName" value={app.clientName} />
                  <Button type="submit" variant="outline" size="sm">
                    Disconnect <span class="sr-only">{app.clientName}</span>
                  </Button>
                </form>
              </noscript>
            </RowList.Row>
          {/each}
        </RowList.Root>
      {/if}
    </Page.Main>
    <Page.Aside>
      <Card.Root>
        <Card.Header>
          <Card.Title>Connect a new app</Card.Title>
          <Card.Description>
            Add xstockstrat as a custom connector in your OAuth client. The agent handles
            authorization, discovery, and token exchange.
          </Card.Description>
        </Card.Header>
        <Card.Content class="flex flex-col gap-3.5">
          <p class="flex flex-wrap items-center gap-2 text-(length:--font-size-secondary)">
            <span class="text-muted-foreground">Agent status:</span>
            <Badge>{data.reachable ? 'Reachable' : 'Unreachable'}</Badge>
          </p>
          <ConnectorUrlField agentUrl={data.agentUrl} />
          <ol
            class="flex list-decimal flex-col gap-1 pl-5 text-(length:--font-size-secondary) text-muted-foreground"
          >
            <li>Open Claude.ai → Settings → Connectors → Add custom connector.</li>
            <li>Paste the MCP connector URL above.</li>
            <li>
              Sign in if asked, then choose Allow; the app will then appear in your authorized list.
            </li>
          </ol>
        </Card.Content>
      </Card.Root>
    </Page.Aside>
  {/if}
</Page.Root>

<AlertDialog.Root
  open={asking !== null}
  onOpenChange={(open) => {
    if (!open) asking = null;
  }}
>
  {#if asking}
    <AlertDialog.Content>
      <AlertDialog.Header>
        <AlertDialog.Title>Disconnect {asking.clientName}?</AlertDialog.Title>
        <AlertDialog.Description>{CONSEQUENCE}</AlertDialog.Description>
      </AlertDialog.Header>
      {@render failed(failure, signedOut)}
      <AlertDialog.Footer>
        <Button variant="destructive" aria-busy={busy} aria-disabled={busy} onclick={disconnect}>
          Disconnect
        </Button>
        <AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
      </AlertDialog.Footer>
    </AlertDialog.Content>
  {/if}
</AlertDialog.Root>
