import { test } from 'node:test';
import assert from 'node:assert/strict';
import { historyPath, historyDomain, historyTicks } from './history.js';
const x = (v) => v,
  y = (v) => v;
test('measured history breaks on missing values and recording gaps', () => {
  const points = [
    { at: 0, actual: 20 },
    { at: 60, actual: null },
    { at: 120, actual: 21 },
    { at: 600, actual: 22 },
  ];
  assert.equal(
    historyPath(points, 'actual', x, y, 60),
    'M0,20 M120,21 M600,22',
  );
});
test('targets stay stepped and their gaps are independent of measurements', () => {
  const points = [
    { at: 0, actual: null, target: 18 },
    { at: 60, actual: 21, target: 22 },
    { at: 120, actual: 21, target: null },
    { at: 180, actual: 21, target: 19 },
  ];
  assert.equal(
    historyPath(points, 'target', x, y, 60, true),
    'M0,18 H60 V22 M180,19',
  );
  assert.equal(
    historyPath([{ at: 0, actual: 20, offline: true }], 'actual', x, y, 60),
    '',
  );
});
test('domain follows selected series without treating missing values as zero', () => {
  const p = [
    { actual: 20, target: 16 },
    { actual: null, target: 22 },
  ];
  assert.deepEqual(historyDomain(p, 'actual'), [19, 23]);
  assert.deepEqual(historyDomain(p, 'both'), [15, 23]);
  assert.deepEqual(historyDomain([], 'both'), [14, 24]);
});

test('axis labels use exact integer ticks rather than rounding fractional positions', () => {
  assert.deepEqual(historyTicks([17, 22]), [17, 18, 19, 20, 21, 22]);
});
