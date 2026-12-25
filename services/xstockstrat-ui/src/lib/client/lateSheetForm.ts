import { isEmbed } from '@hom3lab/tenant-kit-ui';

/**
 * The action of a form drawn after its sheet opened (it waits for its record): focus goes to its first field,
 * as the kit does for a form that is there at open. Call it during setup; as a page it does nothing.
 */
export function lateSheetForm(): (form: HTMLFormElement) => void {
  const embed = isEmbed();
  return (form) => {
    if (!embed) return;
    form
      .querySelector<HTMLElement>(
        'input:not([disabled], [type=hidden]), select:not([disabled]), textarea:not([disabled])',
      )
      ?.focus();
  };
}
