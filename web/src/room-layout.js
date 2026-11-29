// Layout is a browser preference, separate from hardware room/group assignments.
export function readRoomLayout(cube) {
  try {
    const value = JSON.parse(
      localStorage.getItem('max-control-room-layout-' + cube) || '{}',
    );
    const groups = Array.isArray(value.groups)
      ? value.groups
          .filter(
            (group) =>
              typeof group.id === 'string' &&
              /^[a-z0-9-]{1,60}$/i.test(group.id) &&
              typeof group.name === 'string' &&
              group.name.trim(),
          )
          .map((group) => ({
            id: group.id,
            name: group.name.trim().slice(0, 40),
          }))
      : [];
    return {
      groups,
      order: Array.isArray(value.order)
        ? [...new Set(value.order.filter(Number.isInteger))]
        : [],
      placements:
        value.placements && typeof value.placements === 'object'
          ? value.placements
          : {},
    };
  } catch {
    return { groups: [], order: [], placements: {} };
  }
}
export function saveRoomLayout(cube, layout) {
  try {
    localStorage.setItem(
      'max-control-room-layout-' + cube,
      JSON.stringify(layout),
    );
  } catch {
    /* Layout remains usable when storage is restricted. */
  }
}
export function orderedRooms(rooms, layout) {
  const positions = new Map(layout.order.map((id, index) => [id, index]));
  return [...rooms].sort(
    (a, b) =>
      (positions.get(a.id) ?? Infinity) - (positions.get(b.id) ?? Infinity),
  );
}
export function layoutSections(rooms, layout) {
  const sections = [
    ...layout.groups.map((group) => ({ ...group, rooms: [] })),
    { id: '', name: 'Other rooms', rooms: [] },
  ];
  for (const room of rooms) {
    const target =
      sections.find((group) => group.id === layout.placements[room.id]) ||
      sections.at(-1);
    target.rooms.push(room);
  }
  return sections;
}
export function moveLayoutRoom(layout, rooms, id, before, group) {
  const ids = orderedRooms(rooms, layout).map((room) => room.id);
  if (!ids.includes(id) || before === id) return layout;
  const order = ids.filter((value) => value !== id),
    index = order.indexOf(before);
  order.splice(index < 0 ? order.length : index, 0, id);
  return {
    ...layout,
    order,
    placements: { ...layout.placements, [id]: group },
  };
}
export function stepLayoutRoom(layout, rooms, id, delta) {
  const ordered = orderedRooms(rooms, layout),
    group = layout.placements[id] || '';
  const peers = ordered
      .filter((room) => (layout.placements[room.id] || '') === group)
      .map((room) => room.id),
    index = peers.indexOf(id),
    next = peers[index + delta];
  if (index < 0 || next == null) return layout;
  const order = ordered.map((room) => room.id),
    a = order.indexOf(id),
    b = order.indexOf(next);
  [order[a], order[b]] = [order[b], order[a]];
  return { ...layout, order };
}
