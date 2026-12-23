<script>
  import { onMount } from 'svelte';
  import { request } from './api.js';
  export let state;
  export let onReload = async () => {};
  export let recoveryOnly = false;
  let room = state.pairing?.roomId ?? state.rooms[0]?.id ?? 0,
    roomName = state.pairing?.roomName || '',
    name = state.pairing?.name || '',
    busy = false,
    error = '',
    now = Date.now();
  $: pairing = state.pairing;
  $: active = ['listening', 'configuring', 'verifying'].includes(
    pairing?.status,
  );
  $: recovery =
    !!pairing?.device &&
    ['incomplete', 'interrupted', 'unverified'].includes(pairing.status);
  $: locked = busy || active || (recovery && pairing.setupStarted);
  $: remaining = pairing?.until
    ? Math.max(0, Math.ceil((new Date(pairing.until).getTime() - now) / 1000))
    : 0;
  onMount(() => {
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  async function perform(action) {
    busy = true;
    error = '';
    try {
      await request('pairing', {
        method: 'POST',
        body: {
          action,
          roomId: Number(room),
          roomName: roomName.trim(),
          name: name.trim(),
        },
      });
      await onReload();
    } catch (failure) {
      error = failure.message;
    } finally {
      busy = false;
    }
  }
</script>

{#if !recoveryOnly || pairing?.recoveryAddress}
  <section class="system-panel pairing-panel">
    {#if !recoveryOnly}
      <h2>Add a device</h2>
      <p>
        Pair one radiator valve, wall thermostat or window contact at a time.
      </p>
      <div class="pairing-form">
        <label for="pairing-name">Device name</label><input
          id="pairing-name"
          maxlength="80"
          bind:value={name}
          disabled={locked}
          placeholder="e.g. Second radiator"
        />
        <label for="pairing-room">Room</label><select
          id="pairing-room"
          bind:value={room}
          disabled={locked}
        >
          {#each state.rooms as item}<option value={item.id}>
              {item.name}
            </option>{/each}<option value={0}>New room…</option>
        </select>
        {#if Number(room) === 0}<label for="pairing-room-name">
            New room name
          </label><input
            id="pairing-room-name"
            maxlength="80"
            bind:value={roomName}
            disabled={locked}
          />{/if}
      </div>
      <p class="hint">
        Start the 60-second window, then put the device into pairing mode using
        its Boost/OK button (see its manual). Normal heating writes pause during
        setup. Existing room programmes are copied to a new valve; a new room
        keeps the device’s programme until you apply one.
      </p>
      <button
        class="primary"
        disabled={busy ||
          active ||
          recovery ||
          !state.connected ||
          !name.trim() ||
          (Number(room) === 0 && !roomName.trim()) ||
          state.duty >= 80}
        onclick={() => perform('start')}
      >
        Start pairing
      </button>
      {#if state.duty >= 80}<p class="hint">
          Wait until radio allowance usage is below 80% before pairing.
        </p>{/if}
    {/if}
    {#if pairing}
      <div class="pairing-status" role="status">
        <h3>
          {pairing.status === 'listening'
            ? `Listening · ${remaining}s remaining`
            : pairing.status === 'configuring'
              ? 'Setting up device'
              : pairing.status === 'verifying'
                ? 'Verifying setup'
                : pairing.status === 'paired' || pairing.status === 'simulated'
                  ? 'Device added'
                  : pairing.status === 'cancelled'
                    ? 'Pairing cancelled'
                    : pairing.status === 'not-found'
                      ? 'No device found'
                      : 'Setup needs attention'}
        </h3>
        <p>{pairing.detail}</p>
        {#if pairing.device}<p>
            {pairing.device.name} · {pairing.device.serial} · {pairing.device
              .address}
          </p>{/if}
        {#if pairing.status === 'listening'}<button
            class="secondary"
            disabled={busy}
            onclick={() => perform('cancel')}
          >
            Cancel pairing
          </button>{/if}
        {#if pairing.device && ['incomplete', 'interrupted', 'unverified'].includes(pairing.status)}<button
            class="secondary"
            disabled={busy || !state.connected || state.duty >= 80}
            onclick={() => perform('retry')}
          >
            Retry device setup
          </button>{/if}
      </div>
    {/if}
    {#if error}<p class="validation" role="alert">{error}</p>{/if}
  </section>
{/if}

{#if !recoveryOnly}
  <details class="device-inventory">
    <summary>{state.devices.length} paired devices</summary>
    <div class="table-scroll">
      <table>
        <thead>
          <tr><th>Device</th><th>Type</th><th>Room</th><th>Address</th></tr>
        </thead><tbody>
          {#each state.devices as device}<tr>
              <td>{device.name || device.serial}</td><td>
                {device.type === 3
                  ? 'Wall thermostat'
                  : device.type === 4
                    ? 'Window contact'
                    : device.type === 5
                      ? 'Button'
                      : 'Radiator valve'}
              </td><td>
                {state.rooms.find((room) => room.id === device.roomId)?.name ||
                  'Unassigned'}
              </td><td><code>{device.address}</code></td>
            </tr>{/each}
        </tbody>
      </table>
    </div>
  </details>
{/if}
