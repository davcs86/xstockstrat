<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import {
    Alert,
    Badge,
    Card,
    NativeSelect,
    Page,
    PageHeader,
    Toggle,
    openDrawer,
    toggleVariants,
  } from '@hom3lab/tenant-kit-ui';
  import Check from '@lucide/svelte/icons/check';
  import type { ConfigKeyMeta } from '@xstockstrat/proto/config/v1/config_pb';
  import { APP_NAME } from '@/lib/app';
  import { byText } from '@/lib/byText';
  import { useConfigEditGate } from '@/lib/client/useConfigEditGate';
  import { useConfigKeys } from '@/lib/client/useConfigKeys';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import RowMenu from '@/lib/components/RowMenu.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { configFqn } from '@/lib/configFqn';
  import { KNOWN_NAMESPACES, configUiHref } from '@/lib/configNamespaces';
  import { errMessage } from '@/lib/errMessage';
  import { timestampToDate } from '@/lib/protoTime';

  // The header (environment, scope, namespace) and the keys of `/config-ui` and `/config-ui/[namespace]`.
  let {
    namespace,
    basePath,
    env,
    user,
    selfUserId,
    nativeEnv,
  }: {
    namespace: string;
    /** The route the header controls navigate within: `/config-ui` or `/config-ui/<namespace>`. */
    basePath: string;
    env: string;
    /** The scope, already clamped by the server to the caller's own id. */
    user: string;
    selfUserId: string;
    nativeEnv: string;
  } = $props();

  const ENVIRONMENTS = ['staging', 'production'];
  const isNativeEnv = $derived(env === nativeEnv);
  const onSelf = $derived(selfUserId !== '' && user === selfUserId);
  const namespaces = $derived(
    KNOWN_NAMESPACES.includes(namespace) ? KNOWN_NAMESPACES : [...KNOWN_NAMESPACES, namespace],
  );

  // The scope toggles and the select act by script: until it runs they are disabled, so no choice is lost.
  let ready = $state(false);
  onMount(() => {
    ready = true;
  });

  const edit = useConfigEditGate();
  const query = useConfigKeys(() => ({ namespace, env, user }));
  const keys = $derived(query.data?.keys ?? []);

  const columns: Column<ConfigKeyMeta>[] = [
    { key: 'key', header: 'Key', sort: byText((k) => k.key) },
    { key: 'value', header: 'Value' },
    { key: 'updated', header: 'Updated' },
    { key: 'actions', header: 'Actions' },
  ];

  const editHref = (key: string) =>
    configUiHref(`/config-ui/${namespace}/${encodeURIComponent(key)}/edit`, env, user);
</script>

<svelte:head><title>Configuration · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader title="Configuration" />
  <Page.Grid>
    <Card.Root class="col-span-full">
      <Card.Header><Card.Title level={2}>View</Card.Title></Card.Header>
      <Card.Content class="flex flex-wrap items-center gap-x-6 gap-y-3">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-(length:--font-size-meta-sm) font-semibold text-muted-foreground">
            ENV:
          </span>
          {#each ENVIRONMENTS as choice (choice)}
            {#if choice === nativeEnv}
              <a
                href={configUiHref(basePath, choice, user)}
                class={toggleVariants({ pressed: env === choice })}
                aria-current={env === choice ? 'true' : undefined}
              >
                {#if env === choice}<Check aria-hidden="true" class="size-3.5" />{/if}
                {choice}
              </a>
            {:else}
              <Badge
                title="This deployment’s native environment is {nativeEnv}; SetConfig requests scoped to a different environment are rejected."
              >
                {choice}
              </Badge>
            {/if}
          {/each}
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-(length:--font-size-meta-sm) font-semibold text-muted-foreground">
            SCOPE:
          </span>
          <Toggle
            disabled={!ready}
            bind:pressed={() => !user, () => void goto(configUiHref(basePath, env, ''))}
          >
            global
          </Toggle>
          {#if selfUserId}
            <Toggle
              disabled={!ready}
              title="Your own per-user overrides for this environment"
              bind:pressed={() => onSelf, () => void goto(configUiHref(basePath, env, selfUserId))}
            >
              my overrides
            </Toggle>
          {/if}
        </div>
        <NativeSelect
          aria-label="Namespace"
          disabled={!ready}
          value={namespace}
          onchange={(event) =>
            void goto(configUiHref(`/config-ui/${event.currentTarget.value}`, env, user))}
        >
          {#each namespaces as choice (choice)}
            <option value={choice}>{choice}</option>
          {/each}
        </NativeSelect>
      </Card.Content>
    </Card.Root>

    <Card.Root class="col-span-full">
      <Card.Header>
        <Card.Title level={2}>Keys</Card.Title>
        <div class="flex flex-wrap items-center gap-2">
          <Breadcrumb label="Namespace path" items={[{ label: 'Config' }, { label: namespace }]} />
          <Badge>{env}</Badge>
          <Badge>{user ? `user:${user}` : 'global'}</Badge>
        </div>
      </Card.Header>
      <Card.Content class="flex flex-col gap-3">
        {#if !isNativeEnv}
          <Alert.Root>
            <Alert.Description>
              This deployment’s native environment is <span class="font-mono">{nativeEnv}</span>.
              Viewing <span class="font-mono">{env}</span> config is read-only here — edits are rejected
              by the backend.
            </Alert.Description>
          </Alert.Root>
        {/if}
        {#if user && edit.gate === 'edit' && isNativeEnv}
          <Alert.Root>
            <Alert.Description>
              Editing <span class="font-semibold">your own</span> per-user overrides for
              <span class="font-mono">{env}</span>. Per-user config is self-service — you can only
              edit your own account’s overrides, never another user’s. These layer over the global
              value; switch to the <span class="font-semibold">global</span> scope to change the shared
              value.
            </Alert.Description>
          </Alert.Root>
        {/if}
        {#if edit.gate === 'readonly'}
          <Alert.Root>
            <Alert.Description>Admin only: read-only view</Alert.Description>
          </Alert.Root>
        {/if}
        {#if query.isError}
          <Alert.Root variant="destructive">
            <Alert.Description>Error: {errMessage(query.error)}</Alert.Description>
          </Alert.Root>
        {:else if query.isPending}
          <Skeleton class="h-40 w-full" />
        {:else}
          <DataTable
            label="Config keys"
            {columns}
            rows={keys}
            key={(k) => k.key}
            empty="No config keys found for this namespace"
          >
            {#snippet cell(k, column)}
              {#if column.key === 'key'}
                <span class="font-mono">{configFqn(namespace, k.key)}</span>
                {#if k.description}
                  <p
                    title={k.description}
                    class="line-clamp-2 max-w-70 text-(length:--font-size-meta-sm) text-muted-foreground"
                  >
                    {k.description}
                  </p>
                {/if}
              {:else if column.key === 'value'}
                {#if k.isSecret}
                  <span class="text-muted-foreground italic">[secret]</span>
                {:else}
                  <span class="font-mono">{k.currentValue || '—'}</span>
                {/if}
              {:else if column.key === 'updated'}
                {@const updated = timestampToDate(k.updatedAt)}
                {#if updated}
                  <span title={updated.toISOString()}>{updated.toLocaleString()}</span>
                {:else}
                  —
                {/if}
              {:else if edit.gate !== 'readonly'}
                {@const fqn = configFqn(namespace, k.key)}
                <RowMenu
                  label="Actions for {fqn}"
                  testId="actions-{k.key}"
                  disabled={edit.gate === 'loading'}
                  actions={[
                    {
                      label: 'Edit',
                      onSelect: (from) => void openDrawer(editHref(k.key), `Edit ${fqn}`, { from }),
                    },
                  ]}
                />
              {/if}
            {/snippet}
          </DataTable>
        {/if}
      </Card.Content>
    </Card.Root>
  </Page.Grid>
</Page.Root>
