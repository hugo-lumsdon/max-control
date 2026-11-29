import test from 'node:test';
import assert from 'node:assert/strict';
import { createLayerTracker, replaceDays } from './schedule.js';
const week = () =>
  Array.from({ length: 7 }, () => [{ until: 1440, temperature: 20 }]);
test('make Wednesday match Monday without overwriting other days', () => {
  const original = week();
  original[4][0].temperature = 22;
  original[3][0].temperature = 18;
  const next = replaceDays(original, [4], original[2]);
  assert.deepEqual(next[4], original[2]);
  assert.equal(next[3][0].temperature, 18);
  assert.equal(original[4][0].temperature, 22);
  next[4][0].temperature = 25;
  assert.equal(next[2][0].temperature, 20);
});
test('revert just selected days to the loaded baseline', () => {
  const baseline = week(),
    edited = week();
  edited[4][0].temperature = 22;
  edited[3][0].temperature = 18;
  const next = replaceDays(edited, [4], baseline[4]);
  assert.deepEqual(next[4], baseline[4]);
  assert.equal(next[3][0].temperature, 18);
});
test('unchanged programmes keep their colour when Monday splits off', () => {
  const layers = createLayerTracker(),
    original = week();
  const colour = layers(original)[0].colour;
  const edited = replaceDays(original, [2], [{ until: 1440, temperature: 23 }]);
  const split = layers(edited);
  assert.equal(split.find((layer) => layer.days.includes(3)).colour, colour);
  assert.notEqual(split.find((layer) => layer.days.includes(2)).colour, colour);
  assert.equal(layers(original)[0].colour, colour);
});

test('point names round-trip as metadata and never enter native commands or equality', async () => {
  const { namedWeek, nativeWeek, pointNames, sameDay } =
    await import('./schedule.js');
  const wire = [
    [
      { until: 720, temperature: 21 },
      { until: 1440, temperature: 16 },
    ],
  ];
  const named = namedWeek(wire, [['Morning', 'Evening']]);
  assert.equal(named[0][0].name, 'Morning');
  assert.deepEqual(pointNames(named), [['Morning', 'Evening']]);
  assert.deepEqual(nativeWeek(named), wire);
  assert.ok(sameDay(named[0], wire[0]));
  named[0][0].name = 'Changed';
  assert.equal(wire[0][0].name, undefined);
  const readback = [
    [
      { until: 360, temperature: 21 },
      { until: 720, temperature: 21 },
      { until: 1440, temperature: 16 },
    ],
  ];
  const restored = namedWeek(readback, [['Morning', 'Evening']], wire);
  assert.equal(restored[0][0].name, 'Morning');
  assert.equal(restored[0][1].name, undefined);
  assert.equal(restored[0][2].name, 'Evening');
});
