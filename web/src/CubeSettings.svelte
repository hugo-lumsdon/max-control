<script>
  import { request } from './api.js';
  export let state;
  export let onReload = async () => {};
  const zones = ['Europe/London', 'Europe/Berlin', 'UTC'];
  let timezone = zones.includes(state.detectedTimezone)
    ? state.detectedTimezone
    : 'Europe/London';
  let override = state.timezoneOverride || '';
  let mode = state.connectionMode || 'auto';
  let address = state.address || '';
  let serial = state.expectedSerial || state.serial || '';
  let discovered = [],
    notice = '',
    busy = false;

  async function perform(action, values) {
    busy = true;
    notice = '';
    try {
      await request('settings', {
        method: 'POST',
        body: { action, ...values },
      });
      notice =
        action === 'cube-timezone'
          ? 'Clock change queued. See Activity for confirmation.'
          : 'Settings saved.';
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
  async function discover() {
    busy = true;
    notice = '';
    try {
      discovered = await request('discovery', { method: 'POST', body: {} });
      if (!discovered.length)
        notice =
          'No Cube found on this LAN. You can enter its address manually.';
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="page-heading"><h1>Cube settings</h1></div>
<div class="settings-grid">
  <section class="system-panel">
    <h2>Connection</h2>
    <dl>
      <div>
        <dt>Current address</dt>
        <dd>{state.address || 'Not discovered'}</dd>
      </div>
      <div>
        <dt>Cube serial</dt>
        <dd>{state.serial || 'Not connected'}</dd>
      </div>
      <div>
        <dt>Status</dt>
        <dd>{state.connected ? 'Connected' : 'Offline'}</dd>
      </div>
    </dl>
    <div class="network-form">
      <label for="connection-mode">Find the Cube</label>
      <select id="connection-mode" bind:value={mode} disabled={busy}>
        <option value="auto">Automatic discovery</option>
        <option value="manual">Manual IP or hostname</option>
      </select>
      {#if mode === 'manual'}
        <label for="cube-address">IP address or hostname</label>
        <input
          id="cube-address"
          bind:value={address}
          placeholder="192.0.2.10:62910"
          disabled={busy}
        />
      {:else}
        <p class="hint">
          Finds the same physical Cube again if DHCP changes its address.
          Discovery normally works within one LAN.
        </p>
      {/if}
      <button class="secondary" disabled={busy} onclick={discover}>
        Find Cubes
      </button>
      <button
        class="primary"
        disabled={busy || state.demo}
        onclick={() => perform('connection', { mode, address, serial })}
      >
        Save connection
      </button>
      {#if discovered.length}
        <div class="discovered-cubes">
          {#each discovered as cube}<button
              class="secondary"
              onclick={() => {
                serial = cube.serial;
                address = cube.address;
                notice = 'Selected ' + serial + '. Save connection to use it.';
              }}
            >
              <strong>{cube.serial}</strong><small>{cube.address}</small>
            </button>{/each}
        </div>
      {/if}
    </div>
    <details class="override-settings">
      <summary>Cube DHCP / static addressing</summary>
      <p class="hint">
        Automatic discovery above changes how this app finds the Cube. It does
        not change the Cube’s own DHCP configuration.
      </p>
      <p class="hint">
        Direct DHCP/static writes are not enabled: the original-firmware write
        format has not yet been verified. A DHCP reservation on your router
        provides a fixed address without changing the Cube.
      </p>
    </details>
  </section>
  <section class="system-panel">
    <h2>Clock &amp; timezone</h2>
    <dl>
      <div>
        <dt>Reported Cube time</dt>
        <dd>{state.cubeTime?.replace('T', ' ') || 'Not reported'}</dd>
      </div>
      <div>
        <dt>Detected timezone</dt>
        <dd>{state.detectedTimezone || 'Not recognised'}</dd>
      </div>
      <div>
        <dt>Used by app</dt>
        <dd>{state.cubeTimezone || 'Unknown'}</dd>
      </div>
    </dl>
    <label for="cube-zone">Timezone on the Cube</label>
    <select id="cube-zone" bind:value={timezone} disabled={busy}>
      {#each zones as zone}<option value={zone}>{zone}</option>{/each}
    </select>
    <p class="hint">
      Writes the Cube’s timezone, daylight-saving rules and current time. Weekly
      times remain local clock times.
    </p>
    <button
      class="primary"
      disabled={busy || !state.connected || !!state.timezoneOverride}
      onclick={() => perform('cube-timezone', { timezone })}
    >
      Save Cube clock
    </button>
    {#if state.timezoneOverride}<p class="validation">
        Clear the app override before changing the Cube clock.
      </p>{/if}
    <details class="override-settings">
      <summary>App timezone override</summary>
      <p class="hint">
        For unusual configurations. Changes the app’s clock interpretation; it
        does not change the Cube.
      </p>
      <label for="override-zone">IANA timezone; blank uses detection</label>
      <input
        id="override-zone"
        bind:value={override}
        placeholder="Automatic detection"
      />
      <button
        class="secondary"
        disabled={busy}
        onclick={() => perform('timezone-override', { timezone: override })}
      >
        Save override
      </button>
    </details>
    <p class="hint">
      Settings, logs, backups and command history are saved locally. <a
        href="/api/backup"
      >
        Download backup
      </a>
    </p>
  </section>
</div>
{#if notice}<div class="notice" role="status">{notice}</div>{/if}
