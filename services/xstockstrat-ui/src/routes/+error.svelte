<script lang="ts">
  import { refreshAll } from '$app/navigation';
  import { page } from '$app/state';
  import { ErrorScreen } from '@hom3lab/tenant-kit-ui';
  import { APP_TITLE } from '@/lib/app';
</script>

<svelte:head><title>Error · {APP_TITLE}</title></svelte:head>

<!-- Every page's error, outside the shell. -->
<ErrorScreen
  appName={APP_TITLE}
  status={page.status}
  message={page.error?.message}
  onRetry={refreshAll}
/>
