import { test, expect, memberAuth, ownerAuth, readState } from '../fixtures';
import { request } from '@playwright/test';
import * as path from 'path';
import * as fs from 'fs';
import * as os from 'os';
import { MEMBER, OWNER } from '../lib/state';

test.describe('S-02 a member', () => {
  test.use({ storageState: memberAuth });
  test('does not see Account kinds, Logins or Backup & data, and the URLs are refused', async ({ page }) => {
    await page.goto('/settings');
    const keys = await page.locator('[data-testid="set-menu"] a').evaluateAll((els) => els.map((e) => e.getAttribute('data-key')));
    expect(keys).toEqual(['mylogin', 'profiles', 'tags', 'categories', 'market']);
    for (const p of ['/settings/logins', '/settings/backup', '/settings/kinds']) {
      const res = await page.goto(p);
      expect(res!.status(), p).toBe(403);
    }
  });
});

test.describe.serial('S-17 and S-18 Restore', () => {
  test('S-17 Restore stays disabled until RESTORE is typed exactly', async ({ page }) => {
    await page.goto('/settings/backup');
    const restore = page.locator('[data-testid="restore"]');
    await expect(restore).toBeDisabled();
    await page.locator('input[name=confirm]').fill('restore');
    await expect(restore).toBeDisabled();
    await page.locator('input[name=confirm]').fill('RESTORE');
    await expect(restore).toBeEnabled();
  });

  test('S-18 a valid backup restores: pre-restore snapshot, signed out, sign in again, data is there', async ({ page, baseURL }) => {
    await page.goto('/settings/backup');
    const [download] = await Promise.all([page.waitForEvent('download'), page.locator('[data-testid="download"]').click()]);
    const file = path.join(os.tmpdir(), `e2e-${Date.now()}.zip`);
    await download.saveAs(file);
    expect(download.suggestedFilename()).toMatch(/^munshiji-.*\.zip$/);

    try {
      await page.locator('input[name=file]').setInputFiles(file);
      await page.locator('input[name=confirm]').fill('RESTORE');
      await page.locator('[data-testid="restore"]').click();
      await expect(page).toHaveURL(/\/login/);
      await page.goto('/accounts');
      await expect(page, 'signed out by the restore').toHaveURL(/\/login/);

      await page.fill('input[name=username]', OWNER.username);
      await page.fill('input[name=password]', OWNER.password);
      await page.locator('button[type=submit]').click();
      await page.goto('/');
      await expect(page.locator('[data-testid="kpi-money-in"]')).toBeVisible();
      // the safety snapshot is a file in the backup folder (the Recent backups list does not show it)
      const dir = path.join(readState().dataDir, 'backups');
      expect(fs.readdirSync(dir).filter((f) => f.startsWith('munshiji-pre-restore-') && f.endsWith('.zip')).length).toBeGreaterThan(0);
    } finally {
      // the restore ended every session: sign the shared owner and member in again for the next specs
      for (const [who, out] of [[OWNER, ownerAuth], [MEMBER, memberAuth]] as const) {
        const ctx = await request.newContext({ baseURL });
        await ctx.post('/login', { form: { username: who.username, password: who.password, next: '/' } });
        await ctx.get('/scope?to=household');
        await ctx.storageState({ path: out });
        await ctx.dispose();
      }
      fs.rmSync(file, { force: true });
    }
  });
});

test('T-39.5 category icons render at 14px and inherit the text colour', async ({ page }) => {
  await page.goto('/settings/categories');
  const ic = page.locator('[data-testid="set-row"] svg.ic').first();
  const box = await ic.boundingBox();
  expect([box!.width, box!.height]).toEqual([14, 14]);
  const [stroke, text] = await ic.evaluate((el) => [getComputedStyle(el.querySelector('use')!.parentElement!).color, getComputedStyle(el.closest('[data-testid="set-row"]')!.querySelector('b')!).color]);
  expect(stroke).toBe(text);
  await expect(page.locator('[data-testid="set-row"] svg.ic use').first()).toHaveAttribute('href', /^\/static\/icons\.svg#i-/);
});
