import { newCriterion, type CriterionRow } from '@/lib/screenCriteria';

/** The rows of a criteria builder, with the add, remove and update the screener and the symbol page share. */
export function criteriaList(initial: CriterionRow[] = [newCriterion(1)]) {
  let criteria = $state.raw(initial);
  return {
    get criteria() {
      return criteria;
    },
    setCriteria(next: CriterionRow[]) {
      criteria = next;
    },
    add() {
      criteria = [...criteria, newCriterion(criteria.length + 1)];
    },
    remove(i: number) {
      criteria = criteria.filter((_, idx) => idx !== i);
    },
    update(i: number, patch: Partial<CriterionRow>) {
      criteria = criteria.map((row, idx) => (idx === i ? { ...row, ...patch } : row));
    },
  };
}
