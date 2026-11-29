import test from 'node:test';
import assert from 'node:assert/strict';
import {
  orderedRooms,
  layoutSections,
  moveLayoutRoom,
  stepLayoutRoom,
} from './room-layout.js';
const rooms = [
  { id: 1, name: 'Living' },
  { id: 2, name: 'Bedroom' },
  { id: 3, name: 'Office' },
];
const layout = {
  groups: [
    { id: 'down', name: 'Ground floor' },
    { id: 'up', name: 'Upstairs' },
  ],
  order: [2, 1, 3],
  placements: { 1: 'down', 2: 'up' },
};
test('room organisation keeps floor membership separate from hardware rooms', () => {
  const sections = layoutSections(orderedRooms(rooms, layout), layout);
  assert.deepEqual(
    sections.map((group) => group.rooms.map((room) => room.id)),
    [[1], [2], [3]],
  );
  const moved = moveLayoutRoom(layout, rooms, 3, 1, 'down');
  assert.deepEqual(moved.order, [2, 3, 1]);
  assert.equal(moved.placements[3], 'down');
  assert.deepEqual(layout.order, [2, 1, 3]);
  assert.equal(rooms[2].id, 3);
});
test('keyboard ordering swaps within a floor and rejects unknown dragged rooms', () => {
  const base = { ...layout, placements: { 1: 'down', 2: 'up', 3: 'down' } };
  const moved = stepLayoutRoom(base, rooms, 3, -1);
  assert.deepEqual(
    layoutSections(orderedRooms(rooms, moved), moved)[0].rooms.map(
      (room) => room.id,
    ),
    [3, 1],
  );
  assert.equal(moveLayoutRoom(base, rooms, 99, 1, 'down'), base);
  assert.equal(stepLayoutRoom(base, rooms, 99, 1), base);
  assert.equal(moveLayoutRoom(base, rooms, 1, 1, 'down'), base);
});
