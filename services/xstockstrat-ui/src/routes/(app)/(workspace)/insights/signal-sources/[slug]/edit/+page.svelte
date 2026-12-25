<script lang="ts">
  import SignalSourceForm from '@/lib/components/insights/SignalSourceForm.svelte';

  let { data } = $props();
</script>

<SignalSourceForm slug={data.slug} />
