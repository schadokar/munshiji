import { test, expect, Browser } from '@playwright/test';
import { ChildProcess, spawn } from 'child_process';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { freePort, repoRoot } from '../lib/server';
import { seed } from '../lib/seed';
import { OWNER } from '../lib/state';

// D-137: its own server, started without MUNSHIJI_DATA_DIR (which would lock the folder) and with a
// private HOME, so the pointer file never touches the real config folder.
let proc: ChildProcess;
let baseURL: string;
let tmp: string;
let ownerState: string;

test.beforeAll(async () => {
  tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'munshiji-e2e-folder-'));
  const port = await freePort();
  baseURL = `http://127.0.0.1:${port}`;
  const env = { ...process.env, HOME: tmp, XDG_CONFIG_HOME: tmp, MUNSHIJI_ADDR: `127.0.0.1:${port}`, MUNSHIJI_NO_BROWSER: '1' };
  delete env.MUNSHIJI_DATA_DIR;
  proc = spawn(path.join(repoRoot, 'bin', 'munshiji'), ['serve'], { env, stdio: 'ignore' });
  for (let i = 0; i < 100; i++) {
    try {
      if ((await fetch(baseURL + '/healthz')).ok) break;
    } catch {
      /* not up yet */
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  ownerState = path.join(tmp, 'owner.json');
  await seed(baseURL, ownerState, path.join(tmp, 'member.json'));
});

test.afterAll(() => {
  proc?.kill();
  fs.rmSync(tmp, { recursive: true, force: true });
});

async function kpis(browser: Browser, state: string) {
  const ctx = await browser.newContext({ baseURL, storageState: state });
  const page = await ctx.newPage();
  await page.goto('/');
  const text = await page.locator('[data-testid="kpi-income"]').innerText();
  await ctx.close();
  return text;
}

test('T-88.10 Settings moves the data folder, signs out, and the figures are unchanged', async ({ browser }) => {
  const before = await kpis(browser, ownerState);
  const target = path.join(tmp, 'moved-data');

  const ctx = await browser.newContext({ baseURL, storageState: ownerState });
  const page = await ctx.newPage();
  await page.goto('/settings/backup');
  await expect(page.locator('[data-testid="datafolder-path"]')).toHaveText('munshiji');
  await expect(page.locator('[data-testid="datafolder-path"]')).toHaveAttribute('title', /munshiji$/);
  await page.locator('[data-testid="datafolder-change"]').click();
  await expect(page.locator('#drawer-body')).toContainText('signed out');
  // The native dialog can't be driven here; "Type a path instead" is the fallback.
  const typePath = page.locator('#drawer-body [data-typepath]');
  if (await typePath.count()) await typePath.click();
  await page.locator('#drawer-body input[name=folder]').fill(target);
  await page.locator('#drawer-body button[type=submit]').click();

  await expect(page).toHaveURL(/\/login\?moved=1/);
  await expect(page.locator('[data-testid="notice"]')).toHaveText('Your data is now in moved-data. Sign in again.');
  await expect(page.locator('[data-testid="notice"] b')).toHaveAttribute('title', target);
  expect(fs.existsSync(path.join(target, 'munshiji.db'))).toBe(true);

  await page.fill('input[name=username]', OWNER.username);
  await page.fill('input[name=password]', OWNER.password);
  await page.locator('button[type=submit]').click();
  await page.goto('/scope?to=household'); // a new sign-in starts on the login's own profile
  await expect(page.locator('[data-testid="kpi-income"]')).toHaveText(before);
  await ctx.close();
});
