<script>
  import { onMount } from 'svelte';
  import TemperatureHistory from './TemperatureHistory.svelte';
  import WeeklyEditor from './WeeklyEditor.svelte';
  import CubeSettings from './CubeSettings.svelte';
  import RoomDevices from './RoomDevices.svelte';
  import { buildRooms, roomControlDevice, controlsForRoom } from './rooms.js';
  import { request } from './api.js';
  import Icon from './Icon.svelte';
  import { roomControls, syncControls, controlRequest } from './controls.js';
  let controls = { temperature: null, mode: 'auto' };
  function editTemperature(value) {
    controls = { ...controls, temperature: value, tempEdited: true };
  }
  function editMode(value) {
    controls = { ...controls, mode: value, modeEdited: true };
  }
  async function applyControls() {
    try {
      const body = controlRequest(controls);
      if (await send(body))
        controls = roomControls(controlsForRoom(state, selected));
    } catch (error) {
      notice = error.message;
    }
  }
  let logData = { entries: [], fileError: '', path: '' },
    logLevel = 'INFO',
    logSearch = '';
  $: filteredLogs = [...(logData.entries || [])]
    .reverse()
    .filter(
      (e) =>
        (logLevel === 'DEBUG' ||
          e.level === 'ERROR' ||
          (logLevel === 'WARN' && e.level === 'WARN') ||
          (logLevel === 'INFO' && e.level !== 'DEBUG')) &&
        (!logSearch ||
          [e.message, e.device, e.operation, e.component]
            .join(' ')
            .toLowerCase()
            .includes(logSearch.toLowerCase())),
    );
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
    groupName = '',
    groupRooms = [],
    applyRooms = [],
    exceptionName = '',
    exceptionRooms = [],
    exceptionTemp = 16,
    startNow = true,
    exceptionStart = '',
    exceptionEnd = '',
    plannerNotice = '';
  const localDateTime = (d) => {
    const t = new Date(d.getTime() - d.getTimezoneOffset() * 60000);
    return t.toISOString().slice(0, 16);
  };
  const nextHalf = new Date(Math.ceil(Date.now() / 1800000) * 1800000);
  exceptionStart = localDateTime(nextHalf);
  exceptionEnd = localDateTime(new Date(nextHalf.getTime() + 86400000));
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
  $: if (page === 'schedules' && draft.length === 0 && thermostats.length > 0) {
    loadSchedule(roomViews.find((room) => room.controller).controller);
    selected = roomViews.find((room) => room.controller).controller.address;
    applyRooms = [roomViews.find((room) => room.controller).controller.roomId];
  }
  $: roomViews = buildRooms(state.rooms, state.devices);
  $: currentRoom = roomViews.find((room) =>
    room.members.some((member) => member.address === selected),
  );
  $: controlDevice = roomControlDevice(currentRoom);
  $: device = state.devices.find((d) => d.address === selected);
  $: thermostats = state.devices.filter((d) => d.type >= 1 && d.type <= 3);
  $: active = state.operations.filter((o) =>
    ['queued', 'sending'].includes(o.status),
  );
  $: roomName = device
    ? state.rooms.find((r) => r.id === device.roomId)?.name || 'Unassigned'
    : '';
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
  $: scheduleBusy = busy || !!pendingWeek;
  // A queued write becomes the revert baseline only after Cube readback.
  function settlePendingWeek() {
    if (!pendingWeek) return;
    const operation = state.operations.find(
      (operation) => operation.id === pendingWeek.id,
    );
    if (
      !operation ||
      ['queued', 'sending', 'accepted'].includes(operation.status)
    )
      return;
    if (['confirmed', 'simulated'].includes(operation.status)) {
      baseline = structuredClone(pendingWeek.week);
      dirty = JSON.stringify(draft) !== JSON.stringify(baseline);
      notice =
        operation.status === 'simulated'
          ? 'Room programme applied in simulator.'
          : 'Room programme confirmed by Cube readback.';
    } else {
      dirty = true;
      notice = `Programme ${operation.status}. Inspect Activity before retrying.`;
    }
    pendingWeek = null;
  }
  async function refresh() {
    if (refreshPending) return refreshPending;
    refreshPending = (async () => {
      try {
        state = await request('state');
        settlePendingWeek();
        controls = syncControls(controls, controlsForRoom(state, selected));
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
  function choose(d) {
    d = roomViews.find((room) => room.id === d.roomId)?.controller || d;
    if (dirty && !confirm('Discard your unsaved schedule changes?')) return;
    selected = d.address;
    controls = roomControls(
      roomControlDevice(roomViews.find((room) => room.id === d.roomId)) || d,
    );
    loadSchedule(d);
    page = 'room';
    notice = '';
  }
  function loadSchedule(d) {
    pendingWeek = null;
    baseline = structuredClone(d.schedule || []);
    graphSelection = [graphDay];
    graphLayers = [];
    graphHistory = [];
    graphPoint = 0;
    draft = d.schedule?.length === 7 ? structuredClone(d.schedule) : [];
    editingAddress = d.address;
    dirty = false;
  }
  function go(p) {
    page = p;
    notice = '';
    plannerNotice = '';
    if (p === 'logs') refresh();
    if (p === 'schedules' && !draft.length && thermostats.length) {
      loadSchedule(roomViews.find((room) => room.controller).controller);
      selected = roomViews.find((room) => room.controller).controller.address;
      applyRooms = [
        roomViews.find((room) => room.controller).controller.roomId,
      ];
    }
  }
  async function send(body) {
    busy = true;
    notice = '';
    try {
      const operation = await request(`devices/${selected}`, {
        method: 'POST',
        body,
      });
      if (body.kind === 'schedule')
        pendingWeek = {
          id: operation.id,
          week: structuredClone(body.schedule),
        };
      notice = state.demo
        ? 'Simulator change queued.'
        : 'Change queued. Follow progress in Activity.';
      await refresh();
      return true;
    } catch (failure) {
      notice = failure.message;
      return false;
    } finally {
      busy = false;
    }
  }
  function plannerRequest(path, body, method = 'POST') {
    return request(path, {
      method,
      body: method === 'DELETE' ? undefined : body,
    });
  }
  async function saveGroup() {
    try {
      await plannerRequest('groups', {
        name: groupName.trim(),
        rooms: groupRooms,
      });
      groupName = '';
      groupRooms = [];
      plannerNotice = 'Group saved. Choose it in the weekly planner.';
      await refresh();
    } catch (e) {
      plannerNotice = e.message;
    }
  }
  async function deleteGroup(id) {
    try {
      await plannerRequest('groups/' + id, null, 'DELETE');
      await refresh();
    } catch (e) {
      plannerNotice = e.message;
    }
  }
  async function addException() {
    try {
      await plannerRequest('exceptions', {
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
      plannerNotice =
        'Exception saved. MAX Control will start it at the chosen time.';
      await refresh();
    } catch (e) {
      plannerNotice = e.message;
    }
  }
  async function cancelException(id) {
    try {
      await plannerRequest('exceptions/' + id, null, 'DELETE');
      await refresh();
    } catch (e) {
      plannerNotice = e.message;
    }
  }
  async function applyWeek() {
    const submitted = structuredClone(draft);
    busy = true;
    try {
      const results = await plannerRequest('apply', {
        rooms: applyRooms,
        kind: 'schedule',
        schedule: draft,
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
      const ownResult = results.find(
        (result) => result.room === device?.roomId && !result.error,
      );
      if (ownResult) pendingWeek = { id: ownResult.operation, week: submitted };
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
  function sourceWeek(address) {
    if (dirty && !confirm('Discard your unsaved week?')) return;
    const d = thermostats.find((d) => d.address === address);
    if (d) {
      loadSchedule(d);
      selected = d.address;
    }
  }
  async function save() {
    await send({ kind: 'schedule', schedule: structuredClone(draft) });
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

<svelte:head><title>MAX Control · MAX! heating</title></svelte:head>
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
      MAX Control
    </a>

    <nav aria-label="Main navigation">
      <button
        class:nav-active={page === 'overview'}
        onclick={() => go('overview')}
      >
        <Icon name="rooms" />Rooms
      </button>
      <button
        class:nav-active={['schedules', 'groups', 'exceptions'].includes(page)}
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
    <div class="home-label rooms-label">
      ROOMS <span>{state.rooms.length}</span>
    </div>
    <div class="room-nav">
      {#each state.rooms as room}<button
          class:nav-active={page === 'room' && device?.roomId === room.id}
          onclick={() => {
            const d = thermostats.find((d) => d.roomId === room.id);
            if (d) choose(d);
          }}
        >
          {room.name}
        </button>{/each}
    </div>
    <div class="sidebar-bottom">
      <div class="cube-mini">
        ▣ <div>
          <strong>MAX! Cube</strong><small>
            {state.demo ? 'Simulator' : state.serial || 'Connecting…'}
          </small>
        </div>
        <span class:online={state.connected} class="dot"></span>
      </div>
    </div>
  </aside>
  <main>
    <header>
      <div class="breadcrumb">
        <span class="header-cube">MAX! Cube</span>
        {page === 'room'
          ? roomName
          : page === 'history'
            ? 'History'
            : page === 'activity'
              ? 'Activity'
              : page === 'logs'
                ? 'Logs'
                : page === 'system'
                  ? 'Settings'
                  : page === 'schedules'
                    ? 'Schedules'
                    : page === 'groups'
                      ? 'Room groups'
                      : page === 'exceptions'
                        ? 'Exceptions'
                        : 'Rooms'}
      </div>
      <div class="header-right">
        <span class="connection" class:offline={!state.connected}>
          {state.demo
            ? 'Demo mode'
            : state.connected
              ? 'Cube connected'
              : 'Cube offline'}
        </span><button
          class="header-logs"
          aria-label="Open logs"
          onclick={() => go('logs')}
        >
          <Icon name="logs" size={16} />Logs
        </button>
        <div
          class="cube-clock"
          title="Local time reported by the Cube, at minute precision"
        >
          <span>Cube time</span><strong>
            {state.cubeTime?.slice(11) || '—'}
          </strong><small>
            {state.detectedTimezone || 'Timezone unknown'} · {state.cubeTimeReadAt
              ? 'read ' + age(state.cubeTimeReadAt)
              : 'not reported'}
          </small>
        </div>
      </div>
    </header>
    {#if state.demo}<div class="banner">
        SIMULATOR · Changes stay in this demo. No heating hardware is connected.
      </div>{/if}
    {#if state.journalError}<div class="banner error" role="alert">
        Command storage: {state.journalError}. Writes are blocked until storage
        is available.
      </div>{/if}
    {#if error}<div class="banner error" role="alert">{error}</div>{/if}
    {#if !state.connected}<div class="banner error" role="status">
        Waiting for the Cube at {state.address || 'automatic discovery'}. {state.error ||
          'Connecting…'}
        <button onclick={checkCube}>Poll Cube</button>
      </div>{/if}
    <div class="content">
      {#if ['schedules', 'groups', 'exceptions'].includes(page)}<div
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
            class:tab-active={page === 'groups'}
            onclick={() => go('groups')}
          >
            <Icon name="group" size={16} />Room groups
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
        </div>
        {#if thermostats.some((d) => d.batteryLow)}<div
            class="battery-alert"
            role="status"
          >
            <strong>Battery check</strong><span>
              {thermostats
                .filter((d) => d.batteryLow)
                .map(
                  (d) =>
                    (state.rooms.find((r) => r.id === d.roomId)?.name ||
                      'Unassigned') +
                    ' · ' +
                    d.address,
                )
                .join(', ')}
            </span>
          </div>{/if}
        <div class="stats overview-summary">
          <div>
            <span>ROOMS</span><strong>
              {state.rooms.length}<small>configured</small>
            </strong>
          </div>
          <div>
            <span>THERMOSTATS</span><strong>
              {thermostats.length}<small>
                {thermostats.filter((d) => d.valid).length} with valid Cube data
              </small>
            </strong>
          </div>
          <div>
            <span>RADIO ALLOWANCE USED</span><strong>
              {state.duty ?? 0}<em>%</em><small>
                {state.duty >= 90
                  ? 'Waiting for allowance'
                  : 'Ready for changes'}
              </small>
            </strong>
          </div>
        </div>
        <div class="section-title">
          <h2>Temperatures</h2>
          <button class="secondary" onclick={() => go('schedules')}>
            <Icon name="schedule" size={16} />Edit schedules
          </button>
        </div>
        {#if planner.groups.length}<div class="group-chips">
            {#each planner.groups as g}<button onclick={() => useGroup(g)}>
                {g.name}<small>{g.rooms.length} rooms</small>
              </button>{/each}
          </div>{/if}
        <div class="room-grid">
          {#each roomViews as room}<section class="room-card compact-room">
              <div class="room-title">
                <h3>{room.name}</h3>
                <span>{room.valves} valve{room.valves === 1 ? '' : 's'}</span>
              </div>
              <div class="room-reading">
                <strong>{fmt(room.actual)}<small>°C</small></strong>
                <div>
                  <span>{room.measurement}</span><b>
                    {room.targetMixed
                      ? 'Targets differ'
                      : room.target == null
                        ? 'Target unavailable'
                        : `Target ${fmt(room.target)}° · ${room.mode}`}
                  </b>
                </div>
              </div>
              {#if room.targetMixed || room.scheduleMixed}<p
                  class="selection-notice"
                >
                  Valve settings differ. Room controls apply to all valves.
                </p>{/if}
              <details class="valve-details" open={room.members.length > 1}>
                <summary>
                  Valve details · {room.reported}/{room.members.length} valid Cube
                  records
                </summary><RoomDevices
                  members={room.members}
                  showLogs={showDeviceLogs}
                />
              </details>
              <div class="room-card-bottom">
                <span>Cached Cube data</span><button
                  class="text-button"
                  disabled={!room.controller}
                  onclick={() => choose(room.controller)}
                >
                  Control room
                </button>
              </div>
            </section>{/each}
        </div>
        {#if !state.rooms.length}<div class="empty">
            <h2>Waiting for Cube</h2>
            <p>Rooms and schedules load after a successful connection.</p>
            <code>{state.address}</code>
          </div>{/if}
        <div class="overview-tools">
          <button class="secondary" onclick={checkCube}>
            Poll Cube
          </button><button class="secondary" onclick={() => go('logs')}>
            Diagnostics & logs
          </button><a class="secondary" href="/api/backup">Download backup</a>
        </div>
        {#if notice}<div class="notice" role="status">{notice}</div>{/if}
      {:else if page === 'schedules'}
        <div class="programme-heading">
          <div class="page-heading">
            <div>
              <h1>Weekly schedule</h1>
              <p class="clock-note">
                Cube timezone: <strong>
                  {state.cubeTimezone || 'timezone not detected'}
                </strong>.
              </p>
            </div>
            {#if dirty}<span class="pill unsaved">Unsaved changes</span>{/if}
          </div>
          <div class="schedule-source">
            <label for="source-week">Room programme</label><select
              id="source-week"
              value={selected}
              onchange={(e) => sourceWeek(e.target.value)}
            >
              {#each roomViews.filter((room) => room.controller) as room}<option
                  value={room.controller.address}
                >
                  {room.name}
                </option>{/each}
            </select>
          </div>
        </div>

        {#if currentRoom?.scheduleMixed}<div class="notice">
            The Cube reports different valve programmes in this room. Applying
            this room programme synchronises every valve.
          </div>{/if}
        <div class="planner-layout">
          <div>
            {#if draft.length === 7}{#key editingAddress}<WeeklyEditor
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
                />{/key}{#if !validSchedule}<p class="validation">
                  Use 5–30°C in half-degree steps. Each day must have increasing
                  five-minute boundaries and finish at 24:00.
                </p>{/if}{:else}<div class="empty">
                <h2>Waiting for a weekly programme</h2>
                <p>Connect the Cube to import your existing routines.</p>
              </div>{/if}
            {#if notice}<div class="notice" role="status">{notice}</div>{/if}
          </div>
          <aside class="apply-panel">
            <h2>Apply to rooms</h2>
            {#if planner.groups.length}<label for="target-group">
                Choose a group
              </label><select
                id="target-group"
                onchange={(e) => {
                  const g = planner.groups.find((g) => g.id === e.target.value);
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
            <button
              class="primary wide"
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
            <p class="hint">
              Stored on the Cube. A backup is saved before each change.
            </p>
            <div class="apply-note">
              <strong>Exceptions</strong>
              <p>Temporary temperature overrides.</p>
              <button class="text-button" onclick={() => go('exceptions')}>
                Create an exception
              </button>
            </div>
          </aside>
        </div>
      {:else if page === 'groups'}
        <div class="page-heading">
          <div>
            <h1>Room groups</h1>
            <p>Apply schedules to multiple rooms.</p>
          </div>
        </div>
        <div class="groups-layout">
          <div class="saved-groups">
            {#each planner.groups as g}<section class="saved-group">
                <div>
                  <h2>{g.name}</h2>
                  <p>
                    {g.rooms
                      .map(
                        (id) =>
                          state.rooms.find((r) => r.id === id)?.name ||
                          'Unknown room',
                      )
                      .join(' · ')}
                  </p>
                </div>
                <div class="group-actions">
                  <button class="primary" onclick={() => useGroup(g)}>
                    Plan this group
                  </button><button
                    class="text-button"
                    onclick={() => deleteGroup(g.id)}
                  >
                    Remove group
                  </button>
                </div>
              </section>{:else}<div class="empty">
                <h2>No groups</h2>
                <p>Create a group to select rooms together.</p>
              </div>{/each}
          </div>
          <section class="form-panel">
            <h2>Create a room group</h2>
            <label for="group-name">Group name</label><input
              id="group-name"
              placeholder="e.g. Downstairs"
              maxlength="80"
              bind:value={groupName}
            />
            <div class="room-checks">
              {#each state.rooms as room}<label>
                  <input
                    type="checkbox"
                    value={room.id}
                    bind:group={groupRooms}
                  /><span>{room.name}</span>
                </label>{/each}
            </div>
            <button
              class="primary wide"
              disabled={!groupName.trim() || !groupRooms.length}
              onclick={saveGroup}
            >
              Save group
            </button>
            <p class="hint">
              Groups are saved in MAX Control. They do not change the Cube's
              existing room assignments.
            </p>
          </section>
        </div>
        {#if plannerNotice}<div class="notice" role="status">
            {plannerNotice}
          </div>{/if}
      {:else if page === 'exceptions'}
        <div class="page-heading">
          <div>
            <h1>Exceptions</h1>
            <p>Temporary temperature overrides for selected rooms.</p>
          </div>
        </div>
        <div class="exceptions-layout">
          <div>
            <div class="exception-explainer">
              <div>
                <h2>Timed overrides</h2>
                <p>
                  Set a temporary temperature for selected rooms. MAX Control
                  starts it; the thermostats’ Holiday mode handles the end time
                  and returns to Auto.
                </p>
                <small>
                  Keep MAX Control running for future start times. End times use
                  30-minute steps.
                </small>
              </div>
            </div>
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
                      .map(
                        (id) =>
                          state.rooms.find((r) => r.id === id)?.name || id,
                      )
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
                      'Waiting for its start time. MAX Control must be running.'}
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
          </div>
          <section class="form-panel">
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
            </label>{#if !startNow}<label for="exception-start">
                Start
              </label><input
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
              Enter times in {Intl.DateTimeFormat().resolvedOptions().timeZone}.
              MAX Control converts the expiry to the Cube clock ({state.cubeTimezone ||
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
              Returning to Auto ends a manual hold. Overlapping exceptions for
              the same room are rejected. Submitted exceptions can be ended
              early using the room's Auto control.
            </p>
          </section>
        </div>
        {#if plannerNotice}<div class="notice" role="status">
            {plannerNotice}
          </div>{/if}
      {:else if page === 'room' && device}
        <div class="page-heading">
          <div><h1>{roomName}</h1></div>
          <span class="pill">
            One programme · {currentRoom.valves} valve{currentRoom.valves === 1
              ? ''
              : 's'}
          </span>
        </div>
        <div class="room-detail">
          <section class="control-panel">
            <div class="section-title">
              <h2>Room control</h2>
              <span class="pill">
                {controlDevice?.valid
                  ? currentRoom.mode || 'Targets differ'
                  : 'Cube data unavailable'}
              </span>
            </div>
            <div class="big-temp">{fmt(currentRoom.actual)}<span>°C</span></div>
            <p class="muted">{currentRoom.measurement} · cached Cube data</p>
            {#if currentRoom.targetMixed}<p class="validation">
                Valves report different targets or modes. Choose a room target
                to synchronise them.
              </p>{/if}
            <div class="setpoint">
              <button
                aria-label="Lower target"
                disabled={busy || controls.temperature == null}
                onclick={() =>
                  editTemperature(Math.max(5, controls.temperature - 0.5))}
              >
                −
              </button><label>
                <input
                  aria-label="Target temperature"
                  disabled={busy}
                  type="number"
                  min="5"
                  max="30"
                  step="0.5"
                  value={controls.temperature ?? ''}
                  placeholder="—"
                  oninput={(event) =>
                    editTemperature(
                      event.target.value === ''
                        ? null
                        : Number(event.target.value),
                    )}
                /><small>Target °C</small>
              </label><button
                aria-label="Raise target"
                disabled={busy || controls.temperature == null}
                onclick={() =>
                  editTemperature(Math.min(30, controls.temperature + 0.5))}
              >
                +
              </button>
            </div>
            <label for="mode">Heating mode</label><select
              id="mode"
              disabled={busy}
              value={controls.mode}
              onchange={(event) => editMode(event.target.value)}
            >
              <option value="auto">Auto · weekly programme</option><option
                value="manual"
              >
                Manual · hold target
              </option><option value="boost">Boost</option>
            </select>
            {#if controls.conflict}<div class="notice" role="alert">
                The Cube target or mode changed while you were editing. <button
                  class="text-button"
                  onclick={() => (controls = roomControls(controlDevice))}
                >
                  Use latest values
                </button>
              </div>{/if}
            <button
              class="primary wide"
              disabled={busy ||
                !state.connected ||
                controls.conflict ||
                (controls.mode !== 'auto' && controls.temperature == null)}
              onclick={applyControls}
            >
              {controls.mode === 'auto' && !controls.tempEdited
                ? 'Resume weekly programme'
                : 'Apply target to room'}
            </button>
            <button
              class="secondary wide resume-button"
              disabled={busy || !state.connected}
              onclick={async () => {
                if (await send({ kind: 'resume' }))
                  controls = roomControls(
                    roomControlDevice(
                      buildRooms(state.rooms, state.devices).find((room) =>
                        room.members.some(
                          (member) => member.address === selected,
                        ),
                      ),
                    ),
                  );
              }}
            >
              Resume programme now
            </button>
            <p class="hint">
              Applies to every thermostat in this room. An explicit Auto target
              lasts until the next scheduled change.
            </p>
          </section>
          <section class="schedule-panel">
            <div class="section-title">
              <div><h2>Weekly schedule</h2></div>
              <span class="pill">
                {dirty ? 'Unsaved changes' : 'Cube programme'}
              </span>
            </div>
            {#if draft.length === 7}{#key editingAddress}<WeeklyEditor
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
                />{/key}
              <div class="schedule-actions">
                <button
                  class="secondary"
                  disabled={scheduleBusy}
                  onclick={() => {
                    if (
                      !dirty ||
                      confirm(
                        'Discard unsaved changes and reload the room programme?',
                      )
                    )
                      loadSchedule(device);
                  }}
                >
                  Reload from Cube
                </button><button
                  class="primary"
                  disabled={!dirty ||
                    !validSchedule ||
                    scheduleBusy ||
                    !state.connected}
                  onclick={save}
                >
                  Apply to room
                </button>
              </div>{:else}<div class="empty">
                Waiting for the device programme.
              </div>{/if}
          </section>
        </div>
        {#if notice}<div class="notice" role="status">{notice}</div>{/if}
        <section class="room-device-panel">
          <h2>Valve details</h2>
          <p class="hint">
            One room programme controls every valve. Readings and valve openings
            can differ.
          </p>
          <RoomDevices
            members={currentRoom.members}
            showLogs={showDeviceLogs}
          />
        </section>
      {:else if page === 'logs'}
        <div class="page-heading">
          <h1>Diagnostics & logs</h1>
          <div class="toolbar">
            <button class="secondary" onclick={checkCube}>Poll Cube</button><a
              class="secondary"
              href="/api/logs/download"
            >
              Download logs
            </a>
          </div>
        </div>
        {#if notice}<div class="notice" role="status">{notice}</div>{/if}
        <div class="diagnostic-summary">
          <div>
            <span>Connection</span><strong>
              {state.connected ? 'Connected' : 'Offline'}
            </strong><code>{state.address}</code>
          </div>
          <div>
            <span>Last successful read</span><strong>
              {age(state.lastSync)}
            </strong><small>Polling interval: {state.pollSeconds || 20}s</small>
          </div>
          <div>
            <span>Last attempt</span><strong>
              {age(state.lastAttempt)}
            </strong><small>{state.queueLength || 0} queued operations</small>
          </div>
          <div>
            <span>Radio allowance used</span><strong>
              {state.duty}%
            </strong><small>
              {state.duty >= 90
                ? 'Writes paused at 90%'
                : 'Writes allowed below 90%'}
            </small>
          </div>
        </div>
        {#if state.error}<div class="banner error">{state.error}</div>{/if}
        <h2 class="table-heading">Device status</h2>
        <p class="diagnostic-help">
          Times show when data was received from the Cube, which may cache
          thermostat readings. A missing temperature field does not prove a
          radio failure.
        </p>
        <div class="table-scroll">
          <table class="device-table">
            <thead>
              <tr>
                <th>Room / device</th><th>Report</th><th>Temperature</th><th>
                  Value changed
                </th><th>Flags</th><th>Warnings</th>
              </tr>
            </thead><tbody>
              {#each thermostats as d}<tr>
                  <td>
                    <button
                      class="link-button"
                      onclick={() => {
                        logSearch = d.address;
                        logLevel = 'DEBUG';
                      }}
                    >
                      {state.rooms.find((r) => r.id === d.roomId)?.name ||
                        'Unassigned'}
                    </button><code>{d.address}</code>
                  </td><td>
                    {d.reportStatus || 'No status received'}<small>
                      Cube read: {age(d.updated)}
                    </small>
                  </td><td>
                    {fmt(d.actual)}°C<small>
                      {d.temperatureReported
                        ? 'Included in latest packet'
                        : d.actual != null
                          ? 'Retained previous value'
                          : 'Not reported'}
                    </small>
                  </td><td>
                    {age(d.actualUpdated)}<small>
                      Valid Cube record read: {age(d.lastValid)}
                    </small>
                  </td><td><code>{d.rawFlags || '—'}</code></td><td>
                    {[
                      d.batteryLow ? 'Low battery' : '',
                      d.linkError ? 'Radio link error' : '',
                      d.deviceError ? 'Device error' : '',
                    ]
                      .filter(Boolean)
                      .join(', ') || '—'}
                  </td>
                </tr>{/each}
            </tbody>
          </table>
        </div>
        <div class="log-heading">
          <h2>Logs</h2>
          <span>
            {filteredLogs.length} / {logData.entries.length} entries · newest first
          </span><label>
            Level <select aria-label="Log level" bind:value={logLevel}>
              <option value="INFO">Info and above</option><option value="WARN">
                Warnings and errors
              </option><option value="ERROR">Errors only</option><option
                value="DEBUG"
              >
                Debug / all
              </option>
            </select>
          </label><input
            class="log-search"
            aria-label="Filter logs"
            placeholder="Filter by device, operation or message"
            bind:value={logSearch}
          />
        </div>
        {#if logData.fileError}<div class="banner error">
            Cannot write log file: {logData.fileError}. Logs are available in
            memory.
          </div>{/if}
        <div class="log-stream" role="log" aria-label="Application logs">
          {#each filteredLogs as entry}<div
              class="log-line"
              class:log-error={entry.level === 'ERROR'}
              class:log-warning={entry.level === 'WARN'}
            >
              <time>
                {new Date(entry.at).toLocaleTimeString([], { hour12: false })}
              </time><b>{entry.level}</b><span class="log-component">
                {entry.component}
              </span>
              <div>
                {#if entry.device}<code>{entry.device}</code>
                {/if}{entry.message}{#if entry.operation}<small>
                    operation {entry.operation}
                  </small>{/if}
              </div>
            </div>{:else}<div class="log-empty">
              No matching log entries.
            </div>{/each}
        </div>
        <p class="hint">
          The last 1,000 entries are shown. JSON logs persist to <code>
            {logData.path || 'the data directory'}
          </code> and rotate at 1 MiB, keeping one previous file. Updates every 3
          seconds.
        </p>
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
        <CubeSettings {state} onReload={refresh} />
      {/if}
    </div>
  </main>
</div>
