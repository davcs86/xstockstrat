<script lang="ts">
  import { Alert, Button, Card } from '@hom3lab/tenant-kit-ui';
  import { APP_TITLE } from '@/lib/app';

  // Plain forms that post to the agent: the browser must follow the agent's redirect, with or without JavaScript.
  let { data } = $props();

  const REFUSALS = {
    expired: 'This authorization request has expired. Start again from the application.',
    invalid: 'Invalid authorization request.',
    unavailable: 'Authorization is not available right now.',
  } as const;
  const CHOICES = [
    { decision: 'allow', label: 'Allow', variant: 'default' },
    { decision: 'deny', label: 'Deny', variant: 'outline' },
  ] as const;
</script>

<svelte:head><title>Authorize application · {APP_TITLE}</title></svelte:head>

<main class="flex min-h-dvh items-center justify-center bg-background px-5 py-6 text-foreground">
  <Card.Root class="w-full max-w-100">
    <Card.Header>
      <Card.Title level={1}>Authorize application</Card.Title>
    </Card.Header>
    <Card.Content class="flex flex-col gap-3.5">
      {#if data.status === 'ok'}
        <p>
          An application asks to use your {APP_TITLE} tools. If you allow it, your browser is sent to:
        </p>
        <p
          class="text-(length:--font-size-lead) font-semibold wrap-anywhere"
          data-testid="redirect-host"
        >
          {data.redirectHost}
        </p>
        <p class="text-(length:--font-size-secondary) wrap-anywhere text-muted-foreground">
          Name given by the application: <span data-testid="client-name">{data.clientName}</span>
        </p>
        {#each CHOICES as choice (choice.decision)}
          <form method="POST" action={data.approveUrl}>
            <input type="hidden" name="txn" value={data.txn} />
            <input type="hidden" name="decision" value={choice.decision} />
            <Button type="submit" size="xl" variant={choice.variant} class="w-full">
              {choice.label}
            </Button>
          </form>
        {/each}
      {:else}
        <Alert.Root variant="destructive">
          <Alert.Description>{REFUSALS[data.status]}</Alert.Description>
        </Alert.Root>
      {/if}
    </Card.Content>
  </Card.Root>
</main>
