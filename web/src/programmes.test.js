import test from 'node:test';
import assert from 'node:assert/strict';
import { programmeKey, matchingRoomIds } from './programmes.js';
import { buildRooms } from './rooms.js';
const week = (temperature) =>
  Array.from({ length: 7 }, () => [
    { until: 720, temperature },
    { until: 1440, temperature: 16 },
  ]);
const device = (address, roomId, schedule) => ({
  address,
  roomId,
  type: 1,
  valid: true,
  target: 20,
  mode: 'auto',
  schedule,
});
test('schedule matching compares full weeks and ignore redundant equal periods', () => {
  const base = week(21),
    equivalent = structuredClone(base);
  equivalent[0].splice(
    0,
    1,
    { until: 360, temperature: 21 },
    { until: 720, temperature: 21 },
  );
  assert.equal(programmeKey(base), programmeKey(equivalent));
  const changed = structuredClone(base);
  changed[6][0].temperature = 22;
  assert.notEqual(programmeKey(base), programmeKey(changed));
  for (const value of [
    undefined,
    [],
    [base[0]],
    base.map((day) => day.slice(0, 1)),
  ])
    assert.equal(programmeKey(value), null);
});
test('room ticks require every linked valve to have the complete named week', () => {
  const rooms = buildRooms(
    [
      { id: 1, name: 'Extension' },
      { id: 2, name: 'Office' },
      { id: 3, name: 'Empty' },
    ],
    [
      device('000001', 1, week(21)),
      device('000002', 1, week(22)),
      device('000003', 2, week(21)),
    ],
  );
  assert.deepEqual(matchingRoomIds(rooms, week(21)), [2]);
  rooms[0].members[1].schedule = week(21);
  assert.deepEqual(matchingRoomIds(rooms, week(21)), [1, 2]);
  rooms[0].members[1].schedule = [];
  assert.deepEqual(matchingRoomIds(rooms, week(21)), [2]);
  assert.deepEqual(matchingRoomIds(rooms, []), []);
});
