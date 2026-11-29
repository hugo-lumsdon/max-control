// Native weeks start Saturday; display order, programme equality and stable colours stay explicit.
// MAX! stores independent days, ordered Saturday through Friday on the wire.
export const DAYS = [
  'Saturday',
  'Sunday',
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
];
export const WEEK_ORDER = [2, 3, 4, 5, 6, 0, 1];
const COLOURS = [
  '#2462c1',
  '#b34818',
  '#7c46b7',
  '#16784c',
  '#9d3076',
  '#007c89',
  '#98660a',
];
const dayKey = (day) =>
  JSON.stringify(
    (day || []).map(({ until, temperature }) => [until, temperature]),
  );
export const sameDay = (a, b) => dayKey(a) === dayKey(b);

export function replaceDays(week, targets, source) {
  const next = structuredClone(week);
  for (const day of targets) next[day] = structuredClone(source);
  return next;
}

// Preserve the colour of an unchanged programme when another day splits off.
// Selection and colour are deliberately separate: colour describes equality.
export function createLayerTracker(initial = []) {
  let previous = initial;
  return (week) => {
    const groups = [];
    for (const day of WEEK_ORDER) {
      const key = dayKey(week[day]);
      const existing = groups.find((group) => group.key === key);
      if (existing) existing.days.push(day);
      else groups.push({ key, day, days: [day], periods: week[day] || [] });
    }
    const used = new Set();
    for (const group of groups) {
      const unchanged = previous.find((old) => old.key === group.key);
      if (unchanged) {
        group.colour = unchanged.colour;
        used.add(group.colour);
      }
    }
    for (const group of groups.filter((group) => !group.colour)) {
      const inherited = previous
        .filter((old) => !used.has(old.colour))
        .sort(
          (a, b) =>
            b.days.filter((day) => group.days.includes(day)).length -
            a.days.filter((day) => group.days.includes(day)).length,
        )
        .find((old) => old.days.some((day) => group.days.includes(day)));
      group.colour =
        inherited?.colour || COLOURS.find((colour) => !used.has(colour));
      used.add(group.colour);
    }
    previous = groups;
    return groups;
  };
}

// Labels live only in saved app templates and editor drafts. Strip them before
// any native command; readback equality and day colours compare heating only.
export const nativeWeek = (week) =>
  week.map((day) =>
    day.map(({ until, temperature }) => ({ until, temperature })),
  );
export function pointNames(week) {
  return week.some((day) => day.some((point) => point.name))
    ? week.map((day) => day.map((point) => point.name || ''))
    : undefined;
}
// Equivalent Cube programmes may contain different redundant point counts.
// Match labels by start time, never by a shifted period index in readback.
export function namedWeek(week, names = [], reference = week) {
  return week.map((day, d) => {
    const source = reference?.[d] || day;
    const labels = new Map(
      source.map((point, i) => [i ? source[i - 1].until : 0, names?.[d]?.[i]]),
    );
    return day.map((point, i) => {
      const name = labels.get(i ? day[i - 1].until : 0);
      return { ...point, ...(name ? { name } : {}) };
    });
  });
}
