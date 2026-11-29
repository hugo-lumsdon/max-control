import { tableColumns, defaultColumns } from './room-table.js';
// Presentation stays in this browser and never changes Cube configuration.
export function readRoomView() {
  try {
    return {
      mode:
        JSON.parse(localStorage.getItem('max-control-room-view') || '{}')
          ?.mode === 'table'
          ? 'table'
          : 'cards',
    };
  } catch {
    return { mode: 'cards' };
  }
}
export function saveRoomView(value) {
  try {
    localStorage.setItem(
      'max-control-room-view',
      JSON.stringify({ mode: value.mode }),
    );
  } catch {
    /* Storage may be disabled. */
  }
}
export function readTableView() {
  let value;
  try {
    value = JSON.parse(localStorage.getItem('max-control-room-table') || '{}');
  } catch {
    value = {};
  }
  const keys = tableColumns.map((column) => column.key);
  const visible = Array.isArray(value?.visible)
    ? value.visible.filter((key) => keys.includes(key))
    : defaultColumns;
  return {
    version: 2,
    sort:
      (keys.includes(value?.sort) || value?.sort === 'manual') &&
      value.sort !== 'actions'
        ? value.sort
        : 'manual',
    descending: value?.descending === true,
    visible: [...new Set(['name', 'actions', ...visible])],
    widths: Object.fromEntries(
      tableColumns.map((column) => [
        column.key,
        Math.max(
          80,
          Math.min(
            420,
            Number(value?.version === 2 ? value.widths?.[column.key] : 0) ||
              column.width,
          ),
        ),
      ]),
    ),
  };
}
export function saveTableView(value) {
  try {
    localStorage.setItem('max-control-room-table', JSON.stringify(value));
  } catch {
    /* Keep the session view when storage is restricted. */
  }
}
