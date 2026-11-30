<script>
  import { nativeWeek, pointNames } from './schedule.js';
  import { request } from './api.js';
  import { matchingRoomIds, programmeKey } from './programmes.js';
  export let presets = [],
    rooms = [],
    selectedId = '',
    sourceAddress = '',
    schedule = [],
    disabled = false;
  export let onLoad = () => false,
    onSource = () => false,
    onReload = async () => {},
    onSaved = () => {};
  let name = '',
    busy = false,
    notice = '',
    panel;
  $: selected = presets.find((item) => item.id === selectedId);
  $: source = rooms.find((room) => room.controller?.address === sourceAddress);
  $: isCustomSource =
    customRooms.some((room) => room.controller.address === sourceAddress) &&
    programmeKey(source?.controller?.schedule) === programmeKey(schedule);
  $: value = selected
    ? `week:${selected.id}`
    : isCustomSource
      ? sourceAddress
      : 'draft';
  // Unnamed hardware programmes remain accessible as Custom; they are never
  // turned into saved schedules or synthetic groups automatically.
  $: customRooms = rooms.filter(
    (room) =>
      room.controller &&
      !presets.some((item) =>
        matchingRoomIds([room], item.schedule).includes(room.id),
      ),
  );
  async function save(update) {
    busy = true;
    notice = '';
    try {
      const saved = await request('presets', {
        method: 'POST',
        body: {
          id: update ? selected.id : '',
          kind: 'week',
          name: name.trim(),
          schedule: nativeWeek(schedule),
          pointNames: pointNames(schedule),
        },
      });
      await onReload();
      onSaved(saved);
      notice = 'Weekly schedule saved. Apply sends it to the ticked rooms.';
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
      await request('presets/' + selected.id, { method: 'DELETE' });
      await onReload();
      onSaved({ id: '' });
      notice = 'Removed from the library. Room programmes are unchanged.';
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
</script>

<label for="weekly-schedule">Weekly schedule</label>
<select
  id="weekly-schedule"
  {value}
  disabled={disabled || busy}
  onchange={(event) => {
    const next = event.target.value;
    if (next === 'draft') return;
    const accepted = next.startsWith('week:')
      ? onLoad(presets.find((item) => item.id === next.slice(5)))
      : onSource(next);
    if (!accepted) event.target.value = value;
  }}
>
  {#if value === 'draft'}<option value="draft">
      Custom · Current draft
    </option>{/if}
  {#each presets as item}<option value={`week:${item.id}`}>
      {item.name}
    </option>{/each}
  {#if customRooms.length}<optgroup label="Custom room programmes">
      {#each customRooms as room}<option value={room.controller.address}>
          Custom · {room.name}
        </option>{/each}
    </optgroup>{/if}
</select>
<details class="preset-menu weekly-save" bind:this={panel}>
  <!-- Initialise before opening: the asynchronous toggle event can otherwise
       erase a name entered immediately after the panel becomes visible. -->
  <summary
    onclick={() => {
      if (!panel.open) {
        name = selected?.name || '';
        notice = '';
      }
    }}
  >
    Save…
  </summary>
  <div class="preset-panel">
    <label for="week-name">Weekly schedule name</label>
    <input
      id="week-name"
      bind:value={name}
      maxlength="80"
      placeholder="e.g. Home routine"
      disabled={busy}
    />
    <div class="preset-actions">
      {#if selected}<button
          class="primary"
          disabled={disabled || busy || !name.trim() || schedule.length !== 7}
          onclick={() => save(true)}
        >
          Save changes
        </button>{/if}
      <button
        class:primary={!selected}
        class:secondary={!!selected}
        disabled={disabled || busy || !name.trim() || schedule.length !== 7}
        onclick={() => save(false)}
      >
        Save as new…
      </button>
      {#if selected}<button
          class="text-button"
          disabled={disabled || busy}
          onclick={remove}
        >
          Delete saved week
        </button>{/if}
    </div>
    <p class="hint">
      Saves the complete week to the library. Use Apply to update the ticked
      rooms.
    </p>
    {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  </div>
</details>
