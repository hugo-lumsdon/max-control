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
