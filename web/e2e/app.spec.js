import { test, expect } from './fixtures.js';

const navigation = (page, name) =>
  page
    .getByRole('navigation', { name: 'Main navigation' })
    .getByRole('button', { name, exact: true });
const pointTemperature = (page) =>
  page.getByRole('spinbutton', { name: 'Point temperature' });
const state = async (request, app) =>
  (await request.get(`${app.url}/api/state`)).json();

// These tests use the served, embedded frontend and actual Go API. Route mocks
// below inject only failure/observation scenarios that demo hardware cannot emit.
test('room overview, device details and Cube clock are visible', async ({
  page,
}) => {
  await navigation(page, 'Rooms').click();
  await expect(
    page.getByRole('heading', { name: 'Temperatures' }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Living room', exact: true }),
  ).toBeVisible();
  await expect(page.getByText('Cube time', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Living room', exact: true }).click();
  await expect(
    page.getByRole('heading', { name: 'Room control' }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Valve details' }),
  ).toBeVisible();
});

test('copy a day, undo and revert only selected days without writing hardware', async ({
  page,
  request,
  app,
}) => {
  await page.getByRole('button', { name: 'Edit Wednesday only' }).click();
  await pointTemperature(page).fill('22');
  await page.getByRole('button', { name: 'Edit Tuesday only' }).click();
  await pointTemperature(page).fill('18');
  await page.getByRole('button', { name: 'Edit Wednesday only' }).click();
  await page.getByRole('button', { name: 'Revert Wed edits' }).click();
  await expect(pointTemperature(page)).toHaveValue('16');
  await page.getByRole('button', { name: 'Edit Tuesday only' }).click();
  await expect(pointTemperature(page)).toHaveValue('18');
  await page.getByLabel('Use programme from').selectOption({ label: 'Monday' });
  await page.getByRole('button', { name: 'Replace Tue', exact: true }).click();
  await expect(pointTemperature(page)).toHaveValue('16');
  await page.getByRole('button', { name: 'Undo', exact: true }).click();
  await expect(pointTemperature(page)).toHaveValue('18');
  expect((await state(request, app)).operations).toHaveLength(0);
});

test('mixed days block graph editing until explicitly replaced', async ({
  page,
}) => {
  await page.getByRole('button', { name: 'Edit Wednesday only' }).click();
  await pointTemperature(page).fill('22');
  await page.getByRole('checkbox', { name: 'Include Monday in edit' }).check();
  await expect(pointTemperature(page)).toBeDisabled();
  await page.getByLabel('Use programme from').selectOption({ label: 'Monday' });
  await page
    .getByRole('button', { name: 'Replace Mon, Wed', exact: true })
    .click();
  await expect(pointTemperature(page)).toBeEnabled();
  await expect(pointTemperature(page)).toHaveValue('16');
});

test('keyboard graph edits persist only to selected days and room', async ({
  page,
  request,
  app,
}) => {
  await page.getByRole('button', { name: 'Edit Wednesday only' }).click();
  await page
    .getByRole('button', { name: /^Wednesday point 1,/ })
    .press('ArrowUp');
  await expect(pointTemperature(page)).toHaveValue('16.5');
  await page
    .getByRole('button', { name: 'Apply week to 1 room', exact: true })
    .click();
  await expect(
    page.getByText('Room programme applied in simulator.', { exact: true }),
  ).toBeVisible();
  const snapshot = await state(request, app);
  expect(snapshot.devices[0].schedule[4][0].temperature).toBe(16.5); // wire Wednesday
  expect(snapshot.devices[0].schedule[3][0].temperature).toBe(16);
  expect(snapshot.devices[1].schedule[4][0].temperature).toBe(16);
  await expect(
    page.getByRole('button', { name: 'Revert Wed edits' }),
  ).toBeDisabled();
  await page.reload();
  await page.getByRole('button', { name: 'Edit Wednesday only' }).click();
  await expect(pointTemperature(page)).toHaveValue('16.5');
});

test('manual target and resume use distinct API intent', async ({
  page,
  request,
  app,
}) => {
  await page.getByRole('button', { name: 'Living room', exact: true }).click();
  await page.getByRole('spinbutton', { name: 'Target temperature' }).fill('22');
  await page.getByLabel('Heating mode', { exact: true }).selectOption('manual');
  await page
    .getByRole('button', { name: 'Apply target to room', exact: true })
    .click();
  await expect
    .poll(async () => (await state(request, app)).devices[0].target)
    .toBe(22);
  await page
    .getByRole('button', { name: 'Resume programme now', exact: true })
    .click();
  await expect
    .poll(async () => (await state(request, app)).devices[0].mode)
    .toBe('auto');
  expect((await state(request, app)).operations[0].kind).toBe('resume');
});

test('groups persist across reload and select the intended rooms', async ({
  page,
}) => {
  await page.getByRole('button', { name: 'Room groups', exact: true }).click();
  await page.getByLabel('Group name').fill('Downstairs');
  await page
    .getByRole('checkbox', { name: 'Living room', exact: true })
    .check();
  await page.getByRole('checkbox', { name: 'Kitchen', exact: true }).check();
  await page.getByRole('button', { name: 'Save group', exact: true }).click();
  await expect(
    page.getByRole('heading', { name: 'Downstairs', exact: true }),
  ).toBeVisible();
  await page.reload();
  await page.getByRole('button', { name: 'Room groups', exact: true }).click();
  await page
    .getByRole('button', { name: 'Plan this group', exact: true })
    .click();
  await expect(
    page.getByRole('button', { name: 'Apply week to 2 rooms', exact: true }),
  ).toBeVisible();
});

test('future exception can be scheduled and cancelled without sending a command', async ({
  page,
  request,
  app,
}) => {
  await page.getByRole('button', { name: 'Exceptions', exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill('Weekend away');
  await page.getByLabel('Start now', { exact: true }).uncheck();
  // Dates are relative to today to remain inside the native one-year limit.
  const start = new Date(Date.now() + 86400_000);
  start.setMinutes(0, 0, 0);
  const local = (d) =>
    new Date(d.getTime() - d.getTimezoneOffset() * 60000)
      .toISOString()
      .slice(0, 16);
  await page.getByLabel('Start', { exact: true }).fill(local(start));
  await page
    .getByLabel('End time', { exact: true })
    .fill(local(new Date(start.getTime() + 7200_000)));
  await page
    .getByRole('checkbox', { name: 'Living room', exact: true })
    .check();
  await page
    .getByRole('button', { name: 'Save exception', exact: true })
    .click();
  await expect(
    page.getByRole('heading', { name: 'Weekend away', exact: true }),
  ).toBeVisible();
  await page
    .getByRole('button', { name: 'Cancel exception', exact: true })
    .click();
  await expect(page.getByText('cancelled', { exact: true })).toBeVisible();
  expect((await state(request, app)).operations).toHaveLength(0);
});

test('rejected API writes remain visible and keep the schedule draft', async ({
  page,
}) => {
  await page.route('**/api/apply', (route) =>
    route.fulfill({
      status: 503,
      contentType: 'text/plain',
      body: 'Test: command journal unavailable',
    }),
  );
  await pointTemperature(page).fill('22');
  await page
    .getByRole('button', { name: 'Apply week to 1 room', exact: true })
    .click();
  await expect(
    page.getByText(/Test: command journal unavailable/),
  ).toBeVisible();
  await expect(pointTemperature(page)).toHaveValue('22');
  await expect(
    page.getByRole('button', { name: 'Revert Mon edits' }),
  ).toBeEnabled();
});

test('offline and invalid device observations do not become invented temperatures', async ({
  page,
}) => {
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const snapshot = await response.json();
    snapshot.connected = false;
    snapshot.error = 'Test: connection refused';
    snapshot.devices[0].actual = null;
    snapshot.devices[0].valid = false;
    snapshot.devices[0].target = null;
    await route.fulfill({ response, json: snapshot });
  });
  await page.reload();
  await expect(
    page.getByRole('status').filter({ hasText: 'Test: connection refused' }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Apply week to 1 room' }),
  ).toBeDisabled();
  await navigation(page, 'Rooms').click();
  await expect(
    page.getByText('No measurement reported', { exact: true }),
  ).toBeVisible();
});

test('two valves have one programme and separate missing-reading and battery details', async ({
  page,
}) => {
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const snapshot = await response.json();
    const second = structuredClone(snapshot.devices[0]);
    second.address = 'abcdef';
    second.name = 'Second valve';
    second.actual = null;
    second.temperatureReported = false;
    second.batteryLow = true;
    snapshot.devices.push(second);
    await route.fulfill({ response, json: snapshot });
  });
  await page.reload();
  await expect(page.getByLabel('Room programme').locator('option')).toHaveCount(
    4,
  );
  await page.getByRole('button', { name: 'Living room', exact: true }).click();
  await expect(
    page.getByText('One programme · 2 valves', { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText(/1 of 2 valve temperatures available/),
  ).toBeVisible();
  await expect(page.getByText('Second valve', { exact: true })).toBeVisible();
  await expect(
    page.getByText('Not reported by Cube', { exact: true }),
  ).toBeVisible();
  await expect(page.getByText('Low battery', { exact: true })).toBeVisible();
  await expect(
    page.getByRole('spinbutton', { name: 'Target temperature' }),
  ).toHaveCount(1);
});

test('settings explain connection modes and hardware network limitations', async ({
  page,
}) => {
  await navigation(page, 'Settings').click();
  await expect(
    page.getByRole('heading', { name: 'Clock & timezone', exact: true }),
  ).toBeVisible();
  await page
    .getByLabel('Find the Cube', { exact: true })
    .selectOption('manual');
  await expect(
    page.getByLabel('IP address or hostname', { exact: true }),
  ).toBeVisible();
  await page
    .getByText('Cube DHCP / static addressing', { exact: true })
    .click();
  await expect(
    page.getByText(/Direct DHCP\/static writes are not enabled/),
  ).toBeVisible();
});

test('logs can be filtered and backup export contains actual application state', async ({
  page,
}) => {
  await navigation(page, 'Logs').click();
  await page
    .getByRole('textbox', { name: 'Filter logs' })
    .fill('no-such-message-12345');
  await expect(
    page.getByText('No matching log entries.', { exact: true }),
  ).toBeVisible();
  const downloadPromise = page.waitForEvent('download');
  await page.getByRole('link', { name: 'Download logs', exact: true }).click();
  expect((await downloadPromise).suggestedFilename()).toBe(
    'max-control-logs.jsonl',
  );
  await navigation(page, 'Rooms').click();
  const backupPromise = page.waitForEvent('download');
  await page
    .getByRole('link', { name: 'Download backup', exact: true })
    .click();
  const backup = await backupPromise;
  const stream = await backup.createReadStream();
  let content = '';
  for await (const part of stream) content += part;
  const data = JSON.parse(content);
  expect(data.cube.demo).toBe(true);
  expect(data.cube.rooms).toHaveLength(4);
  expect(data.planner.groups).toEqual([]);
});

test('an unverified operation keeps the draft and original revert baseline', async ({
  page,
}) => {
  let status = 'accepted';
  await page.route('**/api/apply', (route) =>
    route.fulfill({ json: [{ room: 1, operation: 'test-operation' }] }),
  );
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const snapshot = await response.json();
    snapshot.operations = [
      {
        id: 'test-operation',
        kind: 'schedule',
        status,
        device: '000001',
        at: new Date().toISOString(),
      },
    ];
    await route.fulfill({ response, json: snapshot });
  });
  await pointTemperature(page).fill('22');
  await page
    .getByRole('button', { name: 'Apply week to 1 room', exact: true })
    .click();
  await expect(pointTemperature(page)).toBeDisabled();
  status = 'unverified';
  await expect(
    page.getByText('Programme unverified. Inspect Activity before retrying.', {
      exact: true,
    }),
  ).toBeVisible({ timeout: 10_000 });
  await expect(pointTemperature(page)).toHaveValue('22');
  await page.getByRole('button', { name: 'Revert Mon edits' }).click();
  await expect(pointTemperature(page)).toHaveValue('16');
});

test('external room changes block a stale target until latest values are chosen', async ({
  page,
}) => {
  await page.getByRole('button', { name: 'Living room', exact: true }).click();
  await page.getByRole('spinbutton', { name: 'Target temperature' }).fill('22');
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const snapshot = await response.json();
    snapshot.devices[0].target = 19;
    await route.fulfill({ response, json: snapshot });
  });
  await expect(
    page.getByRole('button', { name: 'Use latest values', exact: true }),
  ).toBeVisible({ timeout: 10_000 });
  await expect(
    page.getByRole('button', { name: 'Apply target to room', exact: true }),
  ).toBeDisabled();
  await page
    .getByRole('button', { name: 'Use latest values', exact: true })
    .click();
  await expect(
    page.getByRole('spinbutton', { name: 'Target temperature' }),
  ).toHaveValue('19');
});

test('dragging a graph point updates the draft and Undo restores it', async ({
  page,
  request,
  app,
}) => {
  const handle = page.getByRole('button', { name: /^Monday point 2,/ });
  await handle.scrollIntoViewIfNeeded();
  const box = await handle.boundingBox();
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(
    box.x + box.width / 2 + 15,
    box.y + box.height / 2 - 25,
    { steps: 5 },
  );
  await page.mouse.up();
  await expect(pointTemperature(page)).not.toHaveValue('21');
  await page.getByRole('button', { name: 'Undo', exact: true }).click();
  await expect(
    page.getByRole('button', { name: /^Monday point 2, 06:00, 21 degrees/ }),
  ).toBeVisible();
  expect((await state(request, app)).operations).toHaveLength(0);
});

test('day colours survive navigation after a programme splits', async ({
  page,
}) => {
  await page.getByRole('button', { name: 'Edit Monday only' }).click();
  await pointTemperature(page).fill('22');
  const colours = () =>
    page
      .locator('.day-tile')
      .evaluateAll((tiles) => tiles.map((tile) => tile.getAttribute('style')));
  const before = await colours();
  expect(new Set(before).size).toBe(2);
  await navigation(page, 'Logs').click();
  await navigation(page, 'Schedules').click();
  expect(await colours()).toEqual(before);
});

test('history records actual backend observations and toggles both series', async ({
  page,
  request,
  app,
}) => {
  await navigation(page, 'History').click();
  await expect(
    page.getByRole('heading', { name: 'Temperature history', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('img', {
      name: 'Living room: measured and target temperature over time',
    }),
  ).toBeVisible();
  const response = await request.get(`${app.url}/api/history?hours=24`);
  const data = await response.json();
  expect(data.series).toHaveLength(4);
  expect(data.bytes).toBeLessThanOrEqual(data.limit);
  await page.getByRole('button', { name: 'Target only', exact: true }).click();
  await expect(
    page.getByRole('img', {
      name: 'Living room: target temperature over time',
    }),
  ).toBeVisible();
  await expect(page.locator('.history-measured')).toHaveCount(0);
  await page
    .getByRole('button', { name: 'Measured only', exact: true })
    .click();
  await expect(page.locator('.history-target')).toHaveCount(0);
  await page.getByRole('button', { name: 'Both', exact: true }).click();
  await page
    .getByRole('combobox', { name: 'History time range' })
    .selectOption('168');
  await expect(
    page.getByRole('img', {
      name: 'Living room: measured and target temperature over time',
    }),
  ).toBeVisible();
  expect((await state(request, app)).operations).toHaveLength(0);
});

test('history handles empty rooms, missing series and failed reads explicitly', async ({
  page,
}) => {
  await page.route('**/api/history?*', (route) =>
    route.fulfill({
      json: {
        series: [],
        bytes: 0,
        limit: 16777216,
        interval: 60,
        oldest: 0,
        error: '',
      },
    }),
  );
  await navigation(page, 'History').click();
  await expect(page.getByText(/No observations in this range/)).toHaveCount(4);
  await page.unroute('**/api/history?*');
  await page.route('**/api/history?*', (route) =>
    route.fulfill({
      status: 503,
      body: 'Test: history disk unavailable',
      contentType: 'text/plain',
    }),
  );
  await page
    .getByRole('button', { name: 'Refresh history', exact: true })
    .click();
  await expect(
    page
      .getByRole('alert')
      .filter({ hasText: 'Test: history disk unavailable' }),
  ).toBeVisible();
  await navigation(page, 'Schedules').click();
  await expect(
    page.getByRole('heading', { name: 'Weekly schedule', exact: true }),
  ).toBeVisible();
});
