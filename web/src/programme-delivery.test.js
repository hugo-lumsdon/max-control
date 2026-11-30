import test from 'node:test';
import assert from 'node:assert/strict';
import { programmeDelivery } from './programme-delivery.js';
const results = [
  { room: 1, operation: 'a' },
  { room: 2, operation: 'b' },
];
test('all room operations must confirm before the week is clean', () => {
  assert.equal(
    programmeDelivery(results, [
      { id: 'a', status: 'confirmed' },
      { id: 'b', status: 'accepted' },
    ]).waiting,
    true,
  );
  const failed = programmeDelivery(results, [
    { id: 'a', status: 'confirmed' },
    { id: 'b', status: 'unverified' },
  ]);
  assert.equal(failed.complete, false);
  assert.equal(failed.failed[0].room, 2);
  assert.equal(
    programmeDelivery(
      results,
      results.map((r) => ({ id: r.operation, status: 'confirmed' })),
    ).complete,
    true,
  );
});
test('queue rejection and missing operations stay visible', () => {
  assert.equal(
    programmeDelivery([{ room: 2, error: 'offline' }], []).failed[0].error,
    'offline',
  );
  assert.equal(programmeDelivery(results, []).failed.length, 2);
  assert.equal(programmeDelivery([], []).complete, false);
});
