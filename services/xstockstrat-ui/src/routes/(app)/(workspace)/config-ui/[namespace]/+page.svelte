<script lang="ts">
  import ConfigNamespaceView from '@/lib/components/config-ui/ConfigNamespaceView.svelte';

  let { data } = $props();
</script>

<ConfigNamespaceView
  namespace={data.namespace}
  basePath="/config-ui/{data.namespace}"
  env={data.env}
  user={data.user}
  selfUserId={data.selfUserId}
  nativeEnv={data.nativeEnv}
/>
