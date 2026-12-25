<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';

  // A halted broker account (feature 179). The reason is the system's own text.
  let { reason }: { reason?: string } = $props();
</script>

<Badge class="tone-warning" title={reason ? `Halted: ${reason}` : undefined}>Halted</Badge>
