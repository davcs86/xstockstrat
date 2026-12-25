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
  import { Role } from '@xstockstrat/proto/identity/v1/identity_pb';
  import { APP_NAME } from '@/lib/app';
  import { configUiIdentityClient } from '@/lib/browserClients/configUiIdentityClient';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { USERS_KEY } from '@/lib/client/useUsers';
  import RoleCheckboxes from '@/lib/components/config-ui/RoleCheckboxes.svelte';

  const BACK = '/config-ui/users';

  let email = $state('');
  let password = $state('');
  let roles = $state<Role[]>([Role.TRADER]);
  let errors = $state<{ email?: string; password?: string }>({});

  const form = recordForm(() => ({
    validate: () => {
      errors = {
        email: email.trim() ? undefined : 'Enter an email',
        password: password ? undefined : 'Enter a password',
      };
      return !errors.email && !errors.password;
    },
    back: BACK,
    invalidate: [USERS_KEY],
    save: () => configUiIdentityClient.createUser({ email, password, roles }),
    saved: 'User created',
  }));
</script>

<FormFrame documentTitle="Create user · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader title="Create user" back={{ href: BACK, label: 'Users' }} />
  {/snippet}
  <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      The password is set once here and is never displayed again.
    </p>
    <Field label="Email" error={errors.email}>
      {#snippet children(control)}
        <Input {...control} name="email" type="email" autocomplete="off" bind:value={email} />
      {/snippet}
    </Field>
    <Field label="Password" error={errors.password}>
      {#snippet children(control)}
        <Input
          {...control}
          name="password"
          type="password"
          autocomplete="new-password"
          bind:value={password}
        />
      {/snippet}
    </Field>
    <RoleCheckboxes bind:selected={roles} />
    <FormActions>
      <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
        Create
      </Button>
      <FormCancel href={BACK} />
    </FormActions>
  </form>
</FormFrame>
