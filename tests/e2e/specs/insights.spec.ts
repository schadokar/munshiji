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
  for (const l of o) expect(l).toMatch(/₹.* · \d+\.\d yrs$/); // T-92.12: years, not months
});

// T-92.12: the chart's labels say what the ETA table says.
test('T-92.12 chart milestone labels match the ETA table years', async ({ page }) => {
  await page.goto('/insights');
  const labels = await page.evaluate(() => (window as any).echarts.getInstanceByDom(document.getElementById('insight-chart')).getOption().series[2].data.map((p: any) => p[2]));
  const rows = await page.locator('[data-testid=insight-eta]').evaluateAll((trs) => trs.map((t) => [...t.querySelectorAll('td')].map((c) => c.textContent!.trim())));
  const want = rows.filter((r) => r.length === 3).map((r) => `${r[0]} · ${r[2]}`); // Target, Date, Years
  expect(labels).toEqual(want);
  for (const l of labels) expect(l).not.toMatch(/\bmo\b/);
});

// T-92.13: the axis stops at ₹20 Cr only on a log axis whose path reaches ₹10 Cr and whose history is below ₹20 Cr.
// The chart is redrawn from edited JSON: insights.js reads the embedded data, so changing it and running the script again is the page loading with other figures.
test('T-92.13 y-axis cap', async ({ page }) => {
  await page.goto('/insights');
  const cr = 1e7;
  const axisMax = (d: any) => page.evaluate(async (d) => {
    const el = document.getElementById('insight-chart')!;
    (window as any).echarts.getInstanceByDom(el).dispose();
    document.getElementById('insight-projection')!.textContent = JSON.stringify(d);
    await new Promise((ok) => { const s = document.createElement('script'); s.src = '/static/js/insights.js?redraw'; s.onload = ok; document.body.append(s); });
    const c = (window as any).echarts.getInstanceByDom(el);
    return { max: c.getOption().yAxis[0].max ?? null, type: c.getOption().yAxis[0].type, top: c.getModel().getComponent('yAxis', 0).axis.scale.getExtent()[1] };
  }, d);
  const m = (month: string, v: number) => [month, v];
  const markers = [{ label: '₹10 Cr', target: 10 * cr, month: '2029-01', months: 26, years: '2.2 yrs', reached: false }];
  const reaches = await axisMax({ log: true, markers, history: [m('2026-01', 1 * cr), m('2026-11', 2 * cr)], path: [m('2026-12', 3 * cr), m('2029-01', 11 * cr)] });
  expect(reaches).toMatchObject({ max: 20 * cr, type: 'log' });
  const above = await axisMax({ log: true, markers, history: [m('2026-01', 30 * cr), m('2026-11', 40 * cr)], path: [m('2026-12', 41 * cr), m('2029-01', 50 * cr)] });
  expect(above.max).toBeNull();
  expect(above.top).toBeGreaterThanOrEqual(50 * cr); // nothing cut off
  const linear = await axisMax({ log: false, markers: [], history: [m('2026-01', -1 * cr), m('2026-11', 2 * cr)], path: [m('2026-12', 3 * cr), m('2029-01', 12 * cr)] });
  expect(linear).toMatchObject({ max: null, type: 'value' });
});

