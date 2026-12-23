import { test, expect } from './fixtures.js';

const navigation = (page, name) =>
  page
    .getByRole('navigation', { name: 'Main navigation' })
    .getByRole('button', { name, exact: true });
const filterRoom = async (page, name) => {
  await navigation(page, 'Rooms').click();
  await page
    .getByLabel('Filter rooms', { exact: true })
    .selectOption({ label: name });
};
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
    page.getByRole('heading', { name: 'Rooms', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Living room', exact: true }),
  ).toBeVisible();
  await expect(page.getByText('Cube time', { exact: true })).toBeVisible();
  await filterRoom(page, 'Living room');
  await expect(
    page.getByRole('spinbutton', { name: 'Target temperature' }),
  ).toBeVisible();
  await page.getByRole('tab', { name: 'Valve details', exact: true }).click();
  await expect(
    page.getByText('Radiator thermostat', { exact: true }),
  ).toBeVisible();
});

test('font is bundled and sidebar contains no individual room links', async ({
  page,
}) => {
  await page.evaluate(() => document.fonts.ready);
  expect(
    await page.evaluate(() => document.fonts.check('14px "Geist Variable"')),
  ).toBe(true);
  await expect(
    page.getByRole('button', { name: 'Living room', exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole('button', { name: 'Open logs', exact: true }),
  ).toHaveCount(0);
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
    page.getByText(
      'Programme confirmed for all selected rooms by Cube readback.',
      { exact: true },
    ),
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
  await filterRoom(page, 'Living room');
  await page.getByRole('spinbutton', { name: 'Target temperature' }).fill('22');
  await page
    .getByRole('group', { name: 'Heating mode', exact: true })
    .getByRole('button', { name: 'Manual', exact: true })
    .click();
  await page.getByRole('button', { name: 'Set', exact: true }).click();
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
  await navigation(page, 'Rooms').click();
  await page.getByRole('tab', { name: /^Groups/ }).click();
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
  await navigation(page, 'Rooms').click();
  await page.getByRole('tab', { name: /^Groups/ }).click();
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
  await page.getByRole('tab', { name: 'New exception', exact: true }).click();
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

test('empty Cube metadata warns without blocking pairing and recovers on polling', async ({
  page,
  request,
  app,
}) => {
  let empty = true;
  const warning =
    'Cube returned no room or device list (empty M: frame). If rooms are missing unexpectedly, check or restart the Cube before pairing devices again.';
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const snapshot = await response.json();
    if (empty) {
      snapshot.rooms = [];
      snapshot.devices = [];
      snapshot.configurationWarning = warning;
    }
    await route.fulfill({ response, json: snapshot });
  });
  await page.reload();
  await expect(
    page.getByRole('alert').filter({ hasText: warning }),
  ).toBeVisible();
  await expect(
    page.getByText('The Cube has not supplied any valve programmes.'),
  ).toBeVisible();
  await expect(page.getByText(/Waiting for the Cube at/)).toHaveCount(0);
  await navigation(page, 'Rooms').click();
  await expect(
    page.getByRole('heading', { name: 'Living room', exact: true }),
  ).toHaveCount(0);
  await page.getByRole('button', { name: 'Add device', exact: true }).click();
  await page.getByLabel('Device name', { exact: true }).fill('New valve');
  await page.getByLabel('New room name', { exact: true }).fill('New room');
  await expect(
    page.getByRole('button', { name: 'Start pairing', exact: true }),
  ).toBeEnabled();
  // A later observation restores rooms without a page reload or any hardware write.
  await navigation(page, 'Rooms').click();
  empty = false;
  await expect(
    page.getByRole('alert').filter({ hasText: warning }),
  ).toHaveCount(0);
  await expect(
    page.getByRole('heading', { name: 'Living room', exact: true }),
  ).toBeVisible();
  expect((await state(request, app)).operations).toHaveLength(0);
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
  await filterRoom(page, 'Living room');
  await expect(
    page
      .getByRole('group', { name: 'Heating mode', exact: true })
      .getByRole('button', { name: 'Auto', exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByText('Control unavailable · check device details', {
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Resume programme now', exact: true }),
  ).toHaveCount(0);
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
  await expect(
    page
      .getByLabel('Weekly schedule', { exact: true })
      .locator('optgroup option'),
  ).toHaveCount(4);
  await filterRoom(page, 'Living room');
  await expect(page.getByText('2 valves', { exact: true })).toBeVisible();
  await expect(
    page.getByText(/1 of 2 valve temperatures available/),
  ).toBeVisible();
  await page.getByRole('tab', { name: 'Valve 2', exact: true }).click();
  await expect(page.getByText('Second valve', { exact: true })).toBeVisible();
  await expect(page.getByText('—', { exact: true })).toBeVisible();
  await expect(page.getByText('Low battery', { exact: true })).toBeVisible();
  await page.getByRole('tab', { name: 'Control', exact: true }).click();
  await expect(
    page.getByRole('spinbutton', { name: 'Target temperature' }),
  ).toHaveCount(1);
});

test('settings explain connection modes and hardware network limitations', async ({
  page,
}) => {
  await navigation(page, 'Settings').click();
  await expect(
    page.getByRole('heading', { name: 'Connection', exact: true }),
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

test('logs can be filtered and configuration export excludes observations', async ({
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
  await navigation(page, 'Settings').click();
  await page.getByRole('tab', { name: 'Configuration', exact: true }).click();
  const backupPromise = page.waitForEvent('download');
  await page
    .getByRole('link', { name: 'Download configuration', exact: true })
    .click();
  const backup = await backupPromise;
  const stream = await backup.createReadStream();
  let content = '';
  for await (const part of stream) content += part;
  const data = JSON.parse(content);
  expect(data.version).toBe(1);
  expect(data.settings.connectionMode).toBe('auto');
  expect(data.groups).toEqual([]);
  expect(data.cube).toBeUndefined();
  expect(data.exceptions).toBeUndefined();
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
    page.getByText(
      'Programme needs attention: Living room: unverified. Inspect Activity before retrying.',
      {
        exact: true,
      },
    ),
  ).toBeVisible({ timeout: 10_000 });
  await expect(pointTemperature(page)).toHaveValue('22');
  await page.getByRole('button', { name: 'Revert Mon edits' }).click();
  await expect(pointTemperature(page)).toHaveValue('16');
});

test('external room changes block a stale target until latest values are chosen', async ({
  page,
}) => {
  await filterRoom(page, 'Living room');
  await page.getByRole('spinbutton', { name: 'Target temperature' }).fill('22');
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const snapshot = await response.json();
    snapshot.devices[0].target = 19;
    const wall = structuredClone(snapshot.devices[0]);
    wall.address = 'abcdef';
    wall.type = 3;
    wall.name = 'New wall thermostat';
    snapshot.devices.push(wall);
    await route.fulfill({ response, json: snapshot });
  });
  await expect(
    page.getByRole('button', { name: 'Use latest values', exact: true }),
  ).toBeVisible({ timeout: 10_000 });
  await expect(
    page.getByRole('button', { name: 'Set', exact: true }),
  ).toBeDisabled();
  await page
    .getByRole('button', { name: 'Use latest values', exact: true })
    .click();
  await expect(
    page.getByRole('spinbutton', { name: 'Target temperature' }),
  ).toHaveValue('19');
  await navigation(page, 'Schedules').click();
  await expect(page.getByLabel('Weekly schedule', { exact: true })).toHaveValue(
    'abcdef',
  );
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
  await expect(page.getByText(/No observations in this range/)).toHaveCount(1);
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

test('configuration restore previews replacement and sends no heating commands', async ({
  page,
  request,
  app,
}) => {
  await request.post(`${app.url}/api/groups`, {
    data: { name: 'Saved selection', rooms: [1, 2] },
  });
  const config = await (await request.get(`${app.url}/api/backup`)).json();
  await request.delete(`${app.url}/api/groups/${config.groups[0].id}`);
  await navigation(page, 'Settings').click();
  await page.getByRole('tab', { name: 'Configuration', exact: true }).click();
  await page.getByLabel('Restore from a configuration file').setInputFiles({
    name: 'config.json',
    mimeType: 'application/json',
    buffer: Buffer.from(JSON.stringify(config)),
  });
  await expect(
    page.getByRole('button', { name: 'Restore configuration', exact: true }),
  ).toBeVisible();
  expect(
    (await (await request.get(`${app.url}/api/planner`)).json()).groups,
  ).toEqual([]);
  await page
    .getByRole('button', { name: 'Restore configuration', exact: true })
    .click();
  await expect(
    page.getByRole('status').filter({ hasText: 'Configuration restored' }),
  ).toBeVisible();
  expect(
    (await (await request.get(`${app.url}/api/planner`)).json()).groups,
  ).toEqual(config.groups);
  expect((await state(request, app)).operations).toHaveLength(0);
  await page.getByLabel('Restore from a configuration file').setInputFiles({
    name: 'invalid.json',
    mimeType: 'application/json',
    buffer: Buffer.from('{broken'),
  });
  await expect(
    page.getByRole('button', { name: 'Restore configuration', exact: true }),
  ).toHaveCount(0);
});

test('desktop primary screens fit the window without duplicate navigation', async ({
  page,
}) => {
  for (const viewport of [
    { width: 1280, height: 800 },
    { width: 1024, height: 768 },
    { width: 854, height: 759 },
  ]) {
    await page.setViewportSize(viewport);
    for (const name of [
      'Schedules',
      'Rooms',
      'History',
      'Logs',
      'Settings',
      'Activity',
    ]) {
      await navigation(page, name).click();
      await expect
        .poll(
          () =>
            page.evaluate(
              () => document.documentElement.scrollHeight <= innerHeight + 2,
            ),
          { message: `${name} should fit the desktop window` },
        )
        .toBe(true);
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true);
    }
  }
  await navigation(page, 'Schedules').click();
  await expect(page.getByText('Period values', { exact: true })).toHaveCount(0);
  await expect(
    page.getByRole('button', { name: 'Open logs', exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole('link', { name: 'Download configuration', exact: true }),
  ).toHaveCount(0);
});

test('logs scroll independently and keep search and severity visible', async ({
  page,
}) => {
  const entries = Array.from({ length: 200 }, (_, i) => ({
    at: new Date().toISOString(),
    level: i % 2 ? 'INFO' : 'ERROR',
    component: 'test',
    message: `Diagnostic record ${i}`,
  }));
  await page.route('**/api/logs', (route) =>
    route.fulfill({ json: { entries, path: 'demo/logs', fileError: '' } }),
  );
  await navigation(page, 'Logs').click();
  const stream = page.getByRole('log', { name: 'Application logs' });
  await expect
    .poll(() => stream.evaluate((el) => el.scrollHeight > el.clientHeight))
    .toBe(true);
  await stream.evaluate((el) => (el.scrollTop = el.scrollHeight));
  await expect(page.getByLabel('Filter logs')).toBeInViewport();
  await expect(page.getByLabel('Log level')).toBeInViewport();
  await page.getByLabel('Log level').selectOption('ERROR');
  await page.getByLabel('Filter logs').fill('record 198');
  await expect(stream.locator('.log-line')).toHaveCount(1);
  await page.getByRole('tab', { name: 'Devices', exact: true }).click();
  await expect(
    page.getByRole('heading', { name: 'Device status', exact: true }),
  ).toBeVisible();
  await page.getByRole('tab', { name: 'Devices', exact: true }).press('Home');
  await expect(
    page.getByRole('tab', { name: 'Logs', exact: true }),
  ).toHaveAttribute('aria-selected', 'true');
});

test('narrow layouts keep navigation within the screen', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  for (const name of ['Schedules', 'Rooms', 'History', 'Logs', 'Settings']) {
    await navigation(page, name).click();
    await expect(navigation(page, name)).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth + 1,
      ),
      `${name} horizontal overflow`,
    ).toBe(true);
  }
  await page
    .getByRole('tab', { name: 'Clock & timezone', exact: true })
    .click();
  await expect(
    page.getByRole('button', { name: 'Save Cube clock', exact: true }),
  ).toBeVisible();
});

test('presets load as drafts, save edits and survive reload without hardware writes', async ({
  page,
  request,
  app,
}) => {
  await page
    .getByLabel('Weekly schedule', { exact: true })
    .selectOption({ label: 'Weekend daytime' });
  await expect(
    page.getByText('Unsaved changes', { exact: true }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Edit Saturday only' }).click();
  await pointTemperature(page).fill('18');
  await page.getByText('Save…', { exact: true }).click();
  await page
    .getByLabel('Weekly schedule name', { exact: true })
    .fill('My weekends');
  await page.getByRole('button', { name: 'Save as new…', exact: true }).click();
  await expect(
    page.getByRole('status').filter({ hasText: 'Weekly schedule saved.' }),
  ).toBeVisible();
  await page.reload();
  await page
    .getByLabel('Weekly schedule', { exact: true })
    .selectOption({ label: 'My weekends' });
  await page.getByRole('button', { name: 'Edit Saturday only' }).click();
  await expect(pointTemperature(page)).toHaveValue('18');
  const config = await (await request.get(`${app.url}/api/backup`)).json();
  expect(config.presets.find((p) => p.name === 'My weekends')).toBeTruthy();
  await page.getByText('Save…', { exact: true }).click();
  await page
    .getByRole('button', { name: 'Delete saved week', exact: true })
    .click();
  await expect(page.getByLabel('Weekly schedule', { exact: true })).toHaveValue(
    'draft',
  );
  await expect(pointTemperature(page)).toHaveValue('18');

  expect((await state(request, app)).operations).toHaveLength(0);
});

test('room filters keep controls on the combined screen and open only the shared schedule editor', async ({
  page,
}) => {
  await navigation(page, 'Rooms').click();
  await expect(page.locator('.room-card')).toHaveCount(4);
  await page.getByLabel('Search rooms').fill('kitchen');
  await expect(page.locator('.room-card')).toHaveCount(1);
  await page
    .getByRole('button', { name: 'Edit Kitchen programme', exact: true })
    .click();
  await expect(page.getByLabel('Weekly schedule', { exact: true })).toHaveValue(
    '000002',
  );
  await page
    .getByLabel('Weekly schedule', { exact: true })
    .selectOption('000003');
  await page.locator('.destination-menu > summary').click();
  await expect(
    page
      .locator('.destination-panel')
      .getByRole('checkbox', { name: 'Bedroom', exact: true }),
  ).toBeChecked();
  await expect(
    page
      .locator('.destination-panel')
      .getByRole('checkbox', { name: 'Kitchen', exact: true }),
  ).not.toBeChecked();
  await page.locator('.destination-menu > summary').click();
  await expect(page.locator('.graph-editor')).toHaveCount(1);
  await navigation(page, 'Rooms').click();
  await expect(page.locator('.graph-editor')).toHaveCount(0);
  await page.getByLabel('Search rooms').fill('');
  await page.getByLabel('Filter rooms', { exact: true }).selectOption('3');
  await expect(
    page.getByRole('heading', { name: 'Bedroom', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('spinbutton', { name: 'Target temperature' }),
  ).toHaveCount(1);
});

test('pairing adds a simulated valve to the shared room and supports cancellation', async ({
  page,
  request,
  app,
}) => {
  await navigation(page, 'Rooms').click();
  await page.getByRole('button', { name: 'Add device', exact: true }).click();
  await expect(
    page.getByRole('heading', { name: 'Add a device', exact: true }),
  ).toBeVisible();
  await page.getByLabel('Device name', { exact: true }).fill('Extra radiator');
  await page.getByLabel('Room', { exact: true }).selectOption('1');
  await page
    .getByRole('button', { name: 'Start pairing', exact: true })
    .click();
  await expect(
    page.getByRole('heading', { name: 'Device added', exact: true }),
  ).toBeVisible({ timeout: 10000 });
  expect((await state(request, app)).devices).toHaveLength(5);
  await navigation(page, 'Rooms').click();
  await page.getByLabel('Filter rooms').selectOption('1');
  await expect(page.getByText('2 valves', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Add device', exact: true }).click();
  await page
    .getByLabel('Device name', { exact: true })
    .fill('Cancelled device');
  await page
    .getByRole('button', { name: 'Start pairing', exact: true })
    .click();
  await page
    .getByRole('button', { name: 'Cancel pairing', exact: true })
    .click();
  await expect(
    page.getByRole('heading', { name: 'Pairing cancelled', exact: true }),
  ).toBeVisible();
  expect((await state(request, app)).devices).toHaveLength(5);
});

test('room cards stay fixed, have bottom tabs and never scroll internally', async ({
  page,
  request,
  app,
}) => {
  await navigation(page, 'Rooms').click();
  const cards = page.locator('.room-grid > .room-card');
  const heights = await cards.evaluateAll((nodes) =>
    nodes.map((node) => node.getBoundingClientRect().height),
  );
  expect(new Set(heights).size).toBe(1);
  await expect(page.getByLabel('Room card size', { exact: true })).toHaveCount(
    0,
  );
  const card = cards.filter({
    has: page.getByRole('heading', { name: 'Living room', exact: true }),
  });
  await card.getByLabel('Target temperature', { exact: true }).fill('23');
  await card.getByRole('tab', { name: 'Valve details', exact: true }).click();
  await expect(
    card.getByText('Radiator thermostat', { exact: true }),
  ).toBeVisible();
  const overflow = await card.evaluate((node) => {
    const pane = node.querySelector('.room-card-content');
    return (
      pane.scrollHeight > pane.clientHeight + 1 ||
      pane.scrollWidth > pane.clientWidth + 1
    );
  });
  expect(overflow).toBe(false);
  const footer = await card.evaluate(
    (node) =>
      node.getBoundingClientRect().bottom -
      node.querySelector('[role=tablist]').getBoundingClientRect().bottom,
  );
  expect(footer).toBeLessThanOrEqual(2);
  await card.getByRole('tab', { name: 'Control', exact: true }).click();
  await expect(
    card.getByLabel('Target temperature', { exact: true }),
  ).toHaveValue('23');
  expect(
    await card.evaluate((node) => {
      const pane = node.querySelector('.room-card-content');
      return pane.scrollHeight > pane.clientHeight + 1;
    }),
  ).toBe(false);
  await page.getByLabel('Room display', { exact: true }).selectOption('table');
  await expect(
    page.getByLabel('Target temperature for Living room', { exact: true }),
  ).toHaveValue('23');
  await expect(page.locator('.room-card')).toHaveCount(0);
  await page.getByLabel('Room display', { exact: true }).selectOption('cards');
  await expect(
    card.getByLabel('Target temperature', { exact: true }),
  ).toHaveValue('23');
  expect((await state(request, app)).operations).toHaveLength(0);
});

test('table view has inline controls, optional details and remembered columns', async ({
  page,
  request,
  app,
}) => {
  await navigation(page, 'Rooms').click();
  await page.getByLabel('Room display', { exact: true }).selectOption('table');
  const table = page.getByRole('table', { name: 'Room temperatures' });
  await expect(table.getByRole('row')).toHaveCount(5);
  await expect(page.locator('.room-card')).toHaveCount(0);
  await table
    .getByRole('button', { name: 'View Bedroom details', exact: true })
    .click();
  await expect(table.getByRole('row')).toHaveCount(6);
  await page
    .getByLabel('Filter rooms', { exact: true })
    .selectOption({ label: 'Living room' });
  await expect(table.getByRole('row')).toHaveCount(2);
  await expect(
    page.getByLabel('Target temperature for Living room', { exact: true }),
  ).toBeVisible();
  await page.getByText(/^Columns \(/).click();
  await page.getByRole('checkbox', { name: 'RF address', exact: true }).check();
  await page.getByText(/^Columns \(/).click();
  await expect(
    table.getByRole('columnheader').filter({
      has: page.getByRole('button', { name: 'RF address', exact: true }),
    }),
  ).toBeVisible();
  await page.reload();
  await navigation(page, 'Rooms').click();
  await expect(page.getByLabel('Room display', { exact: true })).toHaveValue(
    'table',
  );
  await expect(
    table.getByRole('button', { name: 'RF address', exact: true }),
  ).toBeVisible();
  expect((await state(request, app)).operations).toHaveLength(0);
});

test('room table sorts and resizes columns with remembered widths', async ({
  page,
}) => {
  await navigation(page, 'Rooms').click();
  await page.getByLabel('Room display', { exact: true }).selectOption('table');
  const table = page.getByRole('table', { name: 'Room temperatures' });
  const heading = table.getByRole('columnheader').filter({
    has: page.getByRole('button', { name: 'Measured', exact: true }),
  });
  await heading.getByRole('button', { name: 'Measured', exact: true }).click();
  await expect(heading).toHaveAttribute('aria-sort', 'ascending');
  const values = await table
    .locator('tbody tr td:first-of-type')
    .allTextContents();
  const numbers = values
    .map((value) => parseFloat(value))
    .filter(Number.isFinite);
  expect(numbers).toEqual([...numbers].sort((a, b) => a - b));
  await heading.getByRole('button', { name: 'Measured', exact: true }).click();
  await expect(heading).toHaveAttribute('aria-sort', 'descending');
  const resize = table.getByRole('button', {
    name: 'Resize Room column',
    exact: true,
  });
  const before = await table.getByRole('columnheader').first().boundingBox();
  const grip = await resize.boundingBox();
  await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2);
  await page.mouse.down();
  await page.mouse.move(grip.x + grip.width / 2 + 45, grip.y + grip.height / 2);
  await page.mouse.up();
  const after = await table.getByRole('columnheader').first().boundingBox();
  expect(after.width).toBeGreaterThan(before.width + 35);
  await resize.focus();
  await page.keyboard.press('ArrowRight');
  await page.reload();
  await navigation(page, 'Rooms').click();
  await expect(heading).toHaveAttribute('aria-sort', 'descending');
  expect(
    (await table.getByRole('columnheader').first().boundingBox()).width,
  ).toBeGreaterThan(after.width + 5);
});

test('Boost is a separate temporary action using the reported target', async ({
  page,
  request,
  app,
}) => {
  await filterRoom(page, 'Living room');
  const mode = page.getByRole('group', { name: 'Heating mode', exact: true });
  await expect(mode.getByRole('button')).toHaveCount(2);
  const before = await state(request, app);
  await page.getByRole('button', { name: 'Boost', exact: true }).click();
  await expect(
    page.getByRole('button', { name: 'Resume programme now', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Boost', exact: true }),
  ).toBeDisabled();
  const after = await state(request, app);
  const operation = after.operations[0];
  expect(operation.kind).toBe('mode');
  expect(operation.mode).toBe('boost');
  expect(after.devices[0].target).toBe(before.devices[0].target);
});

test('Boost duration is saved to valves and the small countdown survives reload', async ({
  page,
  request,
  app,
}) => {
  await navigation(page, 'Settings').click();
  await page.getByRole('tab', { name: 'Boost', exact: true }).click();
  await page
    .getByLabel('Room', { exact: true })
    .selectOption({ label: 'Living room' });
  await page.getByLabel('Duration', { exact: true }).selectOption('10');
  await page
    .getByRole('button', { name: 'Save Boost duration', exact: true })
    .click();
  await expect(page.getByText('10 min', { exact: true })).toBeVisible();
  await filterRoom(page, 'Living room');
  await page.getByRole('button', { name: 'Boost', exact: true }).click();
  const timer = page.getByLabel(
    'Estimated Boost remaining for Radiator thermostat',
    { exact: true },
  );
  await expect(timer).toHaveText(/≈ (9:5\d|10:00)/);
  const initial = await timer.textContent();
  await expect.poll(() => timer.textContent()).not.toBe(initial);
  await page.reload();
  await filterRoom(page, 'Living room');
  await expect(timer).toHaveText(/≈ (9:\d\d|10:00)/);
  await page.getByRole('tab', { name: 'Valve details', exact: true }).click();
  await expect(timer).toBeVisible();
  expect((await state(request, app)).operations[0].mode).toBe('boost');
});

test('named weeks use room ticks without membership tables or alphabet groups', async ({
  page,
  request,
  app,
}) => {
  const snapshot = await state(request, app);
  const week = await request.post(`${app.url}/api/presets`, {
    data: {
      kind: 'week',
      name: 'Home routine',
      schedule: snapshot.devices[0].schedule,
    },
  });
  const saved = await week.json();
  // A mixed room must not be silently treated as fully assigned.
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch(),
      snapshot = await response.json();
    const extra = structuredClone(snapshot.devices[0]);
    extra.address = 'abcdef';
    extra.schedule[0][0].temperature = 22;
    snapshot.devices.push(extra);
    await route.fulfill({ response, json: snapshot });
  });
  await page.reload();
  await page
    .getByLabel('Weekly schedule', { exact: true })
    .selectOption(`week:${saved.id}`);
  await expect(
    page.getByRole('table', { name: 'Weekly schedules and room valves' }),
  ).toHaveCount(0);
  await expect(page.locator('.programme-letter')).toHaveCount(0);
  await page.locator('.destination-menu summary').click();
  await expect(
    page.getByRole('checkbox', { name: 'Living room', exact: true }),
  ).not.toBeChecked();
  await expect(
    page.getByRole('checkbox', { name: 'Kitchen', exact: true }),
  ).toBeChecked();
  await page
    .getByRole('checkbox', { name: 'Living room', exact: true })
    .check();
  await expect(
    page.getByRole('button', { name: 'Apply week to 4 rooms', exact: true }),
  ).toBeVisible();
  expect((await state(request, app)).operations).toHaveLength(0);
  await page.locator('.destination-menu summary').click();
  await expect(
    page.locator('.graph-editor').getByText('Day presets', { exact: true }),
  ).toBeVisible();
  await expect(
    page.locator('.schedule-source').getByText('Day presets', { exact: true }),
  ).toHaveCount(0);
});

test('day templates build weekdays and weekends before saving a named whole week', async ({
  page,
  request,
  app,
}) => {
  await page.getByText('Day presets', { exact: true }).click();
  await page.getByRole('button', { name: 'Mon–Fri', exact: true }).click();
  await page
    .getByLabel('Day preset', { exact: true })
    .selectOption({ label: 'Morning & evening' });
  await page
    .getByRole('button', { name: 'Apply to selected days', exact: true })
    .click();
  await page.getByText('Day presets', { exact: true }).click();
  await page.getByRole('button', { name: 'Sat–Sun', exact: true }).click();
  await page
    .getByLabel('Day preset', { exact: true })
    .selectOption({ label: 'Daytime' });
  await page
    .getByRole('button', { name: 'Apply to selected days', exact: true })
    .click();
  await page.getByText('Save…', { exact: true }).click();
  await page
    .getByLabel('Weekly schedule name', { exact: true })
    .fill('Home routine');
  await page.getByRole('button', { name: 'Save as new…', exact: true }).click();
  await expect(
    page.getByRole('status').filter({ hasText: 'Weekly schedule saved.' }),
  ).toBeVisible();
  const data = await (await request.get(`${app.url}/api/planner`)).json();
  const saved = data.presets.find((preset) => preset.name === 'Home routine');
  expect(saved.kind).toBe('week');
  expect(saved.schedule).toHaveLength(7);
  for (const day of [2, 3, 4, 5, 6]) {
    expect(saved.schedule[day]).toHaveLength(5);
    expect(saved.schedule[day][2].temperature).toBe(16);
  }
  for (const day of [0, 1]) {
    expect(saved.schedule[day]).toHaveLength(3);
    expect(saved.schedule[day][1].temperature).toBe(21);
  }
  expect((await state(request, app)).operations).toHaveLength(0);
});

test('named layout sections and manual order persist across cards and table', async ({
  page,
  request,
  app,
}) => {
  await navigation(page, 'Rooms').click();
  await page.getByText('Layout', { exact: true }).click();
  await page
    .getByLabel('New section name', { exact: true })
    .fill('Ground floor');
  await page.getByRole('button', { name: 'Add section', exact: true }).click();
  await page
    .getByLabel('Section for Living room', { exact: true })
    .selectOption({ label: 'Ground floor' });
  await page
    .getByLabel('Section for Kitchen', { exact: true })
    .selectOption({ label: 'Ground floor' });
  await page
    .getByRole('button', { name: 'Move Kitchen up', exact: true })
    .click();
  await page.getByText('Layout', { exact: true }).click();
  const section = page.getByRole('region', {
    name: 'Ground floor',
    exact: true,
  });
  await expect(section.locator('.room-card h2').first()).toHaveText('Kitchen');
  // A real pointer drag moves a card into another section and inserts it
  // before the destination, rather than merely testing the layout helpers.
  await page.getByRole('button', { name: 'Move Office', exact: true }).dragTo(
    section.locator('.room-card').filter({
      has: page.getByRole('heading', { name: 'Kitchen', exact: true }),
    }),
  );
  await expect(section.locator('.room-card')).toHaveCount(3);
  await expect(section.locator('.room-card h2').first()).toHaveText('Office');
  await page.reload();
  await navigation(page, 'Rooms').click();
  await expect(section.locator('.room-card h2').first()).toHaveText('Office');
  await page.getByLabel('Room display', { exact: true }).selectOption('table');
  const table = page.getByRole('table', { name: 'Room temperatures' });
  await expect(
    table.getByRole('rowheader', { name: 'Ground floor', exact: true }),
  ).toBeVisible();
  await expect(page.locator('.room-card')).toHaveCount(0);
  expect((await state(request, app)).operations).toHaveLength(0);
});

test('optional point names persist with weeks and days and stay out of hardware commands', async ({
  page,
  request,
  app,
}) => {
  const name = page.getByRole('textbox', {
    name: 'Point name (optional)',
    exact: true,
  });
  await name.fill('Morning');
  await name.press('Tab');
  await expect(page.locator('.point-name-label')).toHaveText('Morning');
  await page.getByRole('button', { name: 'Edit Tuesday only' }).click();
  await name.fill('Morning'); // Same name on another day is allowed.
  await name.press('Tab');
  await page.getByText('Save…', { exact: true }).click();
  await page
    .getByLabel('Weekly schedule name', { exact: true })
    .fill('Named points');
  await page.getByRole('button', { name: 'Save as new…', exact: true }).click();
  await expect(
    page.getByRole('status').filter({ hasText: 'Weekly schedule saved.' }),
  ).toBeVisible();
  await page.reload();
  await expect(name).toHaveValue('Morning');
  await page.getByRole('button', { name: 'Edit Tuesday only' }).click();
  await expect(name).toHaveValue('Morning');
  await page.getByRole('button', { name: 'Add point', exact: true }).click();
  await expect(name).toHaveValue('');
  await name.fill('Morning');
  await name.press('Tab');
  await expect(page.getByRole('alert')).toContainText('different point name');
  await page.getByRole('button', { name: 'Undo', exact: true }).click();
  await page.getByRole('button', { name: 'Edit Tuesday only' }).click();
  await expect(name).toHaveValue('Morning');
  await page.getByText('Day presets', { exact: true }).click();
  await page
    .getByLabel('Day preset name', { exact: true })
    .fill('Named morning');
  await page
    .getByRole('button', { name: 'Save day preset', exact: true })
    .click();
  await expect(
    page.getByRole('status').filter({ hasText: 'Day preset saved.' }),
  ).toBeVisible();
  const library = (await (await request.get(`${app.url}/api/planner`)).json())
    .presets;
  expect(library.find((p) => p.name === 'Named morning').pointNames[0][0]).toBe(
    'Morning',
  );
  await page.getByText('Day presets', { exact: true }).click();
  let payload;
  await page.route('**/api/apply', async (route) => {
    payload = route.request().postDataJSON();
    await route.continue();
  });
  await page.getByRole('button', { name: /^Apply week to/ }).click();
  await expect.poll(() => payload).toBeTruthy();
  expect(payload.schedule.flat().every((point) => !('name' in point))).toBe(
    true,
  );
  expect(
    (await state(request, app)).devices[0].schedule
      .flat()
      .every((point) => !('name' in point)),
  ).toBe(true);
});

test('temperature observations appear automatically and age without a reload', async ({
  page,
}) => {
  let reading = null;
  let observed = '';
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const data = await response.json();
    for (const device of data.devices) {
      device.actual = reading;
      device.actualUpdated = observed;
    }
    await route.fulfill({ response, json: data });
  });
  await filterRoom(page, 'Living room');
  // A fresh run has no stored temperatures to display.
  await expect(page.getByLabel(/Last reported temperature:/)).toHaveCount(0);
  reading = 22.3;
  observed = new Date(Date.now() - 120000).toISOString();
  await expect(
    page.getByLabel('Last reported temperature: 2m ago'),
  ).toBeVisible();
  await expect(page.locator('.room-reading strong')).toContainText('22.3');
  reading = 22.7;
  observed = new Date().toISOString();
  await expect(page.locator('.room-reading strong')).toContainText('22.7');
  await expect(
    page.getByLabel(/Last reported temperature: \ds ago/),
  ).toBeVisible();
});

test('schedule mismatch is visible without changing the reported target', async ({
  page,
  request,
  app,
}) => {
  let commandError = true;
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const data = await response.json();
    const d = data.devices[0];
    d.target = 18;
    d.scheduledTarget = 21.5;
    d.targetDiffers = true;
    d.batteryLow = true;
    d.deviceError = commandError;
    d.errorCommand = commandError ? 3 : undefined;
    d.errorDetail = commandError ? 'Time information (0x03)' : undefined;
    await route.fulfill({ response, json: data });
  });
  await filterRoom(page, 'Living room');
  await expect(
    page.getByRole('spinbutton', { name: 'Target temperature', exact: true }),
  ).toHaveValue('18');
  await expect(
    page.getByText('Programme 21.5°C · target differs', { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText('Low battery · Cube command error', { exact: true }),
  ).toBeVisible();
  await page.getByRole('tab', { name: 'Valve details', exact: true }).click();
  await expect(page.getByText('Programme now', { exact: true })).toBeVisible();
  await expect(page.locator('.card-valve')).toContainText('21.5°C');
  await expect(page.locator('.card-valve')).toContainText(
    'Time information (0x03)',
  );
  expect(
    await page.locator('.room-card').evaluate((node) => {
      const pane = node.querySelector('.room-card-content');
      return pane.scrollHeight > pane.clientHeight + 1;
    }),
  ).toBe(false);
  await page.getByRole('tab', { name: 'Control', exact: true }).click();
  expect(
    await page.locator('.room-card').evaluate((node) => {
      const pane = node.querySelector('.room-card-content');
      return pane.scrollHeight > pane.clientHeight + 1;
    }),
  ).toBe(false);
  await page.getByLabel('Room display', { exact: true }).selectOption('table');
  await expect(
    page.getByText('Target differs · programme 21.5°C', { exact: false }),
  ).toBeVisible();
  await navigation(page, 'Logs').click();
  await page.getByRole('tab', { name: 'Devices', exact: true }).click();
  await expect(page.locator('.device-table')).toContainText(
    'Cube command error: Time information (0x03)',
  );
  expect((await state(request, app)).operations).toHaveLength(0);
  commandError = false;
  await expect(page.locator('.device-table')).not.toContainText(
    'Cube command error',
    { timeout: 10000 },
  );
});

test('multi-room partial delivery never becomes an all-rooms success', async ({
  page,
}) => {
  let second = 'accepted';
  await page.route('**/api/apply', (route) =>
    route.fulfill({
      json: [
        { room: 1, operation: 'a' },
        { room: 2, operation: 'b' },
      ],
    }),
  );
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch();
    const data = await response.json();
    data.operations = [
      { id: 'a', kind: 'schedule', status: 'confirmed' },
      { id: 'b', kind: 'schedule', status: second },
    ];
    await route.fulfill({ response, json: data });
  });
  await pointTemperature(page).fill('22');
  await page.locator('.destination-menu summary').click();
  await page.getByRole('checkbox', { name: 'Kitchen', exact: true }).check();
  await page.locator('.destination-menu summary').click();
  await page
    .getByRole('button', { name: 'Apply week to 2 rooms', exact: true })
    .click();
  await expect(pointTemperature(page)).toBeDisabled();
  second = 'unverified';
  await expect(
    page.getByText(
      'Programme needs attention: Kitchen: unverified. Inspect Activity before retrying.',
      { exact: true },
    ),
  ).toBeVisible({ timeout: 10000 });
  await expect(
    page.getByText('Unsaved changes', { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText(
      'Programme confirmed for all selected rooms by Cube readback.',
      { exact: true },
    ),
  ).toHaveCount(0);
});

test('guided recovery shows saved valves, pairing progress and automatic completion', async ({
  page,
}) => {
  let phase = 'missing',
    calls = [];
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch(),
      snapshot = await response.json();
    snapshot.recovery = {
      status: phase === 'done' ? 'ready' : 'needs-pairing',
      detail:
        phase === 'done'
          ? 'Healthy configuration is backed up locally.'
          : 'Device links are missing. Use guided re-pairing.',
      backupAt: '2026-12-01T12:00:00Z',
      devices: [
        {
          address: '123456',
          serial: 'TEST000001',
          name: 'Saved radiator',
          room: 'Bedroom',
          present: phase === 'done',
          paired: false,
        },
      ],
    };
    if (phase !== 'done') {
      snapshot.rooms = [];
      snapshot.devices = [];
      snapshot.configurationWarning =
        'Cube returned no room or device list (empty M: frame).';
      if (phase === 'listening')
        snapshot.pairing = {
          status: 'listening',
          detail: 'Put the selected valve into pairing mode.',
          until: new Date(Date.now() + 60000).toISOString(),
          roomId: 4,
          roomName: 'Bedroom',
          name: 'Saved radiator',
          recoveryAddress: '123456',
        };
    }
    await route.fulfill({ response, json: snapshot });
  });
  await page.route('**/api/recovery', async (route) => {
    calls.push(route.request().postDataJSON());
    phase = 'listening';
    await route.fulfill({ status: 202, json: { status: 'listening' } });
  });
  await page.reload();
  await page.getByRole('button', { name: 'Recovery', exact: true }).click();
  await expect(
    page.getByRole('heading', { name: 'Cube recovery', exact: true }),
  ).toBeVisible();
  await expect(page.getByRole('tabpanel')).toHaveCount(1);
  await expect(
    page.getByRole('heading', { name: 'Configuration backup', exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByText('TEST000001 · 123456', { exact: true }),
  ).toBeVisible();
  await page
    .getByRole('button', { name: 'Re-pair valve', exact: true })
    .click();
  expect(calls).toEqual([{ action: 'pair', address: '123456' }]);
  await expect(page.getByRole('heading', { name: /Listening/ })).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Re-pair valve', exact: true }),
  ).toBeDisabled();
  phase = 'done';
  await expect(
    page.getByText('Healthy configuration is backed up locally.', {
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Re-pair valve', exact: true }),
  ).toHaveCount(0);
  await navigation(page, 'Rooms').click();
  await expect(
    page.getByRole('heading', { name: 'Living room', exact: true }),
  ).toBeVisible();
});

test('recovery failures stay visible and do not claim a successful restore', async ({
  page,
}) => {
  await page.route('**/api/state', async (route) => {
    const response = await route.fetch(),
      snapshot = await response.json();
    snapshot.recovery = {
      status: 'uncertain',
      detail: 'Automatic retry is blocked; inspect Logs.',
      backupAt: '2026-12-01T12:00:00Z',
      devices: [
        {
          address: '123456',
          serial: 'TEST000001',
          name: 'Saved valve',
          room: 'Bedroom',
          present: false,
          paired: false,
        },
      ],
    };
    await route.fulfill({ response, json: snapshot });
  });
  await page.route('**/api/recovery', (route) =>
    route.fulfill({ status: 400, body: 'Recovery storage is unavailable' }),
  );
  await page.reload();
  await navigation(page, 'Settings').click();
  await page.getByRole('tab', { name: 'Recovery', exact: true }).click();
  await expect(
    page.getByText('Automatic retry is blocked; inspect Logs.', {
      exact: true,
    }),
  ).toBeVisible();
  await page
    .getByRole('button', { name: 'Re-pair valve', exact: true })
    .click();
  await expect(
    page
      .getByRole('alert')
      .filter({ hasText: 'Recovery storage is unavailable' }),
  ).toBeVisible();
  await expect(page.getByText('Restored', { exact: true })).toHaveCount(0);
});
