import { onMount } from 'svelte';
import { goto } from '$app/navigation';
import { closeDrawer, failedSave, isEmbed, stillAt, toast } from '@hom3lab/tenant-kit-ui';
import { useQueryClient, type QueryKey } from '@tanstack/svelte-query';
import { connectSaveFailure, isNoAnswer } from './saveFailure';

export type RecordFormOptions<T> = {
  /** Returns false to refuse the submit: the page shows its own field messages. */
  validate?: () => boolean;
  /** Asks the person after `validate`; false sends nothing and leaves the form as it is. */
  confirm?: () => Promise<boolean>;
  /** The write, over the segment's Connect route. */
  save: () => Promise<T>;
  /** The keys of the list under the form, read again after a save and after a write that got no answer. */
  invalidate: QueryKey[];
  /** The toast of a save. */
  saved: string | ((result: T) => string);
  /** The list the form's own page goes back to. */
  back: string;
  /** Where a save leads instead: the new object's page. */
  then?: (result: T) => string | undefined;
  /** A write that must not repeat: an unknown outcome is "No answer", never "try again". */
  once?: boolean;
};

/**
 * The contract of every Add and Edit form of a workspace page (design 391 §4), in a sheet or as its own page.
 * Call it while the component is set up, with a function, so the options follow the page's data; give `submit`
 * to the form's `onsubmit` and disable the button until `ready`.
 */
export function recordForm<T>(read: () => RecordFormOptions<T>): {
  readonly busy: boolean;
  /** False until the page's scripts run: a native submit of the form must not be possible before. */
  readonly ready: boolean;
  submit(event: SubmitEvent): Promise<void>;
} {
  const queryClient = useQueryClient();
  const embed = isEmbed();
  let busy = $state(false);
  let ready = $state(false);
  // Set before anything is awaited: `busy` stays false while `confirm` is only asking.
  let taken = false;
  onMount(() => {
    ready = true;
  });

  const readAgain = (keys: QueryKey[]) =>
    Promise.all(keys.map((queryKey) => queryClient.invalidateQueries({ queryKey })));

  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (taken) return;
    const options = read();
    const here = stillAt(event.currentTarget as HTMLFormElement);
    let online = true;
    taken = true;
    try {
      if (options.validate?.() === false) return;
      if (options.confirm && !(await options.confirm())) return;
      online = navigator.onLine;
      busy = true;
      const result = await options.save();
      void readAgain(options.invalidate);
      const target = options.then?.(result);
      // Someone who closed the sheet or left the page meanwhile stays where they are.
      if (await here()) {
        if (embed) await closeDrawer();
        if (target || !embed) await goto(target ?? options.back);
      }
      toast(typeof options.saved === 'function' ? options.saved(result) : options.saved);
    } catch (error) {
      const failure = connectSaveFailure(error, online, options.once);
      if (isNoAnswer(failure)) void readAgain(options.invalidate);
      if (await here()) failedSave(failure);
      else toast.failure(typeof failure === 'string' ? `Couldn’t save. ${failure}` : failure);
    } finally {
      busy = false;
      taken = false;
    }
  }

  return {
    get busy() {
      return busy;
    },
    get ready() {
      return ready;
    },
    submit,
  };
}
