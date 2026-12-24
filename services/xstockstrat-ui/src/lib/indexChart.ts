/** A series of a chart against an index: a value per position, a gap where there is none. */
export type IndexSeries = { name: string; values: readonly (number | undefined)[] };

export type IndexPlot = {
  /** The value scale's ends. */
  min: number;
  max: number;
  /** One SVG path per series, in the box `width` × `height`; a gap breaks the line. */
  paths: string[];
  /** The single points a path cannot show: one with a gap on both sides. */
  dots: { series: number; x: number; y: number }[];
};

const finite = (v: number | undefined): v is number => v !== undefined && Number.isFinite(v);

/** Whether there is a plot to draw: some series with two points that have a value. */
export function indexDrawable(series: readonly IndexSeries[]): boolean {
  return series.some((s) => s.values.filter(finite).length >= 2);
}

/** The lines of `series` over positions 0..n-1, scaled to the box; a flat scale is opened by one unit. */
export function indexPlot(
  series: readonly IndexSeries[],
  width: number,
  height: number,
): IndexPlot {
  const all = series.flatMap((s) => s.values.filter(finite));
  let min = Math.min(...all);
  let max = Math.max(...all);
  if (all.length === 0) [min, max] = [0, 1];
  if (min === max) [min, max] = [min - 0.5, max + 0.5];
  const count = Math.max(...series.map((s) => s.values.length), 1);
  const x = (i: number) => (count === 1 ? width / 2 : (i / (count - 1)) * width);
  const y = (v: number) => height - ((v - min) / (max - min)) * height;
  const round = (n: number) => Math.round(n * 100) / 100;

  const dots: IndexPlot['dots'] = [];
  const paths = series.map((s, index) => {
    let path = '';
    s.values.forEach((v, i) => {
      if (!finite(v)) return;
      const joined = finite(s.values[i - 1]);
      if (!joined && !finite(s.values[i + 1])) dots.push({ series: index, x: x(i), y: y(v) });
      path += `${joined ? 'L' : 'M'}${round(x(i))} ${round(y(v))}`;
    });
    return path;
  });
  return { min, max, paths, dots };
}
