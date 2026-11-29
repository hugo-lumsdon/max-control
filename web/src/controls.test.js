import test from 'node:test';
import assert from 'node:assert/strict';
import { roomControls, syncControls, controlRequest } from './controls.js';
const device = { address: '123456', valid: true, target: 19, mode: 'auto' };
test('untouched controls track new target and mode', () => {
  const controls = syncControls(roomControls(device), {
    ...device,
    target: 23,
    mode: 'manual',
  });
  assert.equal(controls.temperature, 23);
  assert.equal(controls.mode, 'manual');
  assert.equal(controls.conflict, false);
});
test('mode-only Auto resumes without stale temperature', () => {
  const controls = {
    ...roomControls({ ...device, target: 16, mode: 'holiday' }),
    mode: 'auto',
    modeEdited: true,
  };
  assert.deepEqual(controlRequest(controls), { kind: 'resume' });
});
test('concurrent Cube changes block stale edits', () => {
  const edited = { ...roomControls(device), temperature: 20, tempEdited: true };
  const controls = syncControls(edited, { ...device, target: 23 });
  assert.equal(controls.temperature, 20);
  assert.equal(controls.conflict, true);
  assert.throws(() => controlRequest(controls), /Cube target changed/);
});
test('missing status never becomes an invented 20-degree target', () => {
  const controls = roomControls({ ...device, valid: false, target: null });
  assert.equal(controls.temperature, null);
  assert.throws(
    () => controlRequest({ ...controls, mode: 'manual' }),
    /Choose a target/,
  );
});
test('explicit Auto temperature stays distinct from resume', () => {
  assert.deepEqual(
    controlRequest({
      ...roomControls(device),
      temperature: 21,
      tempEdited: true,
    }),
    { kind: 'setpoint', temperature: 21, mode: 'auto' },
  );
});

test('mode-only manual preserves the current target at backend execution', () => {
  assert.deepEqual(
    controlRequest({
      ...roomControls(device),
      mode: 'manual',
      modeEdited: true,
    }),
    { kind: 'mode', mode: 'manual' },
  );
});
