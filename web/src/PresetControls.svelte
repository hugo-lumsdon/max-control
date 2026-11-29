<script>
  import { nativeWeek, pointNames } from './schedule.js';
  import { request } from './api.js';
  // Templates replace only checked days in the draft. Hardware writes remain
  // the responsibility of the explicit weekly Apply action.
  export let presets = [],
    schedule = [],
    disabled = false,
    selectedDays = [2];
  export let onLoad = () => false,
    onReload = async () => {};
  const kind = 'day';
  const days = ['Sat', 'Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri'];
  let selected = '',
    name = '',
    busy = false,
    notice = '',
    panel;
  $: choices = presets.filter((item) => (item.kind || 'week') === kind);
  $: preset = choices.find((item) => item.id === selected);
  $: periods = schedule[selectedDays[0]] || [];
  $: canSave =
    selectedDays.length > 0 &&
    periods.length > 0 &&
    selectedDays.every(
      (day) => JSON.stringify(schedule[day]) === JSON.stringify(periods),
    );
  $: selectionLabel = selectedDays.map((day) => days[day]).join(', ');
  async function save(update = false) {
    busy = true;
    notice = '';
    try {
      const saved = await request('presets', {
        method: 'POST',
        body: {
          id: update ? selected : '',
          name: name.trim(),
          kind,
          periods: nativeWeek([periods])[0],
          pointNames: pointNames([periods]),
        },
      });
      selected = saved.id;
      name = saved.name;
      notice = 'Day preset saved.';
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
      notice = 'Removed from the library.';
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
</script>

<details class="preset-menu" bind:this={panel}>
  <summary>Day presets</summary>
  <div class="preset-panel">
    <div class="preset-day-selection">
      <span>Selected: {selectionLabel || 'none'}</span><button
        class="secondary"
        onclick={() => (selectedDays = [2, 3, 4, 5, 6])}
      >
        Mon–Fri
      </button><button
        class="secondary"
        onclick={() => (selectedDays = [0, 1])}
      >
        Sat–Sun
      </button>
    </div>
    <label for={`saved-${kind}-preset`}> Day preset </label>
    <select
      id={`saved-${kind}-preset`}
      value={selected}
      disabled={busy}
      onchange={(event) => {
        selected = event.target.value;
        name = choices.find((item) => item.id === selected)?.name || '';
        notice = '';
      }}
    >
      <option value="">Choose…</option>{#each choices as item}<option
          value={item.id}
        >
          {item.name}
        </option>{/each}
    </select>
    <div class="preset-actions">
      <button
        class="primary"
        disabled={disabled || busy || !preset || !selectedDays.length}
        onclick={() => {
          if (onLoad(preset)) panel.open = false;
        }}
      >
        Apply to selected days
      </button><button
        class="text-button"
        disabled={busy || !preset}
        onclick={remove}
      >
        Delete preset
      </button>
    </div>
    <hr />
    <label for={`${kind}-preset-name`}> Day preset name </label><input
      id={`${kind}-preset-name`}
      maxlength="80"
      bind:value={name}
      placeholder="e.g. Morning & evening"
      disabled={busy}
    />
    <div class="preset-actions">
      <button
        class="primary"
        disabled={disabled || busy || !name.trim() || !canSave}
        onclick={() => save(false)}
      >
        Save day preset
      </button>{#if preset}<button
          class="secondary"
          disabled={disabled || busy || !name.trim() || !canSave}
          onclick={() => save(true)}
        >
          Update day preset
        </button>{/if}
    </div>
    <p class="hint">
      Apply a pattern to selected days. To save a day preset, select one day or
      days with matching patterns. Editing the draft never sends heating
      commands.
    </p>
    {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  </div>
</details>
