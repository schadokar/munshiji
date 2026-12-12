import * as fs from 'fs';
import * as path from 'path';
import { start, build, stop } from './lib/server';
import { seed } from './lib/seed';
import { memberAuth, ownerAuth, stateDir } from './lib/state';

// Builds ./bin/munshiji, starts it on a free port with a temp data dir, seeds a household through
// the forms, and saves the sessions the specs start from. The returned function stops it all.
export default async function globalSetup() {
  build();
  fs.rmSync(stateDir, { recursive: true, force: true });
  fs.mkdirSync(stateDir, { recursive: true });
  const app = await start();
  try {
    const profiles = await seed(app.baseURL, ownerAuth, memberAuth);
    fs.writeFileSync(path.join(stateDir, 'state.json'), JSON.stringify({ baseURL: app.baseURL, dataDir: app.dataDir, pid: app.proc.pid, profiles }));
  } catch (e) {
    stop(app.proc.pid!, app.dataDir);
    throw e;
  }
  return async () => stop(app.proc.pid!, app.dataDir);
}
