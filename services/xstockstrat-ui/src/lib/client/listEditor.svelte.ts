/**
 * Add, update, remove and reorder for a list a component edits through a value and its setter. `value` is
 * read at each call, so it must be a function over the current list, never a copy of it.
 */
export function listEditor<T extends object>(
  value: () => T[],
  onChange: (next: T[]) => void,
  makeEmpty: () => T,
) {
  const update = (i: number, patch: Partial<T>) =>
    onChange(value().map((x, j) => (j === i ? ({ ...x, ...patch } as T) : x)));
  const add = () => onChange([...value(), makeEmpty()]);
  const remove = (i: number) => onChange(value().filter((_, j) => j !== i));
  const move = (i: number, dir: -1 | 1) => {
    const j = i + dir;
    const list = value();
    if (j < 0 || j >= list.length) return;
    const next = list.slice();
    [next[i], next[j]] = [next[j], next[i]];
    onChange(next);
  };
  return { update, add, remove, move };
}
