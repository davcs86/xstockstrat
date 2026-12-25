<script lang="ts">
  import { Field, Input, Textarea } from '@hom3lab/tenant-kit-ui';
  import type { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
  import { credentialInputs, type CredentialState } from '@/lib/accountCredentials';

  // A broker's secret inputs, for the add and the update forms. They start empty: a stored value is never shown.
  let {
    brokerType,
    creds = $bindable(),
    errors,
  }: {
    brokerType: BrokerType;
    creds: CredentialState;
    errors: Partial<Record<keyof CredentialState, string>>;
  } = $props();
</script>

{#each credentialInputs(brokerType) as input (input.field)}
  <Field label={input.label} error={errors[input.field]}>
    {#snippet children(control)}
      {#if input.kind === 'pem'}
        <Textarea
          {...control}
          name={input.field}
          rows={4}
          autocomplete="off"
          spellcheck={false}
          bind:value={creds[input.field]}
        />
      {:else}
        <Input
          {...control}
          name={input.field}
          type={input.kind === 'secret' ? 'password' : 'text'}
          autocomplete="off"
          spellcheck={false}
          bind:value={creds[input.field]}
        />
      {/if}
    {/snippet}
  </Field>
{/each}
