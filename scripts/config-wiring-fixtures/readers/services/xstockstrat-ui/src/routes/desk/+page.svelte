<script lang="ts">
  type Values = Record<string, { value?: string } | undefined>;

  let { values }: { values: Values } = $props();

  // A read in a component's script, as a .ts module would make it.
  const bars = $derived(values['chart.indicator_history_bars']?.value);
</script>

<p>{bars}</p>
