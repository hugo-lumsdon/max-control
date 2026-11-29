// Chart helpers preserve missing-data gaps and keep measured and stepped-target series independent.
// A missing sample or a recording gap breaks its own line. Targets are observed
// valve setpoints, not a reconstruction from the current weekly programme.
export function historyPath(points, field, x, y, interval, stepped = false) {
  let path = '',
    previous = null;
  for (const point of points) {
    const value = point[field];
    if (value == null || !Number.isFinite(value) || point.offline) {
      previous = null;
      continue;
    }
    const px = x(point.at),
      py = y(value);
    if (!previous || point.at - previous.at > Math.max(120, interval * 2))
      path += ` M${px},${py}`;
    else path += stepped ? ` H${px} V${py}` : ` L${px},${py}`;
    previous = point;
  }
  return path.trim();
}
export function historyDomain(points, mode) {
  const values = points
    .flatMap((p) =>
      mode === 'actual'
        ? [p.actual]
        : mode === 'target'
          ? [p.target]
          : [p.actual, p.target],
    )
    .filter((v) => v != null && Number.isFinite(v));
  if (!values.length) return [14, 24];
  const low = Math.floor(Math.min(...values) - 1),
    high = Math.ceil(Math.max(...values) + 1);
  return [low, Math.max(high, low + 4)];
}

export function historyTicks([low, high]) {
  const range = high - low;
  const step =
    range <= 6 ? 1 : range <= 12 ? 2 : range <= 30 ? 5 : range <= 60 ? 10 : 20;
  const first = Math.ceil(low / step) * step;
  return Array.from(
    { length: Math.floor((high - first) / step) + 1 },
    (_, i) => first + i * step,
  );
}
