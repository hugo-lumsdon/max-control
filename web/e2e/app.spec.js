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
  await page.getByText(/^Valve details/).click();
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
  await filterRoom(page, 'Living room');
  await page.getByRole('spinbutton', { name: 'Target temperature' }).fill('22');
  await page.getByLabel('Heating mode', { exact: true }).selectOption('manual');
  await page.getByRole('button', { name: 'Apply', exact: true }).click();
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
  await expect(page.getByLabel('Heating mode', { exact: true })).toBeDisabled();
  await expect(
    page.getByLabel('Heating mode', { exact: true }).locator('option:checked'),
  ).toHaveText('Unavailable');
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
  await expect(page.getByLabel('Room programme').locator('option')).toHaveCount(
    4,
  );
  await filterRoom(page, 'Living room');
  await expect(page.getByText('2 valves', { exact: true })).toBeVisible();
  await expect(
    page.getByText(/1 of 2 valve temperatures available/),
  ).toBeVisible();
  await page.getByText(/^Valve details/).click();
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
    page.getByRole('button', { name: 'Apply', exact: true }),
  ).toBeDisabled();
  await page
    .getByRole('button', { name: 'Use latest values', exact: true })
    .click();
  await expect(
    page.getByRole('spinbutton', { name: 'Target temperature' }),
  ).toHaveValue('19');
  await navigation(page, 'Schedules').click();
  await expect(page.getByLabel('Room programme')).toHaveValue('abcdef');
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
  await page.getByText('Presets', { exact: true }).click();
  await page
    .getByLabel('Saved preset')
    .selectOption({ label: 'Weekend daytime' });
  await page
    .getByRole('button', { name: 'Load into editor', exact: true })
    .click();
  await expect(
    page.getByText('Unsaved changes', { exact: true }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Edit Saturday only' }).click();
  await pointTemperature(page).fill('18');
  await page.getByText('Presets', { exact: true }).click();
  await page.getByLabel('Preset name').fill('My weekends');
  await page
    .getByRole('button', { name: 'Save as new preset', exact: true })
    .click();
  await expect(
    page.getByRole('status').filter({ hasText: 'Preset saved.' }),
  ).toBeVisible();
  await page.reload();
  await page.getByText('Presets', { exact: true }).click();
  await page.getByLabel('Saved preset').selectOption({ label: 'My weekends' });
  await page
    .getByRole('button', { name: 'Load into editor', exact: true })
    .click();
  await page.getByRole('button', { name: 'Edit Saturday only' }).click();
  await expect(pointTemperature(page)).toHaveValue('18');
  const config = await (await request.get(`${app.url}/api/backup`)).json();
  expect(config.presets.find((p) => p.name === 'My weekends')).toBeTruthy();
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
  await expect(page.getByLabel('Room programme')).toHaveValue('000002');
  await page.getByLabel('Room programme').selectOption('000003');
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
  ).toBeVisible();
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
