<script lang="ts">
  import { Checkbox, Fieldset } from '@hom3lab/tenant-kit-ui';
  import type { Role } from '@xstockstrat/proto/identity/v1/identity_pb';
  import { ASSIGNABLE_ROLES, ROLE_LABELS } from '@/lib/roleLabels';

  let {
    selected = $bindable(),
    locked = [],
  }: {
    selected: Role[];
    /** Roles that stay checked: an admin cannot remove their own admin role. */
    locked?: Role[];
  } = $props();

  const toggle = (role: Role, on: boolean) =>
    (selected = on ? [...selected, role] : selected.filter((r) => r !== role));
</script>

<Fieldset legend="Roles">
  <div class="flex flex-wrap gap-x-5">
    {#each ASSIGNABLE_ROLES as role (role)}
      <Checkbox
        name="roles"
        value={String(role)}
        checked={selected.includes(role)}
        disabled={locked.includes(role)}
        onchange={(event) => toggle(role, event.currentTarget.checked)}
      >
        {ROLE_LABELS[role]}{#if locked.includes(role)}<span class="sr-only">
            &nbsp;(locked)
          </span>{/if}
      </Checkbox>
    {/each}
  </div>
</Fieldset>
