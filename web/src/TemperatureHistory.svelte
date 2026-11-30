<script>
  import { tabKeydown } from './tabs.js';
  import { onMount } from 'svelte';
  import { request } from './api.js';
  import { historyPath, historyDomain, historyTicks } from './history.js';
  export let rooms = [];
  export let timezone = '';
  let hours = 24,
    mode = 'both',
    busy = false,
    error = '',
    data = {
      series: [],
      bytes: 0,
      limit: 0,
      interval: 60,
      oldest: 0,
      error: '',
    },
    end = Math.floor(Date.now() / 1000),
    selected = {};
  let roomId;
  $: if (!rooms.some((room) => room.id === roomId)) roomId = rooms[0]?.id;
  // Ignore late responses after changing range or leaving this view.
  let generation = 0;
  async function load() {
    const id = ++generation;
    busy = true;
    try {
      const result = await request(`history?hours=${hours}`);
      if (id !== generation) return;
      data = result;
      end = Math.floor(Date.now() / 1000);
      error = '';
      selected = {};
    } catch (e) {
      if (id === generation) error = e.message;
    } finally {
      if (id === generation) busy = false;
    }
  }
  onMount(() => {
    load();
    const timer = setInterval(load, 60000);
    return () => {
      clearInterval(timer);
      generation++;
    };
  });
  $: start = end - hours * 3600;
  $: zone = timezone || Intl.DateTimeFormat().resolvedOptions().timeZone;
  const format = (at, full = false) =>
    new Date(at * 1000).toLocaleString([], {
      timeZone: zone,
      ...(full ? { month: 'short', day: 'numeric' } : {}),
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    });
  const date = (at) =>
    new Date(at * 1000).toLocaleDateString([], {
      timeZone: zone,
      month: 'short',
      day: 'numeric',
    });
  const temperature = (value) => (value == null ? '—' : `${value.toFixed(1)}°`);
  const size = (bytes) =>
    bytes < 1048576
      ? `${(bytes / 1024).toFixed(1)} KiB`
      : `${(bytes / 1048576).toFixed(1)} MiB`;
  const x = (at) => 52 + ((at - start) / (end - start)) * 856;
  function inspect(event, room, points) {
    const box = event.currentTarget.getBoundingClientRect();
    const at = start + ((event.clientX - box.left) / box.width) * (end - start);
    selected = {
      ...selected,
      [room]: points.reduce(
        (best, p) => (Math.abs(p.at - at) < Math.abs(best.at - at) ? p : best),
        points[0],
      ),
    };
  }
</script>

<div class="page-heading history-heading">
  <div>
    <h1>Temperature history</h1>
    <p>Measured temperature and reported valve target · {zone}</p>
  </div>
  <button class="secondary" onclick={load} disabled={busy}>
    {busy ? 'Loading…' : 'Refresh history'}
  </button>
</div>
<div class="history-toolbar">
  <label>
    Time range <select
      aria-label="History time range"
      bind:value={hours}
      onchange={load}
      disabled={busy}
    >
      <option value={1}>Last hour</option><option value={24}>
        24 hours
      </option><option value={168}>7 days</option><option value={720}>
        30 days
      </option><option value={2160}>90 days</option>
    </select>
  </label>
  <div class="history-modes" role="group" aria-label="History series">
    <button
      class:chosen={mode === 'both'}
      aria-pressed={mode === 'both'}
      onclick={() => (mode = 'both')}
    >
      Both
    </button>
    <button
      class:chosen={mode === 'actual'}
      aria-pressed={mode === 'actual'}
      onclick={() => (mode = 'actual')}
    >
      Measured only
    </button>
    <button
      class:chosen={mode === 'target'}
      aria-pressed={mode === 'target'}
      onclick={() => (mode = 'target')}
    >
      Target only
    </button>
  </div>
  {#if data.limit}<span class="history-storage">
      {size(data.bytes)} / {size(data.limit)} · oldest {data.oldest
        ? date(data.oldest)
        : 'none yet'}
    </span>{/if}
</div>
{#if error}<div class="banner error" role="alert">{error}</div>{/if}
{#if data.error}<div class="banner error" role="alert">
    History recording failed: {data.error}. See Logs.
  </div>{/if}
<p class="hint">
  One sample per minute, not one new valve measurement. Values may repeat; gaps
  mean unavailable data or time when this app was stopped. Oldest data rolls off
  at the disk cap. {#if data.interval > 60}Measured values are averaged into {Math.ceil(
      data.interval / 60,
    )}-minute buckets; targets use the last observation.{/if}
</p>
<div
  class="body-tabs room-history-tabs"
  role="tablist"
  tabindex="-1"
  onkeydown={tabKeydown}
  aria-label="History rooms"
>
  {#each rooms as room}<button
      role="tab"
      id={`history-tab-${room.id}`}
      aria-controls={`history-room-${room.id}`}
      aria-selected={roomId === room.id}
      onclick={() => (roomId = room.id)}
    >
      {room.name}
    </button>{/each}
</div>
<div class="history-grid" aria-busy={busy}>
  {#each rooms.filter((room) => room.id === roomId) as room}
    {@const points = data.series.find((s) => s.room === room.id)?.points || []}
    {@const domain = historyDomain(points, mode)}
    {@const y = (v) => 24 + ((domain[1] - v) / (domain[1] - domain[0])) * 176}
    {@const actual = historyPath(points, 'actual', x, y, data.interval)}
    {@const target = historyPath(points, 'target', x, y, data.interval, true)}
    {@const reading = selected[room.id] || points.at(-1)}
    <div
      class="history-card"
      role="tabpanel"
      tabindex="0"
      id={`history-room-${room.id}`}
      aria-labelledby={`history-tab-${room.id}`}
      aria-label={`${room.name} temperature history`}
    >
      <div class="history-card-heading">
        <h2>{room.name}</h2>
        <div class="history-legend">
          {#if mode !== 'target'}<span class="measured-key">
              Measured
            </span>{/if}{#if mode !== 'actual'}<span class="target-key">
              Target
            </span>{/if}
        </div>
      </div>
      {#if points.length}
        <svg
          class="history-chart"
          viewBox="0 0 936 238"
          role="img"
          aria-label={`${room.name}: ${mode === 'both' ? 'measured and target' : mode} temperature over time`}
        >
          <title>
            {room.name} temperature history. {points.length} observations in the selected
            range.
          </title>
          {#each historyTicks(domain) as v}
            <line
              x1="52"
              x2="908"
              y1={y(v)}
              y2={y(v)}
              class="history-grid-line"
            /><text x="42" y={y(v) + 4} text-anchor="end">{v.toFixed(0)}°</text>
          {/each}
          {#each [0, 1, 2, 3, 4] as tick}
            {@const at = start + ((end - start) * tick) / 4}
            <text
              x={x(at)}
              y="225"
              text-anchor={tick === 0 ? 'start' : tick === 4 ? 'end' : 'middle'}
            >
              {hours > 24 ? date(at) : format(at)}
            </text>
          {/each}
          {#if mode !== 'actual'}<path class="history-target" d={target} />{/if}
          {#if mode !== 'target'}<path
              class="history-measured"
              d={actual}
            />{/if}
          {#if reading}
            <line
              x1={x(reading.at)}
              x2={x(reading.at)}
              y1="24"
              y2="200"
              class="history-cursor"
            />
            {#if mode !== 'target' && reading.actual != null && !reading.offline}<circle
                cx={x(reading.at)}
                cy={y(reading.actual)}
                r="3.5"
                class="history-dot"
              />{/if}
            {#if mode !== 'actual' && reading.target != null && !reading.offline}<circle
                cx={x(reading.at)}
                cy={y(reading.target)}
                r="3.5"
                class="history-target-dot"
              />{/if}
          {/if}
          <rect
            role="presentation"
            x="52"
            y="24"
            width="856"
            height="176"
            fill="transparent"
            onpointermove={(event) => inspect(event, room.id, points)}
          />
        </svg>
        <div class="history-reading" aria-live="off">
          <time>{reading ? format(reading.at, true) : ''}</time>
          {#if mode !== 'target'}<span class="measured-key">
              Measured <strong>{temperature(reading?.actual)}</strong>
            </span>{/if}
          {#if mode !== 'actual'}<span class="target-key">
              Target <strong>{temperature(reading?.target)}</strong>
            </span>{/if}
          {#if reading?.offline}<span>
              Cube unavailable
            </span>{:else if reading?.mixed}<span>
              Valve targets differ
            </span>{:else if reading?.cached}<span>
              Includes a repeated last reported value
            </span>{/if}
        </div>
        <details class="history-values">
          <summary>Recent samples</summary>
          <table>
            <thead>
              <tr>
                <th>Time</th><th>Measured</th><th>Target</th><th>
                  Observation
                </th>
              </tr>
            </thead><tbody>
              {#each points.slice(-12).reverse() as point}<tr>
                  <td>{format(point.at, true)}</td><td>
                    {temperature(point.actual)}
                  </td><td>{temperature(point.target)}</td><td>
                    {point.offline
                      ? 'Cube unavailable'
                      : point.mixed
                        ? 'Targets differ'
                        : point.cached
                          ? 'Last reported value repeated'
                          : 'Cube observation'}
                  </td>
                </tr>{/each}
            </tbody>
          </table>
        </details>
      {:else}<div class="history-empty">
          No observations in this range. History starts while MAX! Control is
          running; the first sample appears within a minute.
        </div>{/if}
    </div>
  {/each}
</div>
<p class="hint">
  Storage cap: start with <code>--history-mib 16</code> (1–256 MiB) to change it.
  History is separate from heating programmes and never sends commands to the Cube.
</p>
