<script lang="ts">
  import {
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { configUiIdentityClient } from '@/lib/browserClients/configUiIdentityClient';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useUsers } from '@/lib/client/useUsers';

  const BACK = '/config-ui/users';

  let { data } = $props();
  const users = useUsers();
  const email = $derived(users.data?.users.find((u) => u.userId === data.userId)?.email);

  let password = $state('');
  let error = $state<string>();

  const form = recordForm(() => ({
    validate: () => {
      error = password ? undefined : 'Enter a password';
      return !error;
    },
    back: BACK,
    invalidate: [],
    save: () =>
      configUiIdentityClient.updatePassword({ userId: data.userId, newPassword: password }),
    saved: 'Password reset',
  }));
</script>

<FormFrame documentTitle="Reset password · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader
      title={email ? `Reset password — ${email}` : 'Reset password'}
      back={{ href: BACK, label: 'Users' }}
    />
  {/snippet}
  <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      Sets a new password and signs the user out of existing sessions.
    </p>
    <Field label="New password" {error}>
      {#snippet children(control)}
        <Input
          {...control}
          name="newPassword"
          type="password"
          autocomplete="new-password"
          bind:value={password}
        />
      {/snippet}
    </Field>
    <FormActions>
      <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
        Reset
      </Button>
      <FormCancel href={BACK} />
    </FormActions>
  </form>
</FormFrame>
