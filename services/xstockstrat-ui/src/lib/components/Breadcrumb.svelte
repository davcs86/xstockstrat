<script lang="ts">
  // A page's own path of links (the kit has none; durable scenarios pin "Position path" and "Namespace path").
  let {
    label,
    items,
  }: {
    /** Names the nav; it must differ from every other landmark on the page. */
    label: string;
    /** The last item is the page itself; an earlier one without `href` is plain text. */
    items: { label: string; href?: string }[];
  } = $props();
</script>

<nav aria-label={label} data-slot="breadcrumb">
  <ol class="flex flex-wrap items-center gap-x-1.5 text-(length:--font-size-secondary-sm)">
    {#each items as item, i (item.label)}
      <li class="flex min-h-11 items-center gap-1.5">
        {#if i === items.length - 1}
          <span aria-current="page" class="font-semibold wrap-anywhere">{item.label}</span>
        {:else}
          {#if item.href}
            <a
              href={item.href}
              class="flex min-h-11 min-w-11 items-center font-semibold text-primary-ink hover:underline"
            >
              {item.label}
            </a>
          {:else}
            <span class="text-muted-foreground">{item.label}</span>
          {/if}
          <span aria-hidden="true" class="text-muted-foreground">›</span>
        {/if}
      </li>
    {/each}
  </ol>
</nav>
