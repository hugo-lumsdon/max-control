<script>
  import { readTableView, saveTableView } from './room-view.js';
  import { layoutSections } from './room-layout.js';
  import RoomTableRow from './RoomTableRow.svelte';
  import { tableColumns, defaultColumns, roomValue } from './room-table.js';
  export let rooms = [],
    connected = false;
  export let operations = [];
  export let layout = { groups: [], order: [], placements: {} };
  export let drafts = new Map();
  export let onReload = async () => {};
  export let onLogs = () => {};
  export let onProgramme = () => {};
  let view = readTableView(),
    resizing;
  $: saveTableView(view);
  $: columns = tableColumns.filter((column) =>
    view.visible.includes(column.key),
  );
  // Missing values stay last in either direction; numeric temperatures sort numerically.
  $: sorted = [...rooms].sort((a, b) => {
    if (view.sort === 'manual') return 0;
    const value = (room) =>
      view.sort === 'floor'
        ? layout.groups.find((group) => group.id === layout.placements[room.id])
            ?.name || ''
        : roomValue(room, view.sort);
    const left = value(a),
      right = value(b);
    if (left == null || right == null)
      return left == null ? (right == null ? 0 : 1) : -1;
    const compared =
      typeof left === 'number'
        ? left - right
        : String(left).localeCompare(String(right));
    return view.descending ? -compared : compared;
  });
  function sort(key) {
    view = {
      ...view,
      sort: view.sort === key && view.descending ? 'manual' : key,
      descending: view.sort === key && !view.descending,
    };
  }
  function resize(index, width) {
    const widths = { ...view.widths };
    widths[index] = Math.max(80, Math.min(420, width));
    view = { ...view, widths };
  }
  function beginResize(event, index) {
    if (event.button !== 0) return;
    event.preventDefault();
    resizing = { index, x: event.clientX, width: view.widths[index] };
    event.currentTarget.setPointerCapture(event.pointerId);
  }
  function moveResize(event) {
    if (resizing)
      resize(resizing.index, resizing.width + event.clientX - resizing.x);
  }
  function keyResize(event, index) {
    if (!['ArrowLeft', 'ArrowRight'].includes(event.key)) return;
    event.preventDefault();
    resize(index, view.widths[index] + (event.key === 'ArrowRight' ? 10 : -10));
  }
</script>

<div class="room-table-layout">
  <details class="table-columns">
    <summary>Columns ({columns.length})</summary>
    <div class="table-column-options">
      <div>
        <button
          class="text-button"
          onclick={() =>
            (view = {
              ...view,
              visible: tableColumns.map((column) => column.key),
            })}
        >
          Show all
        </button><button
          class="text-button"
          onclick={() =>
            (view = {
              ...view,
              visible: defaultColumns,
              widths: Object.fromEntries(
                tableColumns.map((column) => [column.key, column.width]),
              ),
            })}
        >
          Reset columns
        </button><button
          class="text-button"
          onclick={() =>
            (view = { ...view, sort: 'manual', descending: false })}
        >
          Use card order
        </button>
      </div>
      {#each tableColumns as column}<label>
          <input
            type="checkbox"
            checked={view.visible.includes(column.key)}
            disabled={column.key === 'name' || column.key === 'actions'}
            onchange={(event) =>
              (view = {
                ...view,
                visible: event.target.checked
                  ? [...view.visible, column.key]
                  : view.visible.filter((key) => key !== column.key),
              })}
          />{column.label}
        </label>{/each}
    </div>
  </details>
  <div class="room-table-scroll">
    <table
      class="room-table"
      aria-label="Room temperatures"
      style={`width:${columns.reduce((sum, column) => sum + view.widths[column.key], 0)}px`}
    >
      <colgroup>
        {#each columns as column}<col
            style={`width:${view.widths[column.key]}px`}
          />{/each}
      </colgroup>
      <thead>
        <tr>
          {#each columns as column, index}<th
              scope="col"
              aria-sort={view.sort === column.key
                ? view.descending
                  ? 'descending'
                  : 'ascending'
                : 'none'}
            >
              <button
                class="column-sort"
                disabled={column.key === 'actions'}
                onclick={() => sort(column.key)}
              >
                {column.label}<span aria-hidden="true">
                  {view.sort === column.key
                    ? view.descending
                      ? '↓'
                      : '↑'
                    : ''}
                </span>
              </button>
              <button
                class="column-resize"
                aria-label={`Resize ${column.label} column`}
                title="Drag to resize, or use left/right arrow keys"
                onpointerdown={(event) => beginResize(event, column.key)}
                onpointermove={moveResize}
                onpointerup={() => (resizing = null)}
                onpointercancel={() => (resizing = null)}
                onkeydown={(event) => keyResize(event, column.key)}
              ></button>
            </th>{/each}
        </tr>
      </thead>
      <tbody>
        {#each layoutSections(sorted, layout) as section}
          {#if layout.groups.length && section.rooms.length}<tr
              class="table-layout-heading"
            >
              <th colspan={columns.length} scope="rowgroup">{section.name}</th>
            </tr>{/if}
          {#each section.rooms as room (room.id)}<RoomTableRow
              {room}
              {columns}
              floor={layout.groups.find(
                (group) => group.id === layout.placements[room.id],
              )?.name || 'Other rooms'}
              {connected}
              {operations}
              {drafts}
              {onReload}
              {onLogs}
              onProgramme={() => onProgramme(room)}
            />{/each}
        {/each}
      </tbody>
    </table>
  </div>
</div>
