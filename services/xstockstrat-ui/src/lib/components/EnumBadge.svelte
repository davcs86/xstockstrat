<script lang="ts" module>
  import type { SemanticRole } from '@/lib/opportunityShared';

  /** The badge tone class of a semantic role; `secondary` has none. */
  export const ROLE_TONE: Record<SemanticRole, string | undefined> = {
    buy: 'tone-buy',
    sell: 'tone-sell',
    paper: 'tone-paper',
    info: 'tone-info',
    secondary: undefined,
  };
</script>

<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import type { EnumRender } from '@/lib/opportunityShared';

  // A proto enum value as its word, with the tone of its role (the maps of opportunityShared.ts).
  let { render, testId }: { render: EnumRender; testId?: string } = $props();
</script>

<Badge class={ROLE_TONE[render.role]} data-testid={testId}>
  {#if render.icon}{@const Icon = render.icon}<Icon aria-hidden="true" />{/if}
  {render.label}
</Badge>
