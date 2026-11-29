<script>
  import { request } from './api.js';
  import { tabKeydown } from './tabs.js';
  // Future starts are app jobs; delivered Holiday expiry belongs to the thermostat.
  export let state, planner;
  export let onReload = async () => {};
  let tab = 'list',
    exceptionName = '',
    exceptionRooms = [],
    exceptionTemp = 16,
    startNow = true,
    exceptionStart = '',
    exceptionEnd = '',
    notice = '';

  const localDateTime = (d) => {
    const t = new Date(d.getTime() - d.getTimezoneOffset() * 60000);
    return t.toISOString().slice(0, 16);
  };
  const nextHalf = new Date(Math.ceil(Date.now() / 1800000) * 1800000);
  exceptionStart = localDateTime(nextHalf);
  exceptionEnd = localDateTime(new Date(nextHalf.getTime() + 86400000));

  const requestException = (path, body, method = 'POST') =>
    request(path, { method, body: method === 'DELETE' ? undefined : body });
  async function addException() {
    try {
      await requestException('exceptions', {
        name: exceptionName.trim(),
        rooms: exceptionRooms,
        temperature: exceptionTemp,
        start: startNow
          ? new Date(Math.floor(Date.now() / 60000) * 60000).toISOString()
          : new Date(exceptionStart).toISOString(),
        end: new Date(exceptionEnd).toISOString(),
        timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      });
      exceptionName = '';
      tab = 'list';
      notice =
        'Exception saved. MAX! Control will start it at the chosen time.';
      await onReload();
    } catch (e) {
      notice = e.message;
    }
  }
  async function cancelException(id) {
    try {
      await requestException('exceptions/' + id, null, 'DELETE');
      await onReload();
    } catch (e) {
      notice = e.message;
    }
  }
</script>

<div class="page-heading"><h1>Exceptions</h1></div>
<div
  class="body-tabs"
  role="tablist"
  tabindex="-1"
  onkeydown={tabKeydown}
  aria-label="Exception views"
>
  <button
    role="tab"
    id="exception-list-tab"
    aria-controls="exception-list-panel"
    aria-selected={tab === 'list'}
    onclick={() => (tab = 'list')}
  >
    Saved exceptions
  </button>
  <button
    role="tab"
    id="exception-new-tab"
    aria-controls="exception-new-panel"
    aria-selected={tab === 'new'}
    onclick={() => (tab = 'new')}
  >
    New exception
  </button>
</div>
{#if tab === 'list'}<div
    role="tabpanel"
    tabindex="0"
    id="exception-list-panel"
    aria-labelledby="exception-list-tab"
  >
    <div class="exception-list">
      {#each [...planner.exceptions].reverse() as ex}<section
          class="exception-card"
        >
          <div class="exception-top">
            <h2>{ex.name}</h2>
            <span class="pill">{ex.status}</span>
          </div>
          <div class="exception-temp">
            {ex.temperature}°<small>temporary target</small>
          </div>
          <p>
            {ex.rooms
              .map((id) => state.rooms.find((r) => r.id === id)?.name || id)
              .join(' · ')}
          </p>
          <div class="exception-dates">
            <span>
              {new Date(ex.start).toLocaleString([], {
                dateStyle: 'medium',
                timeStyle: 'short',
              })}
            </span><span>until</span><span>
              {new Date(ex.end).toLocaleString([], {
                dateStyle: 'medium',
                timeStyle: 'short',
              })}
            </span>
          </div>
          <p class="hint">
            {ex.detail ||
              'Waiting for its start time. MAX! Control must be running.'}
          </p>
          {#if ex.results?.some((r) => r.error)}<p class="validation">
              {ex.results
                .filter((r) => r.error)
                .map((r) => r.error)
                .join(' · ')}
            </p>{/if}{#if ex.status === 'scheduled'}<button
              class="secondary"
              onclick={() => cancelException(ex.id)}
            >
              Cancel exception
            </button>{/if}
        </section>{:else}<div class="empty">
          <h2>No exceptions</h2>
          <p>Weekly programmes remain active.</p>
        </div>{/each}
    </div>
  </div>{:else}<div
    role="tabpanel"
    tabindex="0"
    id="exception-new-panel"
    aria-labelledby="exception-new-tab"
  >
    <section class="form-panel exception-form">
      <h2>New exception</h2>
      <label for="exception-name">Name</label><input
        id="exception-name"
        placeholder="e.g. Weekend away"
        bind:value={exceptionName}
      /><label for="exception-temperature">Temporary temperature</label>
      <div class="exception-temperature-input">
        <input
          id="exception-temperature"
          type="number"
          min="5"
          max="30"
          step="0.5"
          bind:value={exceptionTemp}
        /><span>°C</span>
      </div>
      <label class="check-inline">
        <input type="checkbox" bind:checked={startNow} /> Start now
      </label>{#if !startNow}<label for="exception-start"> Start </label><input
          id="exception-start"
          type="datetime-local"
          step="60"
          bind:value={exceptionStart}
        />{/if}<label for="exception-end">End time</label><input
        id="exception-end"
        type="datetime-local"
        step="1800"
        bind:value={exceptionEnd}
      />
      <p class="hint">
        Keep the app running for future starts. Enter times in {Intl.DateTimeFormat().resolvedOptions()
          .timeZone}. MAX! Control converts the expiry to the Cube clock ({state.cubeTimezone ||
          'unknown'}). End on :00 or :30.
      </p>
      {#if planner.groups.length}<label for="exception-group">
          Use a group
        </label><select
          id="exception-group"
          onchange={(e) => {
            const g = planner.groups.find((g) => g.id === e.target.value);
            if (g) exceptionRooms = [...g.rooms];
          }}
        >
          <option value="">
            Select rooms below
          </option>{#each planner.groups as g}<option value={g.id}>
              {g.name}
            </option>{/each}
        </select>{/if}
      <div class="room-checks">
        {#each state.rooms as room}<label>
            <input
              type="checkbox"
              value={room.id}
              bind:group={exceptionRooms}
            /><span>{room.name}</span>
          </label>{/each}
      </div>
      <button
        class="primary wide"
        disabled={!exceptionName.trim() ||
          !exceptionRooms.length ||
          !exceptionEnd}
        onclick={addException}
      >
        Save exception
      </button>
      <p class="hint">
        Returning to Auto ends a manual hold. Overlapping exceptions for the
        same room are rejected. Submitted exceptions can be ended early using
        the room's Auto control.
      </p>
    </section>
  </div>{/if}
{#if notice}<div class="notice" role="status">{notice}</div>{/if}
