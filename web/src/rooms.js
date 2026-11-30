// A Cube room is the control boundary. Members are hardware observations, not
// separate schedule destinations. The backend delivers that one programme to
// every member individually; target and mode commands address the room.
// Cards and table share warning categories without conflating radio, command
// and measurement status or implying a mechanical fault from a Cube error.
export function roomWarnings(room) {
  return [
    room.members.some((unit) => unit.batteryLow) ? 'Low battery' : '',
    room.members.some((unit) => unit.linkError) ? 'Radio link error' : '',
    room.members.some((unit) => unit.deviceError) ? 'Cube command error' : '',
    room.reported < room.members.length ? 'Status incomplete' : '',
    room.targetMixed || room.scheduleMixed ? 'Settings differ' : '',
  ].filter(Boolean);
}

export function buildRooms(rooms, devices) {
  return rooms.map((room) => {
    const members = devices.filter(
      (device) =>
        device.roomId === room.id && device.type >= 1 && device.type <= 3,
    );
    const controller =
      members.find((device) => device.type === 3) || members[0];
    const valid = members.filter((device) => device.valid);
    const wall = valid.find(
      (device) => device.type === 3 && device.actual != null,
    );
    const readings = valid.filter((device) => device.actual != null);
    const targets = [
      ...new Set(
        valid
          .filter((device) => device.target != null)
          .map((device) => device.target),
      ),
    ];
    const modes = [
      ...new Set(valid.map((device) => device.mode).filter(Boolean)),
    ];
    // An average is only as recent as its oldest contributing observation.
    const sources = wall ? [wall] : readings;
    const observed = sources.map((device) => Date.parse(device.actualUpdated));
    return {
      ...room,
      members,
      controller,
      actual:
        wall?.actual ??
        (readings.length
          ? readings.reduce((sum, device) => sum + device.actual, 0) /
            readings.length
          : null),
      actualUpdated:
        observed.length && observed.every(Number.isFinite)
          ? new Date(Math.min(...observed)).toISOString()
          : null,
      measurement: wall
        ? 'Wall thermostat'
        : readings.length > 1
          ? `Average of ${readings.length} valve readings`
          : readings.length
            ? members.filter((device) => device.type !== 3).length > 1
              ? `1 of ${members.filter((device) => device.type !== 3).length} valve temperatures available`
              : 'Last reported temperature'
            : 'No measurement reported',
      targetDifference: members
        .filter((device) => device.targetDiffers)
        .map(
          (device) =>
            `${device.address}: reported ${device.target}°C; programme ${device.scheduledTarget}°C`,
        )
        .join(' · '),
      scheduledTarget:
        members.length &&
        members.every(
          (device) =>
            device.scheduledTarget != null &&
            device.scheduledTarget === members[0].scheduledTarget,
        )
          ? members[0].scheduledTarget
          : null,
      target: targets.length === 1 ? targets[0] : null,
      mode: modes.length === 1 ? modes[0] : '',
      targetMixed: targets.length > 1 || modes.length > 1,
      scheduleMixed: members.some(
        (device) =>
          JSON.stringify(device.schedule) !==
          JSON.stringify(controller?.schedule),
      ),
      valves: members.filter((device) => device.type !== 3).length,
      reported: valid.length,
    };
  });
}
export function roomControlDevice(room) {
  return room?.controller
    ? {
        ...room.controller,
        valid: room.reported > 0,
        target: room.target,
        mode: room.mode,
      }
    : undefined;
}
