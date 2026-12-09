import { test, expect } from '../fixtures';
import { profileId } from '../lib/ui';

// X-01: everything is embedded. Any request to another host is aborted and counted.
const pages = ['/', '/checkins', `/checkins/new?profile=${'PROFILE'}&date=2026-12-15`, '/accounts', '/transactions', '/loans', '/goals', '/reports', '/reports?tab=timeline', '/settings/market'];

for (const p of pages) {
  test(`X-01 ${p.replace('PROFILE', 'self')} loads without leaving the machine`, async ({ page, baseURL }) => {
    const url = p.replace('PROFILE', profileId('Shubham'));
    const external: string[] = [];
    const failed: string[] = [];
    await page.route('**/*', (route) => {
      const u = route.request().url();
      if (!u.startsWith(baseURL!)) {
        external.push(u);
        return route.abort();
      }
      return route.continue();
    });
    page.on('requestfailed', (r) => failed.push(r.url()));
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));

    await page.goto(url);
    await page.waitForLoadState('networkidle');

    expect(external, 'requests to other hosts').toEqual([]);
    expect(failed, 'failed requests').toEqual([]);
    expect(errors, 'script errors').toEqual([]);
    expect(await page.evaluate(() => typeof (window as any).htmx)).toBe('object');
    expect(await page.evaluate(() => typeof (window as any).echarts)).toBe('object');
    expect(await page.evaluate(() => document.fonts.ready.then(() => document.fonts.check('13px "JetBrains Mono"')))).toBe(true);
    expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe('rgb(244, 235, 224)');
  });
}

test('X-01 the dashboard charts draw from the embedded library', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('#sankey canvas')).toHaveCount(1);
  await expect(page.locator('#nwchart canvas')).toHaveCount(1);
});
