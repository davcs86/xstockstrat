<script lang="ts">
  import { ConnectError } from '@connectrpc/connect';
  import {
    Alert,
    Badge,
    Button,
    Card,
    EmptyState,
    Page,
    PageHeader,
    openDrawer,
  } from '@hom3lab/tenant-kit-ui';
  import { createMutation, useQueryClient } from '@tanstack/svelte-query';
  import type { User } from '@xstockstrat/proto/identity/v1/identity_pb';
  import { APP_NAME } from '@/lib/app';
  import { byText } from '@/lib/byText';
  import { configUiIdentityClient } from '@/lib/browserClients/configUiIdentityClient';
  import { USERS_KEY, useUsers } from '@/lib/client/useUsers';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import RowMenu from '@/lib/components/RowMenu.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { timestampToDate } from '@/lib/protoTime';
  import { rolesLabel } from '@/lib/roleLabels';

  const NEW_USER = '/config-ui/users/new';

  const queryClient = useQueryClient();
  const query = useUsers();
  const users = $derived(query.data?.users ?? []);
  let actionError = $state<string | null>(null);

  const setActive = createMutation(() => ({
    mutationFn: (vars: { userId: string; active: boolean }) =>
      configUiIdentityClient.setUserActive(vars),
    onSuccess: () => {
      actionError = null;
      void queryClient.invalidateQueries({ queryKey: USERS_KEY });
    },
    onError: (error: unknown) =>
      (actionError = error instanceof ConnectError ? error.rawMessage : 'Action failed'),
    meta: { errorHandled: true },
  }));

  const columns: Column<User>[] = [
    { key: 'email', header: 'Email', sort: byText((u) => u.email) },
    { key: 'roles', header: 'Roles', value: (u) => rolesLabel(u.roles) },
    { key: 'status', header: 'Status' },
    {
      key: 'created',
      header: 'Created',
      value: (u) => timestampToDate(u.createdAt)?.toLocaleDateString() ?? '—',
    },
    { key: 'actions', header: 'Actions' },
  ];
</script>

<svelte:head><title>Users · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader
    title="Users"
    description="Create users, reset passwords, and manage roles and access."
  >
    {#snippet actions()}
      <Button href={NEW_USER} data-drawer="Create user">Create user</Button>
    {/snippet}
  </PageHeader>
  <Page.Grid>
    <Card.Root class="col-span-full">
      <Card.Header><Card.Title level={2}>Users</Card.Title></Card.Header>
      <Card.Content class="flex flex-col gap-3">
        {#if actionError}
          <Alert.Root variant="destructive">
            <Alert.Description>{actionError}</Alert.Description>
          </Alert.Root>
        {/if}
        {#if query.isError}
          <Alert.Root variant="destructive">
            <Alert.Description>Users unavailable</Alert.Description>
          </Alert.Root>
        {:else if query.isPending}
          <Skeleton class="h-40 w-full" />
        {:else if users.length === 0}
          <EmptyState title="No users" description="Create the first user to get started.">
            <Button href={NEW_USER} data-drawer="Create user" variant="outline">Create user</Button>
          </EmptyState>
        {:else}
          <DataTable label="Users" {columns} rows={users} key={(u) => u.userId}>
            {#snippet cell(user, column)}
              {#if column.key === 'email'}
                <span class="font-semibold">{user.email}</span>
              {:else if column.key === 'status'}
                {#if user.isActive}
                  <Badge>Active</Badge>
                {:else}
                  <Badge class="tone-warning">Inactive</Badge>
                {/if}
              {:else if column.key === 'actions'}
                <RowMenu
                  label="Actions for {user.email}"
                  actions={[
                    {
                      label: 'Reset password',
                      onSelect: (from) =>
                        void openDrawer(
                          `/config-ui/users/${encodeURIComponent(user.userId)}/password`,
                          `Reset password — ${user.email}`,
                          { from },
                        ),
                    },
                    {
                      label: 'Edit roles',
                      onSelect: (from) =>
                        void openDrawer(
                          `/config-ui/users/${encodeURIComponent(user.userId)}/roles`,
                          `Edit roles — ${user.email}`,
                          { from },
                        ),
                    },
                    {
                      label: user.isActive ? 'Deactivate' : 'Reactivate',
                      onSelect: () =>
                        setActive.mutate({ userId: user.userId, active: !user.isActive }),
                    },
                  ]}
                />
              {:else}
                {column.value?.(user)}
              {/if}
            {/snippet}
          </DataTable>
        {/if}
      </Card.Content>
    </Card.Root>
  </Page.Grid>
</Page.Root>
