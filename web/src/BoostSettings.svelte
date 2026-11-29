<script>
  import { buildRooms } from './rooms.js';
  import { request } from './api.js';
  export let state;
  export let onReload = async () => {};
  let selected = '',
    minutes = 5,
    busy = false,
    notice = '',
    loaded = '';
  $: rooms = buildRooms(state.rooms, state.devices).filter(
    (room) => room.valves,
  );
  $: room = rooms.find((room) => String(room.id) === selected) || rooms[0];
  $: valves = room?.members.filter((unit) => unit.type <= 2) || [];
  // Polling updates reported values, but leaves an in-progress selection alone.
  $: if (room && loaded !== String(room.id)) {
    loaded = String(room.id);
    minutes = valves[0]?.boostMinutes || 5;
    notice = '';
  }
  $: pairing = ['listening', 'configuring', 'verifying'].includes(
    state.pairing?.status,
  );
  async function save() {
    busy = true;
    notice = '';
    try {
      await request(`devices/${room.controller.address}`, {
        method: 'POST',
        body: { kind: 'boost-config', durationMinutes: Number(minutes) },
      });
      notice = 'Queued · see Activity for valve readback confirmation.';
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
</script>

<section class="boost-settings">
  <h2>Boost duration</h2>
  <p class="hint">
    Saved on every radiator valve in the selected room. Boost returns
    automatically to the previous mode and temperature, even when this app is
    stopped.
  </p>
  <label for="boost-room">Room</label>
  <select
    disabled={busy}
    id="boost-room"
    value={room ? String(room.id) : ''}
    onchange={(event) => (selected = event.target.value)}
  >
    {#each rooms as room}<option value={String(room.id)}>
        {room.name}
      </option>{/each}
  </select>
  <label for="boost-duration">Duration</label>
  <select disabled={busy} id="boost-duration" bind:value={minutes}>
    {#each [5, 10, 15, 20, 25, 30, 60] as value}<option {value}>
        {value} minutes
      </option>{/each}
  </select>
  <button
    class="primary"
    disabled={busy ||
      pairing ||
      !state.connected ||
      !room ||
      valves.some((unit) => unit.boostMinutes == null)}
    onclick={save}
  >
    Save Boost duration
  </button>
  <p class="hint">
    Keeps each valve’s opening percentage, calibration and maintenance settings.
    Wall-thermostat button configuration is unchanged.
  </p>
  <div class="boost-reported">
    {#each valves as unit}<div>
        <span>{unit.name || unit.address}</span><strong>
          {unit.boostMinutes == null
            ? 'Not reported'
            : `${unit.boostMinutes} min`}
        </strong>
      </div>{/each}
  </div>
  <p class="hint">
    Countdowns are estimates from this app’s accepted command, not a timer
    reported by the Cube. Boost started elsewhere has no known start time.
  </p>
  {#if notice}<p class="notice" role="status">{notice}</p>{/if}
</section>
