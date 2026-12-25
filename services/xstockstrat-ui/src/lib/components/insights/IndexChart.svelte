<script lang="ts">
  import { Collapsible, Table } from '@hom3lab/tenant-kit-ui';
  import { indexDrawable, indexPlot, type IndexSeries } from '@/lib/indexChart';
  import { SERIES_PALETTE } from '@/lib/seriesPalette';

  // A chart against an index or a set of names, which the kit's Chart (values over time) does not draw: this
  // app's own SVG by kit COMPONENTS §12. Every value it draws is in its Chart data table.
  let {
    label,
    summary,
    series,
    positions,
    positionHeader = 'Index',
    format = (value: number) => value.toLocaleString(undefined, { maximumFractionDigits: 4 }),
    height = 160,
    empty = 'There is not enough data to draw a chart yet.',
    testId,
  }: {
    /** The chart's accessible name. */
    label: string;
    /** What the chart shows, in a sentence. */
    summary: string;
    series: IndexSeries[];
    /** A name per position; the position's number, from 1, without. */
    positions?: readonly string[];
    positionHeader?: string;
    format?: (value: number) => string;
    height?: number;
    empty?: string;
    testId?: string;
  } = $props();

  const uid = $props.id();
  const SCALE = 56;
  const PAD = 6;
  let width = $state(0);

  const count = $derived(Math.max(0, ...series.map((s) => s.values.length)));
  const drawable = $derived(indexDrawable(series));
  const plot = $derived(indexPlot(series, Math.max(0, width - SCALE - PAD), height - 2 * PAD));
  const name = (i: number) => positions?.[i] ?? String(i + 1);
  const token = (i: number) => SERIES_PALETTE[i % SERIES_PALETTE.length].token;

  /** Gives a mark its token through the style object: no style attribute is written. */
  function tint(node: SVGElement | HTMLElement, value: string) {
    const set = (next: string) => node.style.setProperty('--mark', `var(${next})`);
    set(value);
    return { update: set };
  }
</script>

<div data-slot="index-chart" data-testid={testId} class="flex min-w-0 flex-col gap-2">
  {#if drawable}
    {#if series.length > 1}
      <ul
        aria-label="Series"
        class="flex flex-wrap items-center gap-x-3 gap-y-1 text-(length:--font-size-meta) text-muted-foreground"
      >
        {#each series as s, i (s.name)}
          <li class="flex items-center gap-1.5">
            <span
              aria-hidden="true"
              use:tint={token(i)}
              class="size-2.5 shrink-0 rounded-(--radius-pill) bg-(--mark)"
            ></span>
            {s.name}
          </li>
        {/each}
      </ul>
    {/if}
    <div bind:clientWidth={width} class="min-w-0">
      <svg
        role="img"
        aria-label={label}
        aria-describedby="{uid}-summary"
        width="100%"
        {height}
        class="block text-(length:--font-size-meta-sm)"
      >
        {#each [plot.max, (plot.max + plot.min) / 2, plot.min] as tick, i (i)}
          {@const y = PAD + (i * (height - 2 * PAD)) / 2}
          <line x1="0" x2={width - SCALE} y1={y} y2={y} class="stroke-border" />
          <text x={width - SCALE + 6} y={y + 4} class="fill-muted-foreground">{format(tick)}</text>
        {/each}
        <g transform="translate(0 {PAD})" fill="none">
          {#each plot.paths as d, i (i)}
            <path {d} use:tint={token(i)} class="stroke-(--mark) stroke-2" />
          {/each}
          {#each plot.dots as dot, i (i)}
            <circle
              cx={dot.x}
              cy={dot.y}
              r="2.5"
              use:tint={token(dot.series)}
              class="fill-(--mark)"
            />
          {/each}
        </g>
      </svg>
    </div>
  {:else}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">{empty}</p>
  {/if}
  <p id="{uid}-summary" class="text-(length:--font-size-secondary) text-muted-foreground">
    {summary}
  </p>
  {#if count > 0}
    <Collapsible.Root row>
      <Collapsible.Trigger>Chart data</Collapsible.Trigger>
      <Collapsible.Content>
        <Table.Root label="Chart data: {label}">
          <Table.Header>
            <Table.Row>
              <Table.Head>{positionHeader}</Table.Head>
              {#each series as s (s.name)}<Table.Head class="text-right">
                  {s.name}
                </Table.Head>{/each}
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {#each { length: count }, i (i)}
              <Table.Row>
                <Table.Head scope="row">{name(i)}</Table.Head>
                {#each series as s (s.name)}
                  {@const value = s.values.at(i)}
                  <Table.Cell class="text-right tabular-nums">
                    {value === undefined || !Number.isFinite(value) ? '—' : format(value)}
                  </Table.Cell>
                {/each}
              </Table.Row>
            {/each}
          </Table.Body>
        </Table.Root>
      </Collapsible.Content>
    </Collapsible.Root>
  {/if}
</div>
