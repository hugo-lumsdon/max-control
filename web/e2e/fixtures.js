import { test as base, expect } from '@playwright/test';
import { spawn } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { resolve } from 'node:path';
import { createServer } from 'node:net';
import { once } from 'node:events';

// Each test owns a separate real Go process and data directory. There is no
// configurable live endpoint: browser writes can only reach --demo instances.
export const test = base.extend({
  app: async ({}, use) => {
    const directory = await mkdtemp(resolve(tmpdir(), 'max-control-e2e-'));
    const reservation = createServer();
    reservation.listen(0, '127.0.0.1');
    await once(reservation, 'listening');
    const port = reservation.address().port;
    await new Promise((done) => reservation.close(done));
    const binary = resolve(
      '../bin',
      process.platform === 'win32' ? 'max-control-e2e.exe' : 'max-control-e2e',
    );
    const environment = Object.fromEntries(
      Object.entries(process.env).filter(([key]) => !key.startsWith('MAX_')),
    );
    const child = spawn(
      binary,
      ['--demo', '--listen', `127.0.0.1:${port}`, '--data', directory],
      { env: environment },
    );
    let output = '';
    child.stdout.on('data', (chunk) => (output += chunk));
    child.stderr.on('data', (chunk) => (output += chunk));
    const stopped = once(child, 'exit');
    const url = `http://127.0.0.1:${port}`;
    try {
      const deadline = Date.now() + 10_000;
      for (;;) {
        if (child.exitCode !== null) throw new Error(`Demo exited: ${output}`);
        try {
          const response = await fetch(`${url}/api/state`);
          const state = await response.json();
          if (!state.demo) throw new Error('Refusing a non-demo backend');
          break;
        } catch (error) {
          if (Date.now() > deadline)
            throw new Error(`Demo startup failed: ${output}`, { cause: error });
          await new Promise((done) => setTimeout(done, 25));
        }
      }
      await use({ url, directory });
    } finally {
      child.kill();
      await stopped;
      await rm(directory, { recursive: true, force: true });
    }
  },
  page: async ({ page, app }, use) => {
    await page.goto(app.url);
    await expect(
      page.getByRole('heading', { name: 'Weekly schedule', exact: true }),
    ).toBeVisible();
    await use(page);
  },
});
export { expect };
