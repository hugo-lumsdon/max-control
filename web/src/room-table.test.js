import test from 'node:test';
import assert from 'node:assert/strict';
import { roomValue } from './room-table.js';
import { roomWarnings } from './rooms.js';

test('Cube command errors remain distinct from radio and battery warnings', () => {
  const room = {
    reported: 1,
    members: [
      {
        address: 'abcdef',
        deviceError: true,
        errorDetail: 'Time information (0x03)',
      },
    ],
  };
  assert.deepEqual(roomWarnings(room), ['Cube command error']);
  assert.equal(roomValue(room, 'errorDetail'), 'Time information (0x03)');
  room.members[0].linkError = true;
  room.members[0].batteryLow = true;
  assert.deepEqual(roomWarnings(room), [
    'Low battery',
    'Radio link error',
    'Cube command error',
  ]);
  room.members[0].deviceError = false;
  assert.equal(roomWarnings(room).includes('Cube command error'), false);
});
