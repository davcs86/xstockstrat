<script lang="ts">
  import {
    Alert,
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { lateSheetForm } from '@/lib/client/lateSheetForm';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useConfigEditGate } from '@/lib/client/useConfigEditGate';
  import { envToProto, useConfigKeys } from '@/lib/client/useConfigKeys';
  import { useSetConfig } from '@/lib/client/useSetConfig';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { configValueProblems, scalarBounds, scopeLabel } from '@/lib/configEdit';
  import { configFqn } from '@/lib/configFqn';
  import { configUiHref } from '@/lib/configNamespaces';

  // Writes one config value in the scope its address names; the server has clamped `user` to the caller.
  let { data } = $props();
  const scope = $derived({ namespace: data.namespace, env: data.env, user: data.user });
  const fqn = $derived(configFqn(data.namespace, data.key));
  const back = $derived(configUiHref(`/config-ui/${data.namespace}`, data.env, data.user));
  const isNativeEnv = $derived(data.env === data.nativeEnv);

  const edit = useConfigEditGate();
  const query = useConfigKeys(() => scope);
  const meta = $derived(query.data?.keys.find((k) => k.key === data.key));
  const bounds = $derived(scalarBounds(meta));
  const setConfig = useSetConfig(() => scope);

  let value = $state('');
  let reason = $state('');
  let errors = $state<{ value?: string; reason?: string }>({});
  // Set once, from a list that is not being read again: a later read never undoes what was typed. A
  // secret's field starts empty, never with its redacted placeholder.
  let seeded = $state(false);
  $effect(() => {
    if (seeded || query.isFetching || !meta) return;
    if (!meta.isSecret) value = meta.currentValue;
    seeded = true;
  });

  const focusFirst = lateSheetForm();
  const form = recordForm(() => ({
    validate: () => {
      if (!meta) return false;
      errors = configValueProblems(meta, { ...scope, value, reason });
      return !errors.value && !errors.reason;
    },
    back,
    invalidate: [['config-keys', scope.namespace, scope.env, scope.user]],
    // The row's own registered environment when ListKeys reported one, else the viewed one.
    save: () =>
      setConfig.mutateAsync({
        namespace: scope.namespace,
        key: data.key,
        value: { value: { case: 'stringVal', value } },
        reason: reason.trim() || 'Updated via config-ui',
        environment: meta?.environment ?? envToProto(scope.env),
        userId: scope.user,
      }),
    saved: `${fqn} saved`,
  }));
</script>

<FormFrame documentTitle="Edit {fqn} · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader title="Edit {fqn}" back={{ href: back, label: 'Configuration' }} />
  {/snippet}
  {#if edit.gate === 'readonly'}
    <Alert.Root>
      <Alert.Description>Admin only: read-only view</Alert.Description>
    </Alert.Root>
  {:else if !meta || !seeded || edit.gate === 'loading'}
    {#if query.isError}
      <Alert.Root variant="destructive">
        <Alert.Description>Failed to load the config key</Alert.Description>
      </Alert.Root>
    {:else if query.isPending || query.isFetching || edit.gate === 'loading'}
      <Skeleton class="h-64 w-full" />
    {:else}
      <Alert.Root variant="destructive">
        <Alert.Description>No config key {fqn} in this scope</Alert.Description>
      </Alert.Root>
    {/if}
  {:else}
    <form
      method="POST"
      novalidate
      class="flex flex-col gap-3.5"
      onsubmit={form.submit}
      use:focusFirst
    >
      <p class="text-(length:--font-size-secondary) text-muted-foreground">
        Writes to <span class="font-semibold text-foreground" data-testid="config-scope">
          {scopeLabel(data.env, data.user)}
        </span>
      </p>
      {#if !isNativeEnv}
        <Alert.Root>
          <Alert.Description>
            This deployment's native environment is <span class="font-mono">{data.nativeEnv}</span>.
            Viewing <span class="font-mono">{data.env}</span> config is read-only here — edits are rejected
            by the backend.
          </Alert.Description>
        </Alert.Root>
      {/if}
      <Field
        label="Value"
        hint={meta.isSecret
          ? 'Encrypted at rest; the current value is never shown. Saving stores exactly what you type as the new secret.'
          : bounds
            ? `Must be a number in [${bounds.min}, ${bounds.max}].`
            : undefined}
        error={errors.value}
      >
        {#snippet children(control)}
          <Input
            {...control}
            name="value"
            type={meta.isSecret ? 'password' : 'text'}
            placeholder={meta.isSecret ? 'Enter new secret value' : undefined}
            autocomplete="off"
            bind:value
          />
        {/snippet}
      </Field>
      <Field label="Reason for this change" error={errors.reason}>
        {#snippet children(control)}
          <Input {...control} name="reason" autocomplete="off" bind:value={reason} />
        {/snippet}
      </Field>
      <FormActions>
        <Button
          type="submit"
          size="lg"
          class="flex-1"
          disabled={!form.ready || !isNativeEnv}
          aria-busy={form.busy}
        >
          Save
        </Button>
        <FormCancel href={back} />
      </FormActions>
    </form>
  {/if}
</FormFrame>
