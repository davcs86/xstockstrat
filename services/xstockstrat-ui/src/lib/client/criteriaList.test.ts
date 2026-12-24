import { describe, expect, it } from 'vitest';
import { Comparator } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { newCriterion } from '@/lib/screenCriteria';
import { criteriaList } from './criteriaList.svelte';

describe('criteriaList', () => {
  it('starts with one default criterion', () => {
    expect(criteriaList().criteria).toEqual([newCriterion(1)]);
  });

  it('names an added criterion after its place in the list', () => {
    const list = criteriaList();
    list.add();
    list.add();
    expect(list.criteria.map((c) => c.refName)).toEqual(['c1', 'c2', 'c3']);
  });

  it('patches only the row it is given', () => {
    const list = criteriaList([newCriterion(1), newCriterion(2)]);
    list.update(1, { op: Comparator.GT, threshold: 5 });
    expect(list.criteria[0]).toEqual(newCriterion(1));
    expect(list.criteria[1]).toEqual({ ...newCriterion(2), op: Comparator.GT, threshold: 5 });
  });

  it('removes by position and keeps the other rows as they are', () => {
    const list = criteriaList([newCriterion(1), newCriterion(2), newCriterion(3)]);
    list.remove(1);
    expect(list.criteria.map((c) => c.refName)).toEqual(['c1', 'c3']);
  });

  it('replaces the whole list, as a preset does', () => {
    const list = criteriaList();
    list.setCriteria([newCriterion(7)]);
    expect(list.criteria).toEqual([newCriterion(7)]);
  });
});
