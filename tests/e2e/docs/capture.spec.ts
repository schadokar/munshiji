import { test, expect, request, Page } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';
import { htmxIdle, openDrawerBy } from '../lib/ui';
import { start, stop } from '../lib/server';
import { ownerAuth } from './global-setup';
import { mediaDir, readState } from './urls';

// T-51.6: docs screenshots and the check-in clip (D-103, D-107), from the demo household into build/docs/media/.
// The app has one look (no theme switch), so each page is one PNG.
test.use({ storageState: ownerAuth, baseURL: readState().baseURL });
test.beforeAll(() => fs.mkdirSync(mediaDir, { recursive: true }));

const hideBanner = (page: Page) => page.addStyleTag({ content: '.demo-banner{display:none}' }); // demo.js says it better in the export
async function ready(page: Page, url: string) {
  await page.goto(url);
  await page.waitForLoadState('networkidle');
  await hideBanner(page);
  await htmxIdle(page);
  await page.evaluate(() => document.fonts.ready);
}
// the sign-in/setup card alone, 24 px of page background around it
async function shotCard(page: Page, name: string) {
  const b = (await page.locator('.authbox').boundingBox())!;
  await page.screenshot({ path: path.join(mediaDir, name + '.png'), clip: { x: b.x - 24, y: b.y - 24, width: b.width + 48, height: b.height + 48 } });
}
const shot = (page: Page, name: string) => page.screenshot({ path: path.join(mediaDir, name + '.png') });

const pages: [string, string][] = [
  ['dashboard', '/'], ['checkins', '/checkins'], ['accounts', '/accounts'], ['transactions', '/transactions'],
  ['loans', '/loans'], ['goals', '/goals'], ['reports-summary', '/reports'], ['settings', '/settings'],
];
for (const [name, url] of pages) {
  test(`page ${name}`, async ({ page }) => {
    await ready(page, url);
    await shot(page, name);
  });
}

test('page checkin-new', async ({ page }) => {
  await ready(page, '/checkins/new');
  await page.locator('main a[href*="profile="]').first().click(); // household scope asks whose check-in first
  await ready(page, page.url());
  await shot(page, 'checkin-new');
});

test('page account-drawer', async ({ page }) => {
  await ready(page, '/accounts');
  await openDrawerBy(page, page.locator('[data-testid=acct-row]').first());
  await shot(page, 'account-drawer');
});

test('page account-timeline', async ({ page }) => {
  await ready(page, '/reports?tab=timeline');
  await page.selectOption('select[name=account]', { index: 1 });
  await page.waitForURL(/account=/);
  await ready(page, page.url());
  await shot(page, 'account-timeline');
});

test('setup and login, from a fresh plain server', async ({ browser }) => {
  const app = await start('serve'); // no demo banner or sign-in hint
  try {
    const ctx = await browser.newContext({ baseURL: app.baseURL, storageState: { cookies: [], origins: [] }, deviceScaleFactor: 2 });
    const page = await ctx.newPage();
    await ready(page, '/'); // a fresh install redirects to /setup
    await shotCard(page, 'setup');
    const api = await request.newContext({ baseURL: app.baseURL });
    const pw = 'correct-horse-1';
    expect((await api.post('/setup', { form: { market: 'in', username: 'meera', password: pw, confirm: pw } })).ok()).toBe(true);
    await ready(page, '/login');
    await shotCard(page, 'login');
    await ctx.close();
  } finally {
    stop(app.proc.pid!, app.dataDir);
  }
});

test('checkin-live clip and poster', async ({ browser }) => {
  const ctx = await browser.newContext({ baseURL: readState().baseURL, storageState: ownerAuth, viewport: { width: 1440, height: 900 }, recordVideo: { dir: path.join(mediaDir, 'tmp'), size: { width: 1440, height: 900 } } });
  const page = await ctx.newPage();
  await ready(page, '/checkins/new');
  await page.locator('main a[href*="profile="]').first().click();
  await ready(page, page.url());
  const inputs = page.locator('input[name^="acc."]');
  for (const [i, v] of ['2,10,000', '1,20,000', '52,000'].entries()) {
    const f = inputs.nth(i);
    await f.click();
    await f.selectText();
    await f.pressSequentially(v, { delay: 150 });
    await page.waitForTimeout(800); // the Live panel updates ~300 ms after typing
  }
  await shot(page, 'checkin-live');
  const video = page.video()!;
  await ctx.close();
  await video.saveAs(path.join(mediaDir, 'checkin-live.webm'));
  fs.rmSync(path.join(mediaDir, 'tmp'), { recursive: true, force: true });
});

test('every page, setup, login, clip and poster exist and are not empty', async () => {
  const names = [...pages.map(([n]) => n), 'checkin-new', 'account-drawer', 'account-timeline', 'setup', 'login', 'checkin-live'];
  for (const f of [...names.map((n) => n + '.png'), 'checkin-live.webm']) expect(fs.statSync(path.join(mediaDir, f)).size, f).toBeGreaterThan(1000);
});
