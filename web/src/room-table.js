// Room values stay aggregated; hardware columns identify each member separately.
export const tableColumns = [
  ['name', 'Room', 150],
  ['actual', 'Measured', 76],
  ['target', 'Target', 94],
  ['mode', 'Mode', 110],
  ['status', 'Status', 110],
  ['actions', 'Actions', 105],
  ['floor', 'Section / floor', 150],
  ['valves', 'Valves', 80],
  ['measurement', 'Temperature source', 190],
  ['deviceName', 'Device name', 180],
  ['address', 'RF address', 140],
  ['serial', 'Serial', 150],
  ['type', 'Device type', 130],
  ['valveActual', 'Valve temperature', 170],
  ['valveTarget', 'Valve target', 150],
  ['valveMode', 'Valve mode', 150],
  ['valve', 'Valve opening', 130],
  ['batteryLow', 'Low battery', 120],
  ['linkError', 'Link error', 110],
  ['deviceError', 'Device error', 120],
  ['valid', 'Valid data', 110],
  ['comfort', 'Comfort °C', 110],
  ['eco', 'Eco °C', 100],
  ['boostMinutes', 'Boost minutes', 130],
  ['updated', 'Status received', 180],
  ['actualUpdated', 'Temperature received', 180],
  ['lastValid', 'Last valid status', 180],
  ['temperatureReported', 'Temperature in packet', 170],
  ['reportStatus', 'Report status', 200],
  ['rawFlags', 'Raw flags', 130],
  ['lastKnownActual', 'Last measured °C', 150],
  ['lastKnownTarget', 'Last target °C', 140],
  ['lastKnownMode', 'Last mode', 130],
  ['lastKnownValve', 'Last valve opening', 150],
  ['roomId', 'Room ID', 90],
].map(([key, label, width]) => ({ key, label, width }));
export const defaultColumns = [
  'name',
  'actual',
  'target',
  'mode',
  'status',
  'actions',
];
export function roomStatus(room) {
  return (
    [
      room.members.some((unit) => unit.batteryLow) ? 'Low battery' : '',
      room.reported < room.members.length ||
      room.members.some((unit) => unit.linkError || unit.deviceError)
        ? 'Device warning'
        : '',
      room.targetMixed || room.scheduleMixed ? 'Settings differ' : '',
      room.targetDifference
        ? `Target differs · programme ${room.scheduledTarget ?? 'mixed'}°C`
        : '',
    ]
      .filter(Boolean)
      .join(' · ') || 'OK'
  );
}
export function roomValue(room, key) {
  if (key === 'status') return roomStatus(room);
  if (key === 'roomId') return room.id;
  if (
    ['name', 'actual', 'target', 'mode', 'valves', 'measurement'].includes(key)
  )
    return room[key];
  const field =
    {
      deviceName: 'name',
      valveActual: 'actual',
      valveTarget: 'target',
      valveMode: 'mode',
    }[key] || key;
  return room.members
    .map((unit) => {
      const raw = unit[field];
      const value =
        raw == null || raw === ''
          ? '—'
          : typeof raw === 'boolean'
            ? raw
              ? 'Yes'
              : 'No'
            : raw;
      return room.members.length > 1
        ? `${unit.address}: ${value}`
        : String(value);
    })
    .join('\n');
}
