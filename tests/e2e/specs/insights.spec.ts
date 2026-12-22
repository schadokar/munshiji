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
  expect(o.points).toBeGreaterThan(0);
  expect(o.min).toBeLessThan(0);
  await page.goto('/scope?to=household&next=/');
});
