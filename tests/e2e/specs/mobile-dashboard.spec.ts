import { test, expect } from '../fixtures';

// Dashboard on a phone (D-128): runs only in the mobile-* projects.
test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });

const data = (page: any) => page.evaluate(() => JSON.parse(document.getElementById('sankey-data')!.textContent!));

test('T-73.1 KPIs: two columns, net worth and savings rate span both, short values fit', async ({ page }) => {
  await page.goto('/?month=2026-11');
  const box = async (sel: string) => (await page.locator(sel).first().boundingBox())!;
  const nw = await box('.kpi:has([data-testid=nw-value])'), as = await box('.kpi:has([data-testid=nw-assets])'), li = await box('.kpi:has([data-testid=nw-liabilities])');
  const rate = await box('.kpi:has([data-testid=kpi-rate])');
  expect(nw.width).toBeGreaterThan(as.width * 1.8);
  expect(rate.width).toBeCloseTo(nw.width, 0);
  expect(as.y).toBeCloseTo(li.y, 0);
  expect(li.x).toBeGreaterThan(as.x + as.width - 1);
  for (const k of await page.locator('.kpis .kpi .value').all()) {
    const fits = await k.evaluate((e) => { const c = e.closest('.kpi')!.getBoundingClientRect(), v = e.getBoundingClientRect(); return v.right <= c.right && e.scrollWidth <= e.clientWidth + 1; });
    expect(fits).toBe(true);
  }
  // the short form is the big value (a lakh-scale figure), the exact one stays in title
  const v = page.locator('[data-testid=nw-assets]');
  expect(await v.evaluate((e) => (e as HTMLElement).innerText)).toMatch(/₹[\d.,]+ (L|Cr)$/);
  expect(await v.getAttribute('title')).toMatch(/^₹[\d,]+$/);
});

test('T-73.2 no Sankey at 390: ranked bars with the chart JSON numbers', async ({ page }) => {
  await page.goto('/?month=2026-11');
  expect(await page.locator('#sankey canvas, #sankey svg').count()).toBe(0);
  await expect(page.locator('#sankey')).toBeHidden();
  const sk = await data(page);
  const sinks = sk.nodes.filter((n: any) => n.side === 'right');
  const total = sk.links.filter((l: any) => l.source === 'Money in').reduce((a: number, l: any) => a + l.value, 0);
  const rows = page.locator('.sbars .srow2');
  expect(await rows.count()).toBe(sinks.length);
  const val = (n: any) => sk.links.find((l: any) => l.target === n.name).value;
  const ranked = [...sinks].sort((a: any, b: any) => val(b) - val(a));
  for (let i = 0; i < ranked.length; i++) {
    const n = ranked[i], pct = Math.round((val(n) * 100) / total);
    await expect(rows.nth(i)).toContainText(n.name);
    await expect(rows.nth(i)).toContainText(n.label.slice(n.label.indexOf('  ') + 2, n.label.lastIndexOf(' · ')));
    await expect(rows.nth(i)).toContainText(`${pct}%`);
    expect(await page.locator('.sbars .sbar i').nth(i).evaluate((e) => (e as HTMLElement).style.width)).toBe(`${pct}%`);
  }
  await expect(page.locator('.sbars > p')).toContainText('Money in');
});

test('T-73.2 resizing swaps the Sankey and the bars without a reload', async ({ page }) => {
  await page.goto('/?month=2026-11');
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(page.locator('#sankey canvas, #sankey svg').first()).toBeVisible();
  expect(await page.locator('.sbars').count()).toBe(0);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator('.sbars .srow2').first()).toBeVisible();
  expect(await page.locator('#sankey canvas, #sankey svg').count()).toBe(0);
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(page.locator('#sankey canvas, #sankey svg').first()).toBeVisible();
  expect(await page.locator('.sbars').count()).toBe(0);
});

test('T-73.3 net worth chart fills the card and follows a resize', async ({ page }) => {
  await page.goto('/?month=2026-11');
  const w = () => page.evaluate(() => ({ card: document.querySelector('.card:has(#nwchart)')!.getBoundingClientRect().width, chart: document.querySelector('#nwchart canvas, #nwchart svg')!.getBoundingClientRect().width }));
  let m = await w();
  expect(m.chart).toBeGreaterThan(m.card - 48);
  await page.setViewportSize({ width: 360, height: 800 });
  await expect.poll(async () => { m = await w(); return m.chart <= m.card && m.chart > m.card - 48; }).toBe(true);
});
