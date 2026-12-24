import { ValueType, type ConfigKeyMeta } from '@xstockstrat/proto/config/v1/config_pb';
import { configFqn } from './configFqn';

export type EditGate = 'loading' | 'edit' | 'readonly';

/**
 * Whether the session may edit config. A settled non-admin reads only; a failed `/api/auth/me` leaves no user
 * id and fails open, because the BFF's admin check stays the authority on SetConfig.
 */
export function editGate(me: {
  pending: boolean;
  userId: string | null;
  isAdmin: boolean;
}): EditGate {
  if (me.pending) return 'loading';
  return me.userId && !me.isAdmin ? 'readonly' : 'edit';
}

/** The bounds of a scalar-float key, or undefined for a key without them. */
export function scalarBounds(meta: Pick<ConfigKeyMeta, 'validation'> | undefined) {
  const rule = meta?.validation;
  return rule?.valueType === ValueType.FLOAT_SCALAR
    ? { min: rule.minValue, max: rule.maxValue }
    : undefined;
}

/** "Production · global", "Staging · user u-1": the scope a config-value form writes. */
export function scopeLabel(env: string, user: string): string {
  const name = env.charAt(0).toUpperCase() + env.slice(1);
  return `${name} · ${user ? `user ${user}` : 'global'}`;
}

/**
 * What a config-value form refuses before it calls SetConfig, by field. The config service enforces the same
 * bounds and the global-only rule for secrets; this only saves the round trip.
 */
export function configValueProblems(
  meta: Pick<ConfigKeyMeta, 'key' | 'isSecret' | 'validation'>,
  form: { namespace: string; user: string; value: string; reason: string },
): { value?: string; reason?: string } {
  if (meta.isSecret && form.user) {
    return { value: 'Secret keys are global-scope only; switch to the global scope to edit.' };
  }
  const bounds = scalarBounds(meta);
  if (bounds) {
    const n = Number(form.value);
    if (form.value.trim() === '' || Number.isNaN(n) || n < bounds.min || n > bounds.max) {
      return { value: `Value must be a number in [${bounds.min}, ${bounds.max}]` };
    }
  }
  if (configFqn(form.namespace, meta.key) === 'platform.trading_state' && !form.reason.trim()) {
    return { reason: 'A reason is required when changing platform.trading_state' };
  }
  return {};
}
