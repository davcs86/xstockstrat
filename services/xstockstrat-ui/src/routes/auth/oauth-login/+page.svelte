<script lang="ts">
  import { Alert, Button, Card, Field, Input } from '@hom3lab/tenant-kit-ui';
  import { APP_TITLE } from '@/lib/app';

  // An authorization step for the MCP agent, not a sign-in page: its own title and button, in the kit's
  // standalone card. A plain form post, so it works without JavaScript and the browser follows the agent's redirect.
  let { data, form } = $props();

  const valid = $derived(data.valid && !form?.invalid);
</script>

<svelte:head><title>Authorize Agent Access · {APP_TITLE}</title></svelte:head>

<main class="flex min-h-dvh items-center justify-center bg-background px-5 py-6 text-foreground">
  <Card.Root class="w-full max-w-100">
    <Card.Header>
      <Card.Title level={1}>
        {valid ? `${APP_TITLE} — Authorize Agent Access` : 'Authorize Agent Access'}
      </Card.Title>
    </Card.Header>
    <Card.Content class="flex flex-col gap-3.5">
      {#if !valid}
        <Alert.Root variant="destructive">
          <Alert.Description>Invalid OAuth authorization request.</Alert.Description>
        </Alert.Root>
      {:else}
        {#if form?.message}
          <Alert.Root variant="destructive">
            <Alert.Description>{form.message}</Alert.Description>
          </Alert.Root>
        {/if}
        <form method="POST" novalidate class="flex flex-col gap-3.5">
          <Field label="Email" error={form?.errors?.username}>
            {#snippet children(control)}
              <Input
                {...control}
                name="username"
                autocomplete="username"
                autocapitalize="none"
                spellcheck={false}
                value={form?.username ?? ''}
              />
            {/snippet}
          </Field>
          <Field label="Password" error={form?.errors?.password}>
            {#snippet children(control)}
              <Input {...control} name="password" type="password" autocomplete="current-password" />
            {/snippet}
          </Field>
          <Button type="submit" size="xl" class="w-full">Authorize</Button>
        </form>
      {/if}
    </Card.Content>
  </Card.Root>
</main>
