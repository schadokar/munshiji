import { request } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';
import { start, build, stop } from '../lib/server';

// Starts `munshiji demo` (D-106, D-107) on a temp data dir and signs in as its demo user.
export const stateDir = path.join(__dirname, '.state');
export const ownerAuth = path.join(stateDir, 'owner.json');

export default async function globalSetup() {
  build();
  fs.rmSync(stateDir, { recursive: true, force: true });
  fs.mkdirSync(stateDir, { recursive: true });
  const app = await start('demo');
  try {
    const ctx = await request.newContext({ baseURL: app.baseURL });
    const res = await ctx.post('/login', { form: { username: 'demo', password: 'demo1234', next: '/' } });
    if (!res.ok()) throw new Error(`demo login -> ${res.status()}`);
    await ctx.get('/scope?to=household'); // the combined view shows the most
    await ctx.storageState({ path: ownerAuth });
    await ctx.dispose();
    fs.writeFileSync(path.join(stateDir, 'state.json'), JSON.stringify({ baseURL: app.baseURL }));
  } catch (e) {
    stop(app.proc.pid!, app.dataDir);
    throw e;
  }
  return async () => stop(app.proc.pid!, app.dataDir);
}
