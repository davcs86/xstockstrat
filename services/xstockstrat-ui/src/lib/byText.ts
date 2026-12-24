/** A column's `sort` by a text of its rows, in the reader's own collation. */
export const byText =
  <T>(read: (row: T) => string) =>
  (a: T, b: T): number =>
    read(a).localeCompare(read(b));
