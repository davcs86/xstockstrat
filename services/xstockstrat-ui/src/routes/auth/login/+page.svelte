<script lang="ts">
  import { applyAction, deserialize } from '$app/forms';
  import { page } from '$app/state';
  import { Checkbox, LoginScreen, SENTENCES } from '@hom3lab/tenant-kit-ui';
  import { APP_TITLE } from '@/lib/app';

  // With JavaScript the callback posts the action; without it the forms post and the answer comes back as form.
  let { data, form } = $props();
  let busy = $state(false);
  let error = $state<string>();
  // Any answer but a wrong password leaves the password as typed.
  let keepPassword = $state(false);
  // The screen reports only the email and the password, so the page holds this choice itself.
  let remember = $state(false);
  const query = $derived(page.url.search);

  async function signIn(credentials: { username: string; password: string }) {
    busy = true;
    error = undefined;
    keepPassword = true;
    try {
      const body = new FormData();
      body.set('username', credentials.username);
      body.set('password', credentials.password);
      if (remember) body.set('remember', 'on');
      const res = await fetch(`/auth/login${query}`, {
        method: 'POST',
        body,
        headers: { 'x-sveltekit-action': 'true' },
      });
      const result = deserialize<Record<string, never>, { message?: string }>(await res.text());
      if (result.type === 'failure') {
        keepPassword = result.status !== 401;
        error = result.data?.message ?? 'Sign-in failed';
      } else if (result.type === 'error') error = SENTENCES.serverError;
      else await applyAction(result);
    } catch {
      error = navigator.onLine ? SENTENCES.serverError : SENTENCES.offline;
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>Sign in · {APP_TITLE}</title></svelte:head>

<LoginScreen
  appName={APP_TITLE}
  usernameLabel="Email"
  {busy}
  error={error ?? form?.message ?? data.message}
  fieldErrors={form?.errors}
  username={form?.username}
  {keepPassword}
  passwordAvailable={data.offer.password}
  ssoAvailable={data.offer.sso}
  onSubmit={signIn}
  ssoAction="/api/auth/sso/start"
>
  {#snippet options()}
    <Checkbox name="remember" bind:checked={remember}>Remember me</Checkbox>
  {/snippet}
  {#snippet ssoOptions()}
    <!-- A native post: /api/auth/sso/start checks the Origin header (D-54). -->
    <input type="hidden" name="redirect" value={data.redirect} />
    <Checkbox name="remember" value="1">Keep me signed in for 14 days (SSO)</Checkbox>
  {/snippet}
</LoginScreen>
