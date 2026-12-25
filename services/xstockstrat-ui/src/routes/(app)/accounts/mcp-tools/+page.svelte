<script lang="ts">
  import {
    Badge,
    Collapsible,
    EmptyState,
    Page,
    PageHeader,
    RowList,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';

  let { data } = $props();

  const parameters = (tool: (typeof data.tools)[number]) =>
    Object.entries(tool.inputSchema?.properties ?? {});
</script>

<svelte:head><title>MCP Tools · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader
    title="MCP Tools"
    description="Tools the xstockstrat MCP agent exposes to connected AI clients (e.g. Claude.ai) at {data.agentUrl ||
      'the connector URL'}."
  />
  {#if data.tools.length === 0}
    <EmptyState
      title={data.reachable
        ? 'No tools are currently registered.'
        : 'The agent is unreachable — tool list unavailable.'}
    />
  {:else}
    <RowList.Root aria-label="Available tools">
      {#each data.tools as tool (tool.name)}
        <li>
          <Collapsible.Root row>
            <Collapsible.Trigger>
              <span class="block font-mono wrap-anywhere">{tool.name}</span>
              <span
                class="block text-(length:--font-size-secondary) font-normal wrap-anywhere text-muted-foreground"
              >
                {tool.description}
              </span>
            </Collapsible.Trigger>
            <Collapsible.Content>
              <ul class="flex flex-col gap-2">
                {#each parameters(tool) as [name, property] (name)}
                  <li class="text-(length:--font-size-secondary)">
                    <span class="flex flex-wrap items-center gap-2">
                      <code class="font-mono wrap-anywhere">{name}</code>
                      {#if property.type}
                        <span class="text-muted-foreground">{property.type}</span>
                      {/if}
                      {#if tool.inputSchema?.required?.includes(name)}<Badge>required</Badge>{/if}
                    </span>
                    {#if property.description}
                      <span class="block text-muted-foreground">{property.description}</span>
                    {/if}
                  </li>
                {:else}
                  <li class="text-(length:--font-size-secondary) text-muted-foreground">
                    No parameters.
                  </li>
                {/each}
              </ul>
            </Collapsible.Content>
          </Collapsible.Root>
        </li>
      {/each}
    </RowList.Root>
  {/if}
</Page.Root>
