import { ChildProcess, spawn, execFileSync } from 'child_process';
import * as fs from 'fs';
import * as net from 'net';
import * as os from 'os';
import * as path from 'path';

export const repoRoot = path.join(__dirname, '..', '..', '..');

export function build() {
  execFileSync('make', ['build'], { cwd: repoRoot, stdio: 'inherit' });
}

export function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const s = net.createServer();
    s.listen(0, '127.0.0.1', () => {
      const port = (s.address() as net.AddressInfo).port;
      s.close(() => resolve(port));
    });
    s.on('error', reject);
  });
}

export interface Running {
  baseURL: string;
  dataDir: string;
  proc: ChildProcess;
}

// start runs ./bin/munshiji (`serve`, or another command such as `demo`) on a free port with an empty temp data dir.
export async function start(command = 'serve'): Promise<Running> {
  const port = await freePort();
  const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'munshiji-e2e-'));
  const logFd = fs.openSync(path.join(dataDir, 'server.log'), 'a');
  const proc = spawn(path.join(repoRoot, 'bin', 'munshiji'), [command], {
    env: { ...process.env, MUNSHIJI_DATA_DIR: dataDir, MUNSHIJI_ADDR: `127.0.0.1:${port}`, MUNSHIJI_NO_BROWSER: '1' },
    stdio: ['ignore', logFd, logFd], // the server's log goes to the data dir, not the test output
  });
  const baseURL = `http://127.0.0.1:${port}`;
  for (let i = 0; i < 100; i++) {
    try {
      if ((await fetch(baseURL + '/healthz')).ok) return { baseURL, dataDir, proc };
    } catch {
      /* not up yet */
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  proc.kill();
  throw new Error('munshiji did not start');
}

export function stop(pid: number, dataDir: string) {
  try {
    process.kill(pid);
  } catch {
    /* already gone */
  }
  if (process.env.E2E_KEEP) fs.cpSync(path.join(dataDir, 'server.log'), '/tmp/e2e-server.log'); // E2E_KEEP=1: keep the server log for a failing run
  fs.rmSync(dataDir, { recursive: true, force: true });
}
