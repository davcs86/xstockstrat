<script lang="ts">
  import { Card } from '@hom3lab/tenant-kit-ui';
  import type { Position } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { BASE_PATH_INSIGHTS } from '@/lib/basepath';

  // Drawn only when the orders name an owning strategy, so the panel is never made up.
  let { position, owningStrategy }: { position: Position; owningStrategy: string } = $props();
</script>

<div class="flex flex-col gap-2">
  <Card.Title level={3}>Why it’s held</Card.Title>
  <p class="text-(length:--font-size-secondary) text-muted-foreground">
    Held under <span class="font-mono wrap-anywhere">{owningStrategy}</span>{position.factor
      ? ` in the ${position.factor} factor bucket`
      : ''}{position.exitRule ? `; exits on ${position.exitRule}.` : '.'}
  </p>
  <a
    href="{BASE_PATH_INSIGHTS}/strategies/{encodeURIComponent(owningStrategy)}"
    class="inline-flex min-h-11 min-w-11 items-center self-start font-semibold wrap-anywhere text-primary-ink hover:underline"
  >
    Open {owningStrategy} →
  </a>
</div>
