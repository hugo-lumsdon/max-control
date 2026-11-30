<script>
  import ReadingAge from './ReadingAge.svelte';
  import { request } from './api.js';
  import { roomControlDevice } from './rooms.js';
  import { roomControls, syncControls, controlRequest } from './controls.js';
  import { tabKeydown } from './tabs.js';
  import Icon from './Icon.svelte';
  import ModeToggle from './ModeToggle.svelte';
  import RoomValve from './RoomValve.svelte';
  import BoostTimer from './BoostTimer.svelte';
  export let room,
    connected = false,
    operations = [],
    drafts = new Map();
  export let onReload = async () => {},
    onLogs = () => {},
    onProgramme = () => {};
  export let onMoveStart = null,
    onMoveEnd = () => {},
    onMoveBefore = null;
  // Drafts belong to a room, not to its current presentation or controller.
  let controls =
      drafts.get(room.id) ||
      roomControls(roomControlDevice(room) || { address: '', valid: false }),
    busy = false,
    notice = '',
    tab = 'control';
  $: device = roomControlDevice(room);
  $: if (device)
    controls = syncControls({ ...controls, address: device.address }, device);
  $: drafts.set(room.id, controls);
  $: edited = controls.tempEdited || controls.modeEdited;
  $: warning = [
    room.members.some((unit) => unit.batteryLow) ? 'Low battery' : '',
    room.members.some((unit) => unit.linkError || unit.deviceError)
      ? 'Device warning'
      : '',
    room.targetMixed || room.scheduleMixed ? 'Settings differ' : '',
  ]
    .filter(Boolean)
    .join(' · ');
  $: valve =
    room.members.find((unit) => unit.address === tab) || room.members[0];
  const temperature = (value) =>
    value == null ? '—' : Number(value).toFixed(1);
  async function apply(boost = false) {
    busy = true;
    notice = '';
    try {
      await request(`devices/${device.address}`, {
        method: 'POST',
        body: boost
          ? { kind: 'mode', mode: 'boost' }
          : controlRequest(controls),
      });
      controls = roomControls(device);
      notice = 'Queued · see Activity';
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
  async function resume() {
    busy = true;
    notice = '';
    try {
      await request(`devices/${device.address}`, {
        method: 'POST',
        body: { kind: 'resume' },
      });
      controls = roomControls(device);
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
</script>

<section
  class="room-card compact-room"
  aria-label={room.name}
  ondragover={(event) => {
    if (onMoveBefore) event.preventDefault();
  }}
  ondrop={(event) => {
    if (onMoveBefore) {
      event.preventDefault();
      event.stopPropagation();
      onMoveBefore();
    }
  }}
>
  <div class="room-title">
    {#if onMoveStart}<button
        class="room-move-handle"
        draggable="true"
        aria-label={`Move ${room.name}`}
        title="Drag to reorder; Layout also has keyboard controls"
        ondragstart={(event) => {
          event.dataTransfer.effectAllowed = 'move';
          event.dataTransfer.setData('text/plain', String(room.id));
          onMoveStart();
        }}
        ondragend={onMoveEnd}
      >
        <Icon name="move" size={12} />
      </button>{/if}
    <h2 title={room.name}>{room.name}</h2>
    <span>{room.valves} valve{room.valves === 1 ? '' : 's'}</span><button
      class="room-programme"
      aria-label={`Edit ${room.name} programme`}
      title="Edit programme"
      disabled={!room.controller}
      onclick={onProgramme}
    >
      <Icon name="schedule" size={16} />
    </button>
  </div>
  <div class="room-card-content">
    {#if tab === 'control'}<div
        class="room-control-panel"
        role="tabpanel"
        tabindex="0"
        id={`room-${room.id}-control`}
        aria-labelledby={`room-${room.id}-control-tab`}
      >
        <div class="room-reading">
          <strong>{temperature(room.actual)}<small>°C</small></strong>
          <div class="room-health">
            {#if room.targetDifference}<span
                class="card-warning"
                title={room.targetDifference}
              >
                {room.scheduledTarget == null
                  ? 'Programme targets differ'
                  : `Programme ${room.scheduledTarget}°C · target differs`}
              </span>{/if}
            {#if room.actual != null}<ReadingAge
                timestamp={room.actualUpdated}
              />{/if}
            {#if !room.targetDifference && (room.actual == null || room.valves > 1)}<span
                title={room.measurement}
              >
                {room.measurement}
              </span>{/if}
            {#if warning}<span class="card-warning" title={warning}>
                {warning}
              </span>{/if}
          </div>
        </div>
        {#if device}<form
            class="room-quick-controls"
            onsubmit={(event) => {
              event.preventDefault();
              if (
                edited &&
                connected &&
                device.valid &&
                !busy &&
                !controls.conflict
              )
                apply();
            }}
          >
            <label class="target-label">
              Target
              <div class="temperature-input">
                <input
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
                        event.target.value === ''
                          ? null
                          : Number(event.target.value),
                      tempEdited: true,
                    })}
                /><span>°C</span>
              </div>
            </label>
            <div class="mode-field">
              <span>Mode</span><ModeToggle
                value={device.valid ? controls.mode : ''}
                disabled={busy || !device.valid}
                onChange={(mode) =>
                  (controls = { ...controls, mode, modeEdited: true })}
              />
            </div>
            <div class="room-set-slot">
              {#if edited}<button
                  class="primary"
                  type="submit"
                  disabled={busy ||
                    !connected ||
                    !device.valid ||
                    controls.conflict}
                >
                  Set
                </button>{/if}
            </div>
          </form>
          <div class="room-boost">
            <button
              class="secondary"
              disabled={busy ||
                !connected ||
                !device.valid ||
                room.mode === 'boost' ||
                edited}
              onclick={() => apply(true)}
            >
              Boost
            </button>
            {#if ['manual', 'boost', 'holiday'].includes(room.mode) || (room.mode === 'auto' && room.targetDifference)}<button
                class="text-button"
                disabled={busy || !connected}
                onclick={resume}
              >
                Resume programme now
              </button>{:else}<span>Temporary boost</span>{/if}
            {#each room.members.filter((unit) => unit.type <= 2 && unit.valid && unit.mode === 'boost') as unit}<BoostTimer
                {unit}
                {operations}
              />{/each}
          </div>{/if}
        <div class="room-action-status">
          {#if controls.conflict}<button
              class="text-button"
              title="The Cube target or mode changed while you were editing."
              onclick={() => (controls = roomControls(device))}
            >
              Use latest values
            </button>{:else if notice}<span role="status" title={notice}>
              {notice}
            </span>{:else if edited}<span>
              Reported {temperature(room.target)}°C · {room.mode ||
                'Unavailable'}
            </span>{:else if !device?.valid}<span>
              Control unavailable · check device details
            </span>{/if}
        </div>
      </div>{:else if valve}<div
        role="tabpanel"
        tabindex="0"
        id={`room-${room.id}-${valve.address}`}
        aria-labelledby={`room-${room.id}-${valve.address}-tab`}
      >
        <RoomValve unit={valve} {operations} {onLogs} />
      </div>{/if}
  </div>
  <div
    class="room-card-tabs"
    role="tablist"
    tabindex="-1"
    onkeydown={tabKeydown}
    aria-label={`${room.name} details`}
  >
    <button
      role="tab"
      id={`room-${room.id}-control-tab`}
      aria-controls={`room-${room.id}-control`}
      aria-selected={tab === 'control'}
      onclick={() => (tab = 'control')}
    >
      Control
    </button>
    {#each room.members as unit, index}<button
        role="tab"
        id={`room-${room.id}-${unit.address}-tab`}
        aria-controls={`room-${room.id}-${unit.address}`}
        aria-selected={tab === unit.address}
        onclick={() => (tab = unit.address)}
      >
        {room.members.length === 1
          ? 'Valve details'
          : unit.type === 3
            ? 'Wall thermostat'
            : `Valve ${index + 1}`}
      </button>{/each}
  </div>
</section>
