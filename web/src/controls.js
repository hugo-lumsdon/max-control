// Control drafts remember the observed baseline so external changes require explicit resolution.
export function roomControls(device) {
  return {
    address: device.address,
    temperature: device.valid ? (device.target ?? null) : null,
    mode: ['auto', 'manual', 'boost'].includes(device.mode)
      ? device.mode
      : 'auto',
    tempEdited: false,
    modeEdited: false,
    baseline: signature(device),
    conflict: false,
  };
}
const signature = (device) =>
  JSON.stringify([device.valid, device.target, device.mode]);
export function syncControls(controls, device) {
  if (!device || controls.address !== device.address) return controls;
  const changed = signature(device) !== controls.baseline;
  const edited = controls.tempEdited || controls.modeEdited;
  return {
    ...controls,
    temperature: controls.tempEdited
      ? controls.temperature
      : device.valid
        ? (device.target ?? null)
        : null,
    mode: controls.modeEdited
      ? controls.mode
      : ['auto', 'manual', 'boost'].includes(device.mode)
        ? device.mode
        : 'auto',
    conflict: controls.conflict || (edited && changed),
    baseline: edited ? controls.baseline : signature(device),
  };
}
export function controlRequest(controls) {
  if (controls.conflict)
    throw Error(
      'The Cube target changed. Use the latest values before applying.',
    );
  if (controls.mode === 'auto' && !controls.tempEdited)
    return { kind: 'resume' };
  if (
    !controls.tempEdited &&
    controls.modeEdited &&
    controls.temperature != null
  )
    return { kind: 'mode', mode: controls.mode };
  if (
    !Number.isFinite(controls.temperature) ||
    controls.temperature < 5 ||
    controls.temperature > 30 ||
    (controls.temperature * 2) % 1
  )
    throw Error('Choose a target in 0.5°C steps.');
  return {
    kind: 'setpoint',
    temperature: controls.temperature,
    mode: controls.mode,
  };
}
