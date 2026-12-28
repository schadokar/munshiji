import { test, expect } from '../fixtures';
import { profileId } from '../lib/ui';

// X-01: everything is embedded. Any request to another host is aborted and counted.
const charts = ['/', '/reports', '/reports?tab=timeline', '/insights']; // the pages that draw charts load echarts (T-99.10)
const pages = [...charts, `/checkins/new?profile=${'PROFILE'}&date=2026-12-15`, '/accounts', '/loans', '/goals', '/settings/market'];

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
    expect(await page.evaluate(() => typeof (window as any).echarts)).toBe(charts.includes(p) ? 'object' : 'undefined');
    expect(await page.evaluate(() => document.fonts.ready.then(() => document.fonts.check('14px Inter')))).toBe(true);
    expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe('rgb(247, 247, 248)');
  });
}

test('X-01 the dashboard charts draw from the embedded library', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('#sankey canvas')).toHaveCount(1);
  await expect(page.locator('#nwchart canvas')).toHaveCount(1);
});

// T-99.10: the custom build (about 620 KB) loads on chart pages only, right before the page's chart script
test('T-99.10 echarts.min.js is custom-built: init and getInstanceByDom, under 700 KB, ahead of the chart script', async ({ page, request }) => {
  const res = await request.get('/static/vendor/echarts.min.js');
  expect((await res.body()).length).toBeLessThan(700 * 1024);
  for (const [url, script] of [['/', 'charts.js'], ['/reports', 'reports.js'], ['/insights', 'insights.js']]) {
    await page.goto(url);
    const srcs = await page.locator('script[src]').evaluateAll((els) => els.map((e) => e.getAttribute('src')!));
    expect(srcs.filter((s) => s.includes('echarts')), url).toHaveLength(1);
    expect(srcs.findIndex((s) => s.includes('echarts')), url).toBe(srcs.findIndex((s) => s.endsWith(script)) - 1);
    expect(await page.evaluate(() => [typeof (window as any).echarts.init, typeof (window as any).echarts.getInstanceByDom])).toEqual(['function', 'function']);
  }
});
