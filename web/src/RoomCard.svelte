<script>
  import { request } from './api.js';
  import { roomControlDevice } from './rooms.js';
  import { roomControls, syncControls, controlRequest } from './controls.js';
  import Icon from './Icon.svelte';
  import RoomDevices from './RoomDevices.svelte';
  // Each card owns its unsent edits; polling cannot silently overwrite them.
  export let room,
    connected = false;
  export let onReload = async () => {};
  export let onLogs = () => {};
  export let onProgramme = () => {};
  let controls = roomControls(
      roomControlDevice(room) || { address: '', valid: false },
    ),
    busy = false,
    notice = '';
  $: device = roomControlDevice(room);
  // The room is stable even when a newly paired wall thermostat becomes its controller.
  $: if (device)
    controls = syncControls({ ...controls, address: device.address }, device);
  const temperature = (value) =>
    value == null ? '—' : Number(value).toFixed(1);
  async function apply(resume = false) {
    busy = true;
    notice = '';
    try {
      await request(`devices/${device.address}`, {
        method: 'POST',
        body: resume ? { kind: 'resume' } : controlRequest(controls),
      });
      controls = roomControls(device);
      notice = 'Queued · see Activity for confirmation.';
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
</script>

<section class="room-card compact-room" aria-label={room.name}>
  <div class="room-title">
    <h2>{room.name}</h2>
    <span>{room.valves} valve{room.valves === 1 ? '' : 's'}</span>
    <button
      class="room-programme"
      aria-label={`Edit ${room.name} programme`}
      title="Edit programme"
      disabled={!room.controller}
      onclick={onProgramme}
    >
      <Icon name="schedule" size={16} />
    </button>
  </div>
  <div class="room-reading">
    <strong>{temperature(room.actual)}<small>°C</small></strong>
    <div>
      {#if room.actual == null || room.valves > 1 || room.controller?.type === 3}<span>
          {room.measurement}
        </span>{/if}
      {#if controls.tempEdited || controls.modeEdited}<b>
          {room.targetMixed
            ? 'Targets differ'
            : room.target == null
              ? 'Target unavailable'
              : `Reported ${temperature(room.target)}° · ${room.mode}`}
        </b>{/if}
    </div>
  </div>
  {#if room.targetMixed || room.scheduleMixed}<p class="selection-notice">
      Valve settings differ. Changes apply to the whole room.
    </p>{/if}
  {#if room.members.some((unit) => unit.batteryLow || unit.linkError || unit.deviceError)}<p
      class="room-warning"
    >
      {room.members.some((unit) => unit.batteryLow)
        ? 'Low battery · check valve details'
        : 'Device warning · check valve details'}
    </p>{/if}
  {#if device}<div class="room-quick-controls" aria-label="Room control">
      <label>
        Target °C<input
          type="number"
          aria-label="Target temperature"
          min="5"
          max="30"
          step="0.5"
          value={controls.temperature ?? ''}
          disabled={busy || !device.valid}
          oninput={(event) =>
            (controls = {
              ...controls,
              temperature:
                event.target.value === '' ? null : Number(event.target.value),
              tempEdited: true,
            })}
        />
      </label>
      <label>
        Heating mode<select
          aria-label="Heating mode"
          disabled={busy || !device.valid}
          value={controls.mode}
          onchange={(event) =>
            (controls = {
              ...controls,
              mode: event.target.value,
              modeEdited: true,
            })}
        >
          <option value="auto">
            {device.valid ? 'Auto' : 'Unavailable'}
          </option><option value="manual"> Manual </option><option
            value="boost"
          >
            Boost
          </option>
        </select>
      </label>
      <button
        class="primary"
        disabled={busy ||
          !connected ||
          !device.valid ||
          controls.conflict ||
          (!controls.tempEdited && !controls.modeEdited)}
        onclick={() => apply()}
      >
        {controls.modeEdited && controls.mode === 'auto' && !controls.tempEdited
          ? 'Resume'
          : 'Apply'}
      </button>
    </div>
  {/if}
  {#if controls.conflict}<div class="notice" role="alert">
      The Cube target or mode changed while you were editing. <button
        class="text-button"
        onclick={() => (controls = roomControls(device))}
      >
        Use latest values
      </button>
    </div>{/if}
  {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  <details class="valve-details">
    <summary>
      Valve details · {room.reported}/{room.members.length} valid Cube records
    </summary><RoomDevices members={room.members} showLogs={onLogs} />
  </details>
  {#if ['manual', 'boost', 'holiday'].includes(room.mode) && !(controls.modeEdited && controls.mode === 'auto' && !controls.tempEdited)}<div
      class="room-card-bottom"
    >
      <button
        class="text-button"
        disabled={busy || !connected}
        onclick={() => apply(true)}
      >
        Resume programme now
      </button>
    </div>{/if}
</section>
