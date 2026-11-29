// Compare the effective whole week, ignoring redundant adjacent equal periods.
// Missing/incomplete programmes remain unknown rather than forming a false match.
export function programmeKey(week) {
  if (!Array.isArray(week) || week.length !== 7) return null;
  const normal = [];
  for (const day of week) {
    if (!Array.isArray(day) || !day.length) return null;
    let end = 0;
    const periods = [];
    for (const point of day) {
      if (
        !Number.isInteger(point.until) ||
        point.until <= end ||
        point.until > 1440 ||
        !Number.isFinite(point.temperature)
      )
        return null;
      end = point.until;
      if (periods.at(-1)?.[1] === point.temperature) periods.at(-1)[0] = end;
      else periods.push([end, point.temperature]);
    }
    if (end !== 1440) return null;
    normal.push(periods);
  }
  return JSON.stringify(normal);
}
// Whole-room control requires every member to agree. A partially matching room
// must not appear assigned to a week that only one of its valves reports.
export function matchingRoomIds(rooms, week) {
  const key = programmeKey(week);
  return key
    ? rooms
        .filter(
          (room) =>
            room.members.length &&
            room.members.every(
              (member) => programmeKey(member.schedule) === key,
            ),
        )
        .map((room) => room.id)
    : [];
}
