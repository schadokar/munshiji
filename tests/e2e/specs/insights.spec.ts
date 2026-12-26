import { test, expect } from '../fixtures';
import { profileId } from '../lib/ui';

// T-81.5 desktop: the four health cards sit in one row and the projection chart is drawn.
test('T-81.5 cards in a row, projection chart renders', async ({ page }) => {
  await page.goto('/insights');
  await expect(page.locator('.side a[href="/insights"]')).toBeVisible();
  const cards = page.locator('[data-testid=insight-ratio]');
  await expect(cards).toHaveCount(4);
  const tops = await cards.evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)));
  expect(new Set(tops).size).toBe(1);
  await expect(page.locator('#insight-chart canvas')).toBeVisible();
  await expect(page.locator('[data-testid=insight-eta]')).toHaveCount(4);
});

// A scope with negative net worth (Priya: her car loan is larger than her assets) cannot use a log axis; the history must still be drawn.
test('projection chart draws history when net worth is negative', async ({ page }) => {
  await page.goto(`/scope?to=${profileId('Priya')}&next=/insights`);
  await expect(page.locator('#insight-chart canvas')).toBeVisible();
  const o = await page.evaluate(() => {
    const c = (window as any).echarts.getInstanceByDom(document.getElementById('insight-chart')).getOption();
    return { axis: c.yAxis[0].type, points: c.series[0].data.length, min: Math.min(...c.series[0].data.map((p: any) => p[1])) };
  });
  expect(o.axis).toBe('value');
  await expect(page.locator('body')).not.toContainText('Log scale');
  const fmt = await page.evaluate(() => (window as any).echarts.getInstanceByDom(document.getElementById('insight-chart')).getOption().yAxis[0].axisLabel.formatter(-20000000));
  expect(fmt).toBe('−₹2 Cr');
  expect(o.points).toBeGreaterThan(0);
  expect(o.min).toBeLessThan(0);
  await page.goto('/scope?to=household&next=/');
});

// Sir's three Insights tweaks: tips, a full-width ETA table, and "mo" labels on the chart dots.
test('tip opens on click; ETA table spans its card; dots say how many months', async ({ page }) => {
  await page.goto('/insights');
  const btn = page.locator('[data-testid=insight-ratio][data-id=emi] .info');
  await btn.click();
  await expect(page.locator('#tip-ins-emi')).toBeVisible();
  const t = await page.locator('table[data-testid=insight-etas]').evaluate((e) => [e.getBoundingClientRect().width, e.parentElement!.clientWidth]);
  expect(t[0]).toBeGreaterThan(t[1] * 0.9); // the ETA table spans its card
  const o = await page.evaluate(() => {
    const c = (window as any).echarts.getInstanceByDom(document.getElementById('insight-chart')).getOption();
    return c.series[2].data.map((p: any) => p[2]);
  });
  expect(o.length).toBeGreaterThan(0);
  const axis = await page.evaluate(() => (window as any).echarts.getInstanceByDom(document.getElementById('insight-chart')).getOption().yAxis[0].type);
  expect(/Log scale/.test(await page.locator('body').innerText())).toBe(axis === 'log'); // the note follows the axis
  for (const l of o) expect(l).toMatch(/₹.* · \d+ mo$/);
});
