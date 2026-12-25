<script lang="ts">
  import {
    Alert,
    Button,
    FormActions,
    FormCancel,
    FormFrame,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { Role } from '@xstockstrat/proto/identity/v1/identity_pb';
  import { APP_NAME } from '@/lib/app';
  import { configUiIdentityClient } from '@/lib/browserClients/configUiIdentityClient';
  import { lateSheetForm } from '@/lib/client/lateSheetForm';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useCurrentUserId } from '@/lib/client/useLiveStrategies';
  import { USERS_KEY, useUsers } from '@/lib/client/useUsers';
  import RoleCheckboxes from '@/lib/components/config-ui/RoleCheckboxes.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';

  const BACK = '/config-ui/users';

  let { data } = $props();
  const users = useUsers();
  const me = useCurrentUserId();
  const user = $derived(users.data?.users.find((u) => u.userId === data.userId));
  // An admin cannot remove their own admin role.
  const ownAdmin = $derived(
    user !== undefined && user.userId === me.data && user.roles.includes(Role.ADMIN),
  );

  let roles = $state<Role[]>([]);
  // Set once, from a list that is not being read again: a later read never undoes a tick.
  let seeded = $state(false);
  $effect(() => {
    if (seeded || users.isFetching || !user) return;
    roles = [...user.roles];
    seeded = true;
  });

  const focusFirst = lateSheetForm();
  const form = recordForm(() => ({
    back: BACK,
    invalidate: [USERS_KEY],
    save: () => configUiIdentityClient.setUserRoles({ userId: data.userId, roles }),
    saved: 'Roles updated',
  }));
</script>

<FormFrame documentTitle="Edit roles · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader
      title={user ? `Edit roles — ${user.email}` : 'Edit roles'}
      back={{ href: BACK, label: 'Users' }}
    />
  {/snippet}
  {#if seeded}
    <form
      method="POST"
      novalidate
      class="flex flex-col gap-3.5"
      onsubmit={form.submit}
      use:focusFirst
    >
      {#if ownAdmin}
        <p class="text-(length:--font-size-secondary) text-muted-foreground">
          You cannot remove your own admin role.
        </p>
      {/if}
      <RoleCheckboxes bind:selected={roles} locked={ownAdmin ? [Role.ADMIN] : []} />
      <FormActions>
        <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
          Save
        </Button>
        <FormCancel href={BACK} />
      </FormActions>
    </form>
  {:else if users.isError}
    <Alert.Root variant="destructive">
      <Alert.Description>Users unavailable</Alert.Description>
    </Alert.Root>
  {:else if users.isFetching || users.isPending}
    <Skeleton class="h-40 w-full" />
  {:else}
    <Alert.Root variant="destructive">
      <Alert.Description>User not found</Alert.Description>
    </Alert.Root>
  {/if}
</FormFrame>
