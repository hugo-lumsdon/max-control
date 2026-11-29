<script>
  import { request } from './api.js';
  // A preset changes only the unsent editor draft. Saving never applies it to rooms.
  export let presets = [],
    schedule = [],
    disabled = false;
  export let onLoad = () => false;
  export let onReload = async () => {};
  let selected = '',
    name = '',
    busy = false,
    notice = '',
    panel;
  $: preset = presets.find((item) => item.id === selected);
  async function save(update = false) {
    busy = true;
    notice = '';
    try {
      const saved = await request('presets', {
        method: 'POST',
        body: {
          id: update ? selected : '',
          name: name.trim(),
          schedule: structuredClone(schedule),
        },
      });
      selected = saved.id;
      name = saved.name;
      notice = 'Preset saved.';
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
  async function remove() {
    busy = true;
    notice = '';
    try {
      await request('presets/' + selected, { method: 'DELETE' });
      selected = '';
      name = '';
      notice = 'Preset deleted.';
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
</script>

<details class="preset-menu" bind:this={panel}>
  <summary>Presets</summary>
  <div class="preset-panel">
    <label for="saved-preset">Saved preset</label>
    <select
      id="saved-preset"
      value={selected}
      disabled={busy}
      onchange={(event) => {
        selected = event.target.value;
        name = presets.find((item) => item.id === selected)?.name || '';
        notice = '';
      }}
    >
      <option value="">Choose a preset</option>{#each presets as item}<option
          value={item.id}
        >
          {item.name}
        </option>{/each}
    </select>
    <div class="preset-actions">
      <button
        class="primary"
        disabled={disabled || busy || !preset}
        onclick={() => {
          if (onLoad(preset)) panel.open = false;
        }}
      >
        Load into editor
      </button><button
        class="text-button"
        disabled={busy || !preset}
        onclick={remove}
      >
        Delete preset
      </button>
    </div>
    <hr />
    <label for="preset-name">Preset name</label><input
      id="preset-name"
      maxlength="80"
      bind:value={name}
      placeholder="e.g. Working from home"
      disabled={busy}
    />
    <div class="preset-actions">
      <button
        class="primary"
        disabled={disabled || busy || !name.trim() || schedule.length !== 7}
        onclick={() => save(false)}
      >
        Save as new preset
      </button>{#if preset}<button
          class="secondary"
          disabled={disabled || busy || !name.trim() || schedule.length !== 7}
          onclick={() => save(true)}
        >
          Update preset
        </button>{/if}
    </div>
    <p class="hint">
      Load to preview and edit, then choose rooms and apply. Examples use 21°C
      for heating and 16°C otherwise.
    </p>
    {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  </div>
</details>
