<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import { CredentialStatus } from '@xstockstrat/proto/trading/v1/trading_pb';

  // Whether a broker account's stored keys still work. Never checked (UNSPECIFIED) draws nothing.
  let { status, showOk = false }: { status: CredentialStatus; showOk?: boolean } = $props();
</script>

{#if status === CredentialStatus.INVALID}
  <Badge
    class="tone-destructive"
    title="The broker rejected these API secrets. Update them to resume trading."
  >
    Keys invalid
  </Badge>
{:else if status === CredentialStatus.UNKNOWN}
  <Badge
    class="tone-warning"
    title="The last credential check could not complete (broker unreachable). Will retry automatically."
  >
    Keys unverified
  </Badge>
{:else if status === CredentialStatus.OK && showOk}
  <Badge class="tone-info" title="API secrets validated successfully.">Keys OK</Badge>
{/if}
