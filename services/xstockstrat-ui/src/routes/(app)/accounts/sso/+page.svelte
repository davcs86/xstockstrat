<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import {
    Alert,
    Button,
    Card,
    Field,
    FormActions,
    FormSheet,
    Input,
    Page,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { apiFetch } from '@/lib/authRedirect';
  import NeedsJavaScript from '@/lib/components/NeedsJavaScript.svelte';
  import { LINK_ERROR_CODES, LINK_ERROR_MESSAGES, type LinkErrorCode } from '@/lib/ssoErrorCodes';

  type SsoStatus = {
    mode: 'local' | 'both' | 'oidc' | 'error';
    linked: boolean;
    canLink: boolean;
    pending: { linkId: string; label: string; accountEmail: string } | null;
  };

  // This page calls /accounts/api/sso* from the browser: the pending-link cookie is scoped to that path.
  const isLinkError = (code: unknown): code is LinkErrorCode =>
    typeof code === 'string' && (LINK_ERROR_CODES as readonly string[]).includes(code);
  const linkErrorMessage = (code: unknown) =>
    LINK_ERROR_MESSAGES[isLinkError(code) ? code : 'failed'];

  let status = $state<SsoStatus | null>(null);
  let loading = $state(true);
  let loadError = $state(false);
  const errorParam = page.url.searchParams.get('error');
  let notice = $state<string | null>(isLinkError(errorParam) ? linkErrorMessage(errorParam) : null);
  let starting = $state(false);
  let password = $state('');
  let confirming = $state(false);
  let confirmError = $state<string>();
  let dismissed = $state(false);
  let hydrated = $state(false);

  async function load() {
    loading = true;
    loadError = false;
    try {
      const res = await apiFetch('/accounts/api/sso');
      if (!res.ok) throw new Error(String(res.status));
      status = await res.json();
    } catch {
      loadError = true;
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    hydrated = true;
    void load();
  });

  async function startLink() {
    if (starting) return;
    starting = true;
    notice = null;
    try {
      const res = await apiFetch('/accounts/api/sso/link', { method: 'POST' });
      const data = await res.json().catch(() => ({}));
      if (res.ok && typeof data.url === 'string') {
        window.location.assign(data.url);
        return;
      }
      notice = linkErrorMessage(data.error);
    } catch {
      notice = LINK_ERROR_MESSAGES.failed;
    }
    starting = false;
  }

  async function confirmLink(event: SubmitEvent) {
    event.preventDefault();
    if (confirming || !status?.pending) return;
    confirming = true;
    confirmError = undefined;
    try {
      // manual: an expired session answers a redirect, which means "go to sign-in" (D-124).
      const res = await apiFetch('/accounts/api/sso/confirm', {
        method: 'POST',
        redirect: 'manual',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ linkId: status.pending.linkId, password }),
      });
      if (res.type === 'opaqueredirect') {
        window.location.assign('/auth/login');
        return;
      }
      if (res.ok) {
        password = '';
        await load();
      } else {
        const data = await res.json().catch(() => ({}));
        if (data.error === 'invalid_credentials') confirmError = linkErrorMessage(data.error);
        else {
          notice = linkErrorMessage(data.error);
          await load();
        }
      }
    } catch {
      confirmError = LINK_ERROR_MESSAGES.failed;
    } finally {
      confirming = false;
    }
  }

  const unavailable = $derived(loadError || status?.mode === 'error');
  const pending = $derived(status?.pending ?? null);
</script>

<svelte:head><title>Single sign-on · {APP_NAME}</title></svelte:head>

<NeedsJavaScript>
  <Page.Root>
    <PageHeader
      title="Single sign-on"
      description="Link your xstockstrat account to your single sign-on account to sign in with SSO."
    />
    {#if notice}
      <Alert.Root variant="destructive">
        <Alert.Description>{notice}</Alert.Description>
      </Alert.Root>
    {/if}
    <Page.Main>
      {#if loading && !status}
        <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading…</p>
      {:else if unavailable}
        <Alert.Root variant="destructive">
          <Alert.Description>
            Single sign-on status is unavailable. Try again later.
          </Alert.Description>
        </Alert.Root>
      {:else if status}
        <Card.Root>
          <Card.Content class="flex flex-col gap-3.5">
            <p data-testid="sso-link-status">
              {status.linked
                ? 'Your account is linked to a single sign-on account.'
                : 'Your account is not linked to a single sign-on account.'}
            </p>
            {#if status.canLink}
              <Button
                class="self-start"
                aria-busy={starting}
                aria-disabled={starting}
                onclick={startLink}
              >
                Link SSO
              </Button>
            {/if}
          </Card.Content>
        </Card.Root>
      {/if}
    </Page.Main>
  </Page.Root>
</NeedsJavaScript>

<FormSheet
  title="Confirm link"
  open={pending !== null && !dismissed}
  onClose={() => (dismissed = true)}
>
  {#if pending}
    <!-- POST, and no submit before the page's script runs: the password can never leave in an address. -->
    <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={confirmLink}>
      <p>You are linking {pending.label} to {pending.accountEmail}.</p>
      <Field label="Your xstockstrat password" id="ssoLinkPassword" error={confirmError}>
        {#snippet children(control)}
          <Input
            {...control}
            name="password"
            type="password"
            autocomplete="current-password"
            bind:value={password}
          />
        {/snippet}
      </Field>
      <FormActions>
        <Button
          type="submit"
          size="lg"
          disabled={!hydrated}
          aria-busy={confirming}
          aria-disabled={confirming}
        >
          Confirm link
        </Button>
        <Button variant="outline" size="lg" onclick={() => (dismissed = true)}>Cancel</Button>
      </FormActions>
    </form>
  {/if}
</FormSheet>
