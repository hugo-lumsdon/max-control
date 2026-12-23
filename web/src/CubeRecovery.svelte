<script>
  import { request } from './api.js';
  export let state;
  export let onReload = async () => {};
  let busy = false,
    error = '';
  $: active = ['listening', 'configuring', 'verifying'].includes(
    state.pairing?.status,
  );
  async function recover(action, address) {
    busy = true;
    error = '';
    try {
      await request('recovery', { method: 'POST', body: { action, address } });
      await onReload();
    } catch (failure) {
      error = failure.message;
    } finally {
      busy = false;
    }
  }
</script>

<h2>Cube recovery</h2>
<p>
  {state.recovery?.detail ||
    'A complete healthy Cube configuration will be backed up automatically.'}
</p>
{#if state.recovery?.backupAt}
  <p class="hint">
    Last healthy backup: {new Date(state.recovery.backupAt).toLocaleString()}.
    Two configuration versions are kept locally; live temperatures and temporary
    overrides are excluded.
  </p>
  {#if state.recovery.status !== 'ready'}
    <p>
      Select one missing valve, then hold its Boost/OK button as described in
      its manual to enter pairing mode. The app checks its address and serial
      number before restoring its room and weekly programme in Auto. Do not
      reset the Cube.
    </p>
    <ul class="recovery-devices">
      {#each state.recovery.devices || [] as device}
        <li>
          <div>
            <strong>{device.room}</strong> · {device.name}<small>
              {device.serial} · {device.address}
            </small>
          </div>
          {#if device.present}<span>Restored</span>
          {:else}<button
              disabled={busy || active || !state.connected}
              onclick={() =>
                recover(device.paired ? 'programme' : 'pair', device.address)}
            >
              {device.paired ? 'Restore week' : 'Re-pair valve'}
            </button>{/if}
        </li>
      {/each}
    </ul>
  {/if}
{/if}
{#if error}<p role="alert" class="validation">{error}</p>{/if}

<style>
  .recovery-devices {
    list-style: none;
    padding: 0;
    margin: 1rem 0;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.5rem 0;
    border-bottom: 1px solid var(--border, #d8dce3);
  }
  small {
    display: block;
    font-size: 0.75rem;
    color: var(--muted, #475569);
    margin-top: 0.2rem;
  }
</style>
