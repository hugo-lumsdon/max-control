<script>
  import ReadingAge from './ReadingAge.svelte';
  import Icon from './Icon.svelte';
  import { request } from './api.js';
  import { roomControlDevice } from './rooms.js';
  import { roomControls, syncControls, controlRequest } from './controls.js';
  import { roomValue } from './room-table.js';
  import ModeToggle from './ModeToggle.svelte';
  import RoomDevices from './RoomDevices.svelte';
  import BoostTimer from './BoostTimer.svelte';
  export let floor = 'Other rooms';
  export let room,
    columns = [],
    connected = false,
    drafts = new Map(),
    operations = [];
  export let onReload = async () => {},
    onLogs = () => {},
    onProgramme = () => {};
  let controls =
      drafts.get(room.id) ||
      roomControls(roomControlDevice(room) || { address: '', valid: false }),
    expanded = false,
    busy = false,
    notice = '';
  $: device = roomControlDevice(room);
  $: if (device)
    controls = syncControls({ ...controls, address: device.address }, device);
  $: drafts.set(room.id, controls);
  $: edited = controls.tempEdited || controls.modeEdited;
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
  const temperature = (value) =>
    value == null ? '—' : `${Number(value).toFixed(1)}°`;
</script>

<tr>
  {#each columns as column}
    {#if column.key === 'name'}<th scope="row">
        <div class="table-room-name">
          <button
            class="text-button"
            aria-label={`View ${room.name} details`}
            aria-expanded={expanded}
            onclick={() => (expanded = !expanded)}
          >
            {room.name}
          </button><button
            class="room-programme"
            aria-label={`Edit ${room.name} programme`}
            onclick={onProgramme}
          >
            <Icon name="schedule" size={14} />
          </button>
        </div>
        <small>
          {room.valves} valve{room.valves === 1 ? '' : 's'}
        </small>
      </th>
    {:else}<td title={String(roomValue(room, column.key) ?? '')}>
        {#if column.key === 'floor'}{floor}
        {:else if column.key === 'actual'}{temperature(room.actual)}
          {#if room.actual != null}<ReadingAge
              timestamp={room.actualUpdated}
            />{/if}
        {:else if column.key === 'target'}{#if device}<div
              class="temperature-input"
            >
              <input
                type="number"
                aria-label={`Target temperature for ${room.name}`}
                value={controls.temperature ?? ''}
                min="5"
                max="30"
                step="0.5"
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
            </div>{:else}—{/if}
        {:else if column.key === 'mode'}<ModeToggle
            value={device?.valid ? controls.mode : ''}
            disabled={busy || !device?.valid}
            onChange={(mode) =>
              (controls = { ...controls, mode, modeEdited: true })}
          />
        {:else if column.key === 'actions'}<div class="table-actions">
            {#if edited}<button
                class="primary"
                disabled={busy ||
                  !connected ||
                  !device?.valid ||
                  controls.conflict}
                onclick={() => apply()}
              >
                Set
              </button>{/if}<button
              class="secondary"
              disabled={busy ||
                !connected ||
                !device?.valid ||
                edited ||
                room.mode === 'boost'}
              onclick={() => apply(true)}
            >
              Boost
            </button>
          </div>
        {:else if column.key === 'status'}<span>
            {roomValue(room, 'status')}
          </span>{#each room.members.filter((unit) => unit.type <= 2) as unit}<BoostTimer
              {unit}
              {operations}
            />{/each}{#if controls.conflict}<button
              class="text-button"
              onclick={() => (controls = roomControls(device))}
            >
              Use latest values
            </button>{/if}{#if notice}<span role="status" title={notice}>
              {notice}
            </span>{/if}
        {:else}{roomValue(room, column.key)}{/if}
      </td>{/if}
  {/each}
</tr>
{#if expanded}<tr class="table-valve-details">
    <td colspan={columns.length}>
      <RoomDevices members={room.members} {operations} showLogs={onLogs} />
    </td>
  </tr>{/if}
