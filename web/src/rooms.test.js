import test from 'node:test';
import assert from 'node:assert/strict';
import { buildRooms, roomControlDevice } from './rooms.js';
const valve = (address, actual) => ({
  address,
  roomId: 1,
  type: 1,
  valid: true,
  actual,
  target: 20,
  mode: 'auto',
  schedule: [[{ until: 1440, temperature: 20 }]],
});
test('two valves form one room programme, with separate hardware readings', () => {
  const valves = [valve('123456', 19), valve('123457', 21)];
  const rooms = buildRooms([{ id: 1, name: 'Room' }], valves);
  assert.equal(rooms.length, 1);
  assert.equal(rooms[0].actual, 20);
  assert.equal(rooms[0].valves, 2);
  assert.equal(rooms[0].scheduleMixed, false);
  assert.equal(rooms[0].members[1].actual, 21);
  assert.equal(roomControlDevice(rooms[0]).target, 20);
});
test('room disagreements remain visible rather than being silently averaged', () => {
  const valves = [
    valve('123456', 19),
    { ...valve('123457', 21), target: 22, schedule: [] },
  ];
  const room = buildRooms([{ id: 1, name: 'Room' }], valves)[0];
  assert.equal(room.target, null);
  assert.equal(room.targetMixed, true);
  assert.equal(room.scheduleMixed, true);
});

test('one missing valve measurement is disclosed and never averaged as zero', () => {
  const room = buildRooms(
    [{ id: 1, name: 'Room' }],
    [valve('123456', 19), valve('123457', null)],
  )[0];
  assert.equal(room.actual, 19);
  assert.equal(room.measurement, '1 of 2 valve temperatures available');
  assert.equal(room.members[1].actual, null);
});

test('room age follows the oldest contributing reading, preferring a wall thermostat', () => {
  const early = '2026-11-29T10:00:00Z';
  const late = '2026-11-29T11:00:00Z';
  const units = [
    { ...valve('a', 19), actualUpdated: early },
    { ...valve('b', 21), actualUpdated: late },
  ];
  const rooms = [{ id: 1, name: 'Room' }];
  assert.equal(
    buildRooms(rooms, units)[0].actualUpdated,
    new Date(early).toISOString(),
  );
  units.push({ ...valve('wall', 22), type: 3, actualUpdated: late });
  assert.equal(
    buildRooms(rooms, units)[0].actualUpdated,
    new Date(late).toISOString(),
  );
  assert.equal(
    buildRooms(rooms, [valve('empty', null)])[0].actualUpdated,
    null,
  );
});
