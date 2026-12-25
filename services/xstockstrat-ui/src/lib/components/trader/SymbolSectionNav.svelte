<script lang="ts">
  import { toggleVariants } from '@hom3lab/tenant-kit-ui';
  import Check from '@lucide/svelte/icons/check';

  // The symbol page's sections as links to their anchors; the one in view is marked. Each section's
  // `scroll-mt-16` clears this bar, which is 3.75rem high: change the two together.
  let { groups }: { groups: { id: string; label: string }[] } = $props();

  // svelte-ignore state_referenced_locally
  let active = $state(groups[0]?.id ?? '');
  let bar = $state<HTMLElement>();

  // An address that names a section opens on it. The sections above it still load, so it is brought back into
  // view until the page is moved by anything else.
  $effect(() => {
    const id = location.hash.slice(1);
    const target = groups.some((group) => group.id === id) && document.getElementById(id);
    if (!target) return;
    active = id;
    let put = NaN;
    const pin = new ResizeObserver(() => {
      target.scrollIntoView();
      put = scrollY;
    });
    pin.observe(document.body);
    const moved = () => {
      if (Math.abs(scrollY - put) > 1) release();
    };
    const release = () => {
      pin.disconnect();
      removeEventListener('scroll', moved);
    };
    addEventListener('scroll', moved, { passive: true });
    return release;
  });

  $effect(() => {
    const ids = groups.map((group) => group.id);
    if (ids.length === 0) return;
    let frame = 0;
    const compute = () => {
      frame = 0;
      // At the bottom the last section is the one in view, even when it is too short to reach the bar.
      if (innerHeight + scrollY >= document.documentElement.scrollHeight - 2) {
        active = ids[ids.length - 1];
        return;
      }
      const line = (bar?.offsetHeight ?? 0) + 8;
      let current = ids[0];
      for (const id of ids) {
        const section = document.getElementById(id);
        if (!section) continue;
        if (section.getBoundingClientRect().top - line <= 1) current = id;
        else break;
      }
      active = current;
    };
    const onScroll = () => {
      frame ||= requestAnimationFrame(compute);
    };
    compute();
    addEventListener('scroll', onScroll, { passive: true });
    addEventListener('resize', onScroll);
    return () => {
      removeEventListener('scroll', onScroll);
      removeEventListener('resize', onScroll);
      if (frame) cancelAnimationFrame(frame);
    };
  });
</script>

<nav
  bind:this={bar}
  aria-label="Symbol navigation"
  class="sticky top-0 z-10 -mx-4 overflow-x-auto bg-background px-4 py-2"
>
  <ul class="flex gap-2">
    {#each groups as group (group.id)}
      {@const current = group.id === active}
      <li>
        <!-- A bare #id keeps the ?strategy= of the address. -->
        <a
          href="#{group.id}"
          class={toggleVariants({ pressed: current })}
          aria-current={current ? 'location' : undefined}
          onclick={() => (active = group.id)}
        >
          {#if current}<Check aria-hidden="true" />{/if}
          {group.label}
        </a>
      </li>
    {/each}
  </ul>
</nav>
