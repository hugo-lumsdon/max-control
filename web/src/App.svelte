<script>
  import { nativeWeek, namedWeek as decorateWeek } from './schedule.js';
  import { tabKeydown } from './tabs.js';
  import { onMount } from 'svelte';
  import WeeklyScheduleControls from './WeeklyScheduleControls.svelte';
  import { programmeKey, matchingRoomIds } from './programmes.js';
  import CubeClock from './CubeClock.svelte';
  import PresetControls from './PresetControls.svelte';
  import Diagnostics from './Diagnostics.svelte';
  import TemperatureHistory from './TemperatureHistory.svelte';
  import WeeklyEditor from './WeeklyEditor.svelte';
  import CubeSettings from './CubeSettings.svelte';
  import Exceptions from './Exceptions.svelte';
  import RoomGroups from './RoomGroups.svelte';
  import RoomLayoutCards from './RoomLayoutCards.svelte';
  import RoomLayoutControls from './RoomLayoutControls.svelte';
  import {
    readRoomLayout,
    saveRoomLayout,
    orderedRooms,
  } from './room-layout.js';
  let roomLayout = { groups: [], order: [], placements: {} },
    layoutCube = '';
  $: if (state.serial && state.serial !== layoutCube) {
    roomDrafts.clear();
    layoutCube = state.serial;
    roomLayout = readRoomLayout(layoutCube);
  }
  function updateRoomLayout(value) {
    roomLayout = value;
    saveRoomLayout(layoutCube, value);
  }
  $: arrangedRooms = orderedRooms(roomViews, roomLayout);
  import RoomTable from './RoomTable.svelte';
  import { readRoomView, saveRoomView } from './room-view.js';
  let roomView = readRoomView();
  // Unsent room edits survive presentation changes, but are never stored on disk.
  const roomDrafts = new Map();
  $: saveRoomView(roomView);
  import { buildRooms } from './rooms.js';
  import { programmeDelivery } from './programme-delivery.js';
  import { request } from './api.js';
  import Icon from './Icon.svelte';

  let settingsTab = 'connection';
  $: pairingActive = ['listening', 'configuring', 'verifying'].includes(
    state.pairing?.status,
  );
  let roomTab = 'rooms',
    roomFilter = '',
    roomSearch = '';
  $: visibleRooms = arrangedRooms.filter(
    (room) =>
      (!roomFilter || String(room.id) === String(roomFilter)) &&
      room.name.toLowerCase().includes(roomSearch.toLowerCase()),
  );
  let logData = { entries: [], fileError: '', path: '' },
    logLevel = 'INFO',
    logSearch = '';
  const age = (s) => {
    if (!s) return 'Never';
    const sec = Math.max(0, Math.floor((now - new Date(s)) / 1000));
    return sec < 60
      ? sec + 's ago'
      : sec < 3600
        ? Math.floor(sec / 60) + 'm ago'
        : Math.floor(sec / 3600) + 'h ago';
  };
  async function checkCube() {
    try {
      await plannerRequest('refresh', {});
      notice = 'Cube poll queued.';
    } catch (e) {
      notice = e.message;
    }
  }
  function showDeviceLogs(address) {
    logSearch = address;
    logLevel = 'DEBUG';
    go('logs');
  }
  let graphHistory = [],
    graphDay = 2,
    graphPoint = 0,
    graphSelection = [2],
    graphLayers = [],
    baseline = [];
  let planner = { groups: [], exceptions: [] },
    applyRooms = [],
    weekId = '';
  $: weeklyPresets = (planner.presets || []).filter(
    (item) => item.kind !== 'day',
  );
  $: namedWeek = weeklyPresets.find((item) => item.id === weekId);
  let state = { rooms: [], devices: [], operations: [], connected: false },
    selected = null,
    page = 'schedules',
    error = '',
    notice = '',
    draft = [],
    editingAddress = '',
    busy = false,
    dirty = false,
    now = new Date();
  $: if (
    page === 'schedules' &&
    planner.presets &&
    draft.length === 0 &&
    thermostats.length > 0
  ) {
    loadSchedule(roomViews.find((room) => room.controller).controller);
    selected = roomViews.find((room) => room.controller).controller.address;
    applyRooms = initialRooms(
      draft,
      roomViews.find((room) => room.controller).controller.roomId,
    );
  }
  $: roomViews = buildRooms(state.rooms, state.devices);
  $: currentRoom = roomViews.find((room) =>
    room.members.some((member) => member.address === selected),
  );
  $: device = state.devices.find((d) => d.address === selected);
  $: thermostats = state.devices.filter((d) => d.type >= 1 && d.type <= 3);
  $: active = state.operations.filter((o) =>
    ['queued', 'sending'].includes(o.status),
  );
  const fmt = (n) => (n == null ? '—' : Number(n).toFixed(1));
  const localTime = (s) =>
    s
      ? new Date(s).toLocaleTimeString([], {
          hour: '2-digit',
          minute: '2-digit',
        })
      : 'Waiting';
  // Prevent slow, older responses from replacing newer state.
  let refreshPending,
    pendingWeek = null;
  $: scheduleBusy = busy || !!pendingWeek || pairingActive;
  // A queued write becomes the revert baseline only after Cube readback.
  function settlePendingWeek() {
    if (!pendingWeek) return;
    const delivery = programmeDelivery(pendingWeek.results, state.operations);
    if (delivery.waiting) return;
    if (delivery.complete) {
      baseline = structuredClone(pendingWeek.week);
      dirty = JSON.stringify(draft) !== JSON.stringify(baseline);
      notice = 'Programme confirmed for all selected rooms by Cube readback.';
    } else {
      dirty = true;
      notice =
        'Programme needs attention: ' +
        delivery.failed
          .map(
            (row) =>
              (state.rooms.find((room) => room.id === row.room)?.name ||
                row.room) +
              ': ' +
              (row.error || row.status),
          )
          .join(' · ') +
        '. Inspect Activity before retrying.';
    }
    pendingWeek = null;
  }
  async function refresh() {
    if (refreshPending) return refreshPending;
    refreshPending = (async () => {
      try {
        state = await request('state');
        settlePendingWeek();
        planner = await request('planner');
        if (page === 'logs') logData = await request('logs');
        error = '';
      } catch (failure) {
        error = failure.message;
      } finally {
        refreshPending = undefined;
      }
    })();
    return refreshPending;
  }
  onMount(() => {
    refresh();
    const timer = setInterval(() => {
      refresh();
      now = new Date();
    }, 3000);
    return () => clearInterval(timer);
  });
  function openProgramme(room) {
    if (dirty && !confirm('Discard your unsaved schedule changes?')) return;
    loadSchedule(room.controller);
    selected = room.controller.address;
    applyRooms = initialRooms(room.controller.schedule, room.id);
    go('schedules');
  }
  function initialRooms(week, sourceRoom) {
    return weeklyPresets.some(
      (item) =>
        programmeKey(item.schedule) === programmeKey(week) &&
        programmeKey(week),
    )
      ? matchingRoomIds(roomViews, week)
      : [sourceRoom];
  }
  function loadSchedule(d) {
    pendingWeek = null;
    weekId = '';
    const saved = weeklyPresets.find(
      (item) =>
        programmeKey(item.schedule) &&
        programmeKey(item.schedule) === programmeKey(d.schedule),
    );
    // Only a fully aligned room is identified as using a saved week.
    const room = roomViews.find((room) => room.id === d.roomId);
    weekId =
      room && matchingRoomIds([room], d.schedule).length ? saved?.id || '' : '';
    baseline = decorateWeek(
      d.schedule || [],
      saved?.pointNames,
      saved?.schedule,
    );
    graphSelection = [graphDay];
    graphLayers = [];
    graphHistory = [];
    graphPoint = 0;
    draft = baseline.length === 7 ? structuredClone(baseline) : [];
    editingAddress = d.address;
    dirty = false;
  }
  function go(p) {
    page = p;
    notice = '';
    if (p === 'logs') refresh();
    if (p === 'schedules' && !draft.length && thermostats.length) {
      loadSchedule(roomViews.find((room) => room.controller).controller);
      selected = roomViews.find((room) => room.controller).controller.address;
      applyRooms = [
        roomViews.find((room) => room.controller).controller.roomId,
      ];
    }
  }
  function plannerRequest(path, body, method = 'POST') {
    return request(path, {
      method,
      body: method === 'DELETE' ? undefined : body,
    });
  }
  async function applyWeek() {
    const submitted = structuredClone(draft);
    busy = true;
    try {
      const results = await plannerRequest('apply', {
        rooms: applyRooms,
        kind: 'schedule',
        schedule: nativeWeek(draft),
      });
      const errors = results.filter((r) => r.error);
      notice = errors.length
        ? results
            .map(
              (r) =>
                (state.rooms.find((room) => room.id === r.room)?.name ||
                  r.room) +
                ': ' +
                (r.error || 'queued'),
            )
            .join(' · ')
        : 'Weekly programme queued for ' +
          results.length +
          ' rooms. Follow progress in Activity.';
      pendingWeek = { results, week: submitted };
      await refresh();
    } catch (e) {
      notice = e.message;
    } finally {
      busy = false;
    }
  }
  function useGroup(g) {
    const d = roomViews.find((room) => g.rooms.includes(room.id))?.controller;
    if (d) {
      if (
        dirty &&
        !confirm(
          'Replace your unsaved week with this group’s first room programme?',
        )
      )
        return;
      loadSchedule(d);
      selected = d.address;
    }
    applyRooms = [...g.rooms];
    page = 'schedules';
  }
  function loadPreset(preset) {
    const dayPreset = preset.kind === 'day';
    if (dayPreset && !graphSelection.length) return false;
    if (
      !dayPreset &&
      dirty &&
      !confirm('Replace your unsaved week with this saved schedule?')
    )
      return false;
    graphHistory = [...graphHistory.slice(-29), structuredClone(draft)];
    if (dayPreset) {
      graphDay = graphSelection[0];
      draft = draft.map((day, index) =>
        graphSelection.includes(index)
          ? decorateWeek([preset.periods], preset.pointNames)[0]
          : day,
      );
    } else {
      draft = decorateWeek(preset.schedule, preset.pointNames);
      weekId = preset.id;
      applyRooms = matchingRoomIds(roomViews, preset.schedule);
      graphDay = 2;
      graphSelection = [2];
    }
    graphLayers = [];
    graphPoint = 0;
    dirty = JSON.stringify(draft) !== JSON.stringify(baseline);
    notice = dayPreset
      ? 'Day pattern loaded into selected days. Apply the week when ready.'
      : 'Weekly schedule loaded into the draft. Choose rooms and apply when ready.';
    return true;
  }
  function sourceWeek(address) {
    if (dirty && !confirm('Discard your unsaved week?')) return false;
    const d = thermostats.find((d) => d.address === address);
    if (d) {
      loadSchedule(d);
      selected = d.address;
      applyRooms = [d.roomId];
      return true;
    }
    return false;
  }
  function validDay(p) {
    return (
      p?.length > 0 &&
      p.length <= 13 &&
      p.at(-1).until === 1440 &&
      p.every(
        (v, i) =>
          v.until > (i ? p[i - 1].until : 0) &&
          v.until <= 1440 &&
          v.until % 5 === 0 &&
          v.temperature >= 5 &&
          v.temperature <= 30 &&
          (v.temperature * 2) % 1 === 0,
      )
    );
  }
  $: validSchedule = draft.length === 7 && draft.every(validDay);
</script>

<svelte:head><title>MAX! Control · MAX! heating</title></svelte:head>
<div class="shell">
  <aside>
    <a
      class="brand"
      href="/"
      onclick={(e) => {
        e.preventDefault();
        go('overview');
      }}
    >
      MAX! Control
    </a>

    <nav aria-label="Main navigation">
      <button
        class:nav-active={page === 'overview'}
        onclick={() => {
          roomFilter = '';
          roomSearch = '';
          roomTab = 'rooms';
          go('overview');
        }}
      >
        <Icon name="rooms" />Rooms
      </button>
      <button
        class:nav-active={['schedules', 'exceptions'].includes(page)}
        onclick={() => go('schedules')}
      >
        <Icon name="schedule" />Schedules
      </button>
      <button
        class:nav-active={page === 'history'}
        onclick={() => go('history')}
      >
        <Icon name="activity" />History
      </button>
      <button
        class:nav-active={page === 'activity'}
        onclick={() => go('activity')}
      >
        <Icon name="activity" />Activity {#if active.length}<b>
            {active.length}
          </b>{/if}
      </button>
      <button class:nav-active={page === 'logs'} onclick={() => go('logs')}>
        <Icon name="logs" />Logs
      </button>
      <button class:nav-active={page === 'system'} onclick={() => go('system')}>
        <Icon name="settings" />Settings
      </button>
    </nav>
    <div class="sidebar-bottom">
      <div class="cube-mini">
        <span class="cube-symbol" title="MAX! Cube">
          <Icon name="cube" size={24} />
        </span>
        <div>
          <strong>MAX! Cube</strong><small>
            {state.demo ? 'Simulator' : state.serial || 'Connecting…'}
          </small>
        </div>
        <span class:online={state.connected} class="dot"></span>
      </div>
    </div>
  </aside>
  <main class:rooms-page={page === 'overview' && roomTab === 'rooms'}>
    <div class="status-bar"><CubeClock {state} {age} /></div>
    {#if state.demo}<div class="banner">
        SIMULATOR · Changes stay in this demo. No heating hardware is connected.
      </div>{/if}
    {#if state.journalError}<div class="banner error" role="alert">
        Command storage: {state.journalError}. Writes are blocked until storage
        is available.
      </div>{/if}
    {#if error}<div class="banner error" role="alert">{error}</div>{/if}
    {#if state.configurationWarning}<div class="banner error" role="alert">
        {state.configurationWarning}
        <button onclick={checkCube}>Poll Cube</button>
        <button
          onclick={() => {
            settingsTab = 'recovery';
            go('system');
          }}
        >
          Recovery
        </button>
      </div>{/if}
    {#if !state.connected}<div class="banner error" role="status">
        Waiting for the Cube at {state.address || 'automatic discovery'}. {state.error ||
          'Connecting…'}
        <button onclick={checkCube}>Poll Cube</button>
      </div>{/if}
    <div class="content">
      {#if ['schedules', 'exceptions'].includes(page)}<div
          class="planner-tabs"
          role="group"
          aria-label="Schedule views"
        >
          <button
            class:tab-active={page === 'schedules'}
            onclick={() => go('schedules')}
          >
            <Icon name="schedule" size={16} />Weekly schedule
          </button><button
            class:tab-active={page === 'exceptions'}
            onclick={() => go('exceptions')}
          >
            <Icon name="exception" size={16} />Exceptions
          </button>
        </div>{/if}
      {#if page === 'history'}
        <TemperatureHistory rooms={state.rooms} timezone={state.cubeTimezone} />
      {:else if page === 'overview'}
        <div class="page-heading">
          <div><h1>Rooms</h1></div>
          <div class="sync">
            Last synced <strong>{localTime(state.lastSync)}</strong>
          </div>
          <button
            class="secondary"
            onclick={() => {
              settingsTab = 'devices';
              go('system');
            }}
          >
            Add device
          </button>
        </div>
        <div
          class="body-tabs"
          role="tablist"
          tabindex="-1"
          onkeydown={tabKeydown}
          aria-label="Room views"
        >
          <button
            role="tab"
            id="room-list-tab"
            aria-controls="room-list"
            aria-selected={roomTab === 'rooms'}
            onclick={() => (roomTab = 'rooms')}
          >
            Rooms
          </button>
          <button
            role="tab"
            id="room-groups-tab"
            aria-controls="room-groups"
            aria-selected={roomTab === 'groups'}
            onclick={() => (roomTab = 'groups')}
          >
            Groups ({planner.groups.length})
          </button>
        </div>
        {#if roomTab === 'rooms'}<div
            role="tabpanel"
            tabindex="0"
            id="room-list"
            aria-labelledby="room-list-tab"
          >
            <p class="rooms-meta">
              {thermostats.length} thermostats · {thermostats.filter(
                (d) => d.valid,
              ).length} reporting · {state.duty ?? 0}% radio allowance used.
              Cube readings may be cached.
            </p>
            <div class="room-filters">
              <label for="room-filter">
                Show <select
                  aria-label="Filter rooms"
                  id="room-filter"
                  bind:value={roomFilter}
                >
                  <option value="">
                    All rooms
                  </option>{#each state.rooms as room}<option
                      value={String(room.id)}
                    >
                      {room.name}
                    </option>{/each}
                </select>
              </label>
              <label>
                View<select
                  aria-label="Room display"
                  bind:value={roomView.mode}
                >
                  <option value="cards">Cards</option><option value="table">
                    Table
                  </option>
                </select>
              </label>
              <RoomLayoutControls
                rooms={roomViews}
                layout={roomLayout}
                onChange={updateRoomLayout}
              />
              <input
                type="search"
                aria-label="Search rooms"
                placeholder="Search rooms"
                bind:value={roomSearch}
              />
            </div>
            <div class="room-presentation">
              {#if roomView.mode === 'table'}
                <RoomTable
                  layout={roomLayout}
                  operations={state.operations}
                  drafts={roomDrafts}
                  rooms={visibleRooms}
                  connected={state.connected && !pairingActive}
                  onReload={refresh}
                  onLogs={showDeviceLogs}
                  onProgramme={openProgramme}
                />
              {:else}
                <RoomLayoutCards
                  rooms={visibleRooms}
                  allRooms={roomViews}
                  layout={roomLayout}
                  onChange={updateRoomLayout}
                  connected={state.connected && !pairingActive}
                  operations={state.operations}
                  drafts={roomDrafts}
                  onReload={refresh}
                  onLogs={showDeviceLogs}
                  onProgramme={openProgramme}
                />
              {/if}
            </div>
            {#if state.rooms.length && !visibleRooms.length}<p class="empty">
                No rooms match this filter.
              </p>{/if}
            {#if !state.rooms.length}<div class="empty">
                <h2>Waiting for Cube</h2>
                <p>Rooms and schedules load after a successful connection.</p>
                <code>{state.address}</code>
              </div>{/if}
          </div>{:else}<div
            role="tabpanel"
            tabindex="0"
            id="room-groups"
            aria-labelledby="room-groups-tab"
          >
            <RoomGroups
              rooms={state.rooms}
              groups={planner.groups}
              onReload={refresh}
              onPlan={useGroup}
            />
            {#if notice}<div class="notice" role="status">{notice}</div>{/if}
          </div>{/if}
      {:else if page === 'schedules'}
        <div class="programme-heading">
          <div class="page-heading">
            <div>
              <h1>Weekly schedule</h1>
            </div>
            {#if dirty}<span class="pill unsaved">Unsaved changes</span>{/if}
          </div>
          <div class="schedule-source">
            <WeeklyScheduleControls
              presets={weeklyPresets}
              rooms={roomViews}
              selectedId={namedWeek?.id || ''}
              sourceAddress={currentRoom?.controller?.address || selected}
              schedule={draft}
              disabled={scheduleBusy}
              onLoad={loadPreset}
              onSource={sourceWeek}
              onReload={refresh}
              onSaved={(saved) => {
                weekId = saved.id;
                if (saved.schedule && !dirty)
                  applyRooms = matchingRoomIds(roomViews, saved.schedule);
              }}
            />
            <details class="destination-menu">
              <summary>
                Rooms · {applyRooms.length
                  ? state.rooms
                      .filter((room) => applyRooms.includes(room.id))
                      .map((room) => room.name)
                      .join(', ')
                  : 'Choose…'}
              </summary>
              <div class="destination-panel">
                <h2>Rooms using this week</h2>
                <p class="hint">
                  Ticks select rooms for Apply. Unchecked rooms keep their
                  current programme.
                </p>
                {#if planner.groups.length}<label for="target-group">
                    Choose a group
                  </label><select
                    id="target-group"
                    onchange={(e) => {
                      const g = planner.groups.find(
                        (g) => g.id === e.target.value,
                      );
                      if (g) applyRooms = [...g.rooms];
                      else if (e.target.value === 'all')
                        applyRooms = state.rooms.map((r) => r.id);
                    }}
                  >
                    <option value="">
                      Custom selection
                    </option>{#each planner.groups as g}<option value={g.id}>
                        {g.name}
                      </option>{/each}<option value="all">All rooms</option>
                  </select>{/if}
                <div class="room-checks">
                  {#each state.rooms as room}<label>
                      <input
                        type="checkbox"
                        value={room.id}
                        bind:group={applyRooms}
                      /><span>{room.name}</span>
                    </label>{/each}
                </div>
              </div>
            </details>
            <button
              class="primary"
              disabled={!validSchedule ||
                scheduleBusy ||
                !state.connected ||
                !applyRooms.length}
              onclick={applyWeek}
            >
              Apply week to {applyRooms.length} room{applyRooms.length === 1
                ? ''
                : 's'}
            </button>
          </div>
        </div>

        {#if roomViews.some((room) => applyRooms.includes(room.id) && room.scheduleMixed)}<div
            class="notice"
          >
            Some selected rooms report different valve programmes. Applying the
            week synchronises every valve in those rooms.
          </div>{/if}
        <div class="planner-layout">
          <div>
            {#if draft.length === 7}{#key editingAddress}
                <WeeklyEditor
                  {baseline}
                  bind:selectedDays={graphSelection}
                  bind:layerHistory={graphLayers}
                  disabled={scheduleBusy}
                  bind:schedule={draft}
                  bind:selectedDay={graphDay}
                  bind:selectedPeriod={graphPoint}
                  bind:history={graphHistory}
                  onChange={() =>
                    (dirty =
                      JSON.stringify(draft) !== JSON.stringify(baseline))}
                >
                  <PresetControls
                    bind:selectedDays={graphSelection}
                    presets={planner.presets || []}
                    schedule={draft}
                    disabled={scheduleBusy}
                    onReload={refresh}
                    onLoad={loadPreset}
                  />
                </WeeklyEditor>{/key}{#if !validSchedule}<p class="validation">
                  Use 5–30°C in half-degree steps. Each day must have increasing
                  five-minute boundaries and finish at 24:00.
                </p>{/if}{:else}<div class="empty">
                <h2>Waiting for a weekly programme</h2>
                <p>
                  {state.connected
                    ? 'The Cube has not supplied any valve programmes.'
                    : 'Connect the Cube to import your existing routines.'}
                </p>
              </div>{/if}
            {#if notice}<div class="notice" role="status">{notice}</div>{/if}
          </div>
        </div>
      {:else if page === 'exceptions'}
        <Exceptions {state} {planner} onReload={refresh} />
      {:else if page === 'logs'}
        <Diagnostics
          {state}
          {thermostats}
          {logData}
          bind:logLevel
          bind:logSearch
          {age}
          {fmt}
          {checkCube}
          {notice}
        />
      {:else if page === 'activity'}
        <div class="page-heading">
          <div>
            <h1>Activity</h1>
            <p>See what is queued, accepted and confirmed by Cube readback.</p>
          </div>
        </div>
        <div class="activity-list">
          {#each state.operations as op}<div class="activity-row">
              <div>
                <h3>
                  {state.rooms.find(
                    (r) =>
                      r.id ===
                      state.devices.find((d) => d.address === op.device)
                        ?.roomId,
                  )?.name || (op.kind === 'cube-timezone' ? 'Cube' : op.device)} ·
                  {op.kind === 'schedule'
                    ? 'Weekly programme'
                    : op.kind === 'cube-timezone'
                      ? 'Cube timezone'
                      : op.kind === 'resume'
                        ? 'Resume programme'
                        : 'Temperature & mode'}
                </h3>
                <p>{op.detail || 'Waiting in the command queue'}</p>
                <small>{localTime(op.at)}</small>
              </div>
              <span class="pill">{op.status}</span>
            </div>{:else}<div class="empty">
              <h2>No commands</h2>
              <p>Command results appear here.</p>
            </div>{/each}
        </div>
      {:else if page === 'system'}
        <CubeSettings {state} bind:tab={settingsTab} onReload={refresh} />
      {/if}
    </div>
  </main>
</div>
