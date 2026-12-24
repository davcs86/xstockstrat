// Readiness and queue cue maps. They import icon components, so they stand apart from `opportunityShared`,
// which server code imports (traderBff → copilot) and which must hold no component.

import Eye from '@lucide/svelte/icons/eye';
import Layers from '@lucide/svelte/icons/layers';
import Lock from '@lucide/svelte/icons/lock';
import Moon from '@lucide/svelte/icons/moon';
import Question from '@lucide/svelte/icons/circle-question-mark';
import Warning from '@lucide/svelte/icons/triangle-alert';
import Zap from '@lucide/svelte/icons/zap';
import type { EnumRender } from './opportunityShared';
import type { ReadinessState } from './readinessRollup';

/**
 * The shared readiness-state cue map — keyed by the `readinessState()` discriminant so
 * firing/watching/quiet/no-data/unreadable render an identical icon + color everywhere. `label` is a fallback;
 * the Watchlists panel overrides it with the dynamic "N away" text.
 */
export const READINESS_CUE: Record<ReadinessState, EnumRender> = {
  firing: { label: 'firing', role: 'buy', icon: Zap },
  watching: { label: 'watching', role: 'paper', icon: Eye },
  quiet: { label: 'quiet', role: 'secondary', icon: Moon },
  nodata: { label: 'no data', role: 'secondary', icon: Question },
  unreadable: { label: 'formula not readable', role: 'secondary', icon: Lock },
};

/** The shared "in queue" cue — info color + a queue-stack glyph. */
export const IN_QUEUE_CUE: EnumRender = { label: 'in queue', role: 'info', icon: Layers };

/** The analysis provenance wire token; the only TS copy — import it, never re-type the literal. */
export const EVALUATION_FAILED_PROVENANCE = 'evaluation_failed';

export const EVALUATION_FAILED_CUE: EnumRender = {
  label: 'evaluation failed',
  role: 'secondary',
  icon: Warning,
};

/** The readiness bar's colour, a class for the kit's `Progress`: no verdict is muted. */
export const READINESS_BAR: Record<ReadinessState, string> = {
  firing: '[--progress-indicator:var(--buy)]',
  watching: '[--progress-indicator:var(--paper)]',
  quiet: '[--progress-indicator:var(--sell)]',
  nodata: '[--progress-indicator:var(--muted-foreground)]',
  unreadable: '[--progress-indicator:var(--muted-foreground)]',
};
