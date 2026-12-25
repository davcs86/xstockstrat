import { describe, expect, it } from 'vitest';
import { indexDrawable, indexPlot } from './indexChart';

describe('indexDrawable', () => {
  it('needs two points with a value in one series', () => {
    expect(indexDrawable([{ name: 'a', values: [1] }])).toBe(false);
    expect(indexDrawable([{ name: 'a', values: [1, undefined, Number.NaN] }])).toBe(false);
    expect(indexDrawable([{ name: 'a', values: [1, undefined, 2] }])).toBe(true);
    expect(indexDrawable([])).toBe(false);
  });
});

describe('indexPlot', () => {
  it('scales the values to the box, the largest at the top', () => {
    const plot = indexPlot([{ name: 'a', values: [0, 5, 10] }], 100, 50);
    expect(plot.min).toBe(0);
    expect(plot.max).toBe(10);
    expect(plot.paths).toEqual(['M0 50L50 25L100 0']);
    expect(plot.dots).toEqual([]);
  });

  it('breaks the line at a gap and marks a lone point', () => {
    const plot = indexPlot([{ name: 'a', values: [1, undefined, 2, undefined, 3, 4] }], 100, 10);
    expect(plot.paths[0]).toBe('M0 10M40 6.67M80 3.33L100 0');
    expect(plot.dots.map((d) => d.x)).toEqual([0, 40]);
  });

  it('opens a flat scale, so a constant series is a line in the middle', () => {
    const plot = indexPlot([{ name: 'a', values: [7, 7] }], 10, 10);
    expect([plot.min, plot.max]).toEqual([6.5, 7.5]);
    expect(plot.paths).toEqual(['M0 5L10 5']);
  });

  it('shares one scale between series', () => {
    const plot = indexPlot(
      [
        { name: 'a', values: [0, 1] },
        { name: 'b', values: [9, 10] },
      ],
      10,
      10,
    );
    expect(plot.paths).toEqual(['M0 10L10 9', 'M0 1L10 0']);
  });
});
