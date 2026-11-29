import { spawnSync } from 'node:child_process';
const binary =
  process.platform === 'win32' ? 'max-control-e2e.exe' : 'max-control-e2e';
const result = spawnSync(
  'go',
  ['build', '-o', `../bin/${binary}`, '../cmd/server'],
  { stdio: 'inherit' },
);
if (result.error) throw result.error;
process.exit(result.status ?? 1);
