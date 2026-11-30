<script>
  import { tabKeydown } from './tabs.js';
  // Device diagnostics and logs share observations but have separate views.
  export let state, thermostats, logData, age, fmt, checkCube;
  export let notice = '',
    logLevel = 'INFO',
    logSearch = '';
  let tab = 'logs';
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
</script>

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
<div
  class="body-tabs"
  role="tablist"
  tabindex="-1"
  onkeydown={tabKeydown}
  aria-label="Diagnostics views"
>
  <button
    role="tab"
    id="logs-tab"
    aria-controls="logs-panel"
    aria-selected={tab === 'logs'}
    onclick={() => (tab = 'logs')}
  >
    Logs
  </button>
  <button
    role="tab"
    id="devices-tab"
    aria-controls="devices-panel"
    aria-selected={tab === 'devices'}
    onclick={() => (tab = 'devices')}
  >
    Devices
  </button>
</div>
{#if tab === 'devices'}<div
    role="tabpanel"
    tabindex="0"
    id="devices-panel"
    aria-labelledby="devices-tab"
  >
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
      thermostat readings. A missing temperature field does not prove a radio
      failure.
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
                    tab = 'logs';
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
                  d.deviceError
                    ? `Cube command error${d.errorDetail ? ': ' + d.errorDetail : ''}`
                    : '',
                ]
                  .filter(Boolean)
                  .join(', ') || '—'}
              </td>
            </tr>{/each}
        </tbody>
      </table>
    </div>
  </div>{:else}<div
    class="logs-pane"
    role="tabpanel"
    tabindex="0"
    id="logs-panel"
    aria-labelledby="logs-tab"
  >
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
      </code> and rotate at 1 MiB, keeping one previous file. Updates every 3 seconds.
    </p>
  </div>{/if}
