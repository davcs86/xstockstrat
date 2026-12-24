<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import type { ConditionEval } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { CONDITION_STATE } from '@/lib/opportunityShared';
  import { ROLE_TONE } from './EnumBadge.svelte';

  // One traced condition leaf, as the service emitted it: nothing is computed again here.
  let { c, testId }: { c: ConditionEval; testId?: string } = $props();
  const state = $derived(CONDITION_STATE[c.state]);
</script>

<Badge class={[ROLE_TONE[state.role], 'font-mono']} title={state.label} data-testid={testId}>
  {c.refName}
  {c.fn}
  {c.threshold}
</Badge>
