import { describe, expect, it } from 'vitest';
import { byText } from './byText';

describe('byText', () => {
  it('orders rows by the text read from each', () => {
    const rows = [{ name: 'carol' }, { name: 'alice' }, { name: 'bob' }];
    expect(rows.sort(byText((row) => row.name)).map((row) => row.name)).toEqual([
      'alice',
      'bob',
      'carol',
    ]);
  });
});
