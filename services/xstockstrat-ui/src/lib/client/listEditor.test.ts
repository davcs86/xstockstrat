import { describe, expect, it } from 'vitest';
import { listEditor } from './listEditor.svelte';

function setup(initial: { name: string }[]) {
  let list = initial;
  const editor = listEditor(
    () => list,
    (next) => (list = next),
    () => ({ name: '' }),
  );
  return { editor, current: () => list };
}

describe('listEditor', () => {
  it('adds an empty row, patches one and removes one, each on the list as it is then', () => {
    const { editor, current } = setup([{ name: 'a' }]);
    editor.add();
    editor.update(1, { name: 'b' });
    expect(current()).toEqual([{ name: 'a' }, { name: 'b' }]);
    editor.remove(0);
    expect(current()).toEqual([{ name: 'b' }]);
  });

  it('never changes the list it was given', () => {
    const initial = [{ name: 'a' }, { name: 'b' }];
    const { editor, current } = setup(initial);
    editor.move(0, 1);
    expect(current()).toEqual([{ name: 'b' }, { name: 'a' }]);
    expect(initial).toEqual([{ name: 'a' }, { name: 'b' }]);
  });

  it('leaves the list alone when a move would pass either end', () => {
    const { editor, current } = setup([{ name: 'a' }, { name: 'b' }]);
    const before = current();
    editor.move(0, -1);
    editor.move(1, 1);
    expect(current()).toBe(before);
  });
});
