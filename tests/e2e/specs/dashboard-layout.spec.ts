import { test, expect } from '../fixtures';

// T-99.8, T-99.9 (D-146): KPI cards and the 2/3 + 1/3 grid in every state
const box = async (page: any, sel: string) => (await page.locator(sel).first().boundingBox())!;
const noSideScroll = (page: any) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);
const drawn = (page: any, id: string) => page.waitForFunction((i: string) => (window as any).echarts?.getInstanceByDom(document.getElementById(i)), id);

for (const width of [1440, 1120]) {
  test(`T-99.8 at ${width}px funnel and Asset mix share a row, trend and Goals the next`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto('/?month=2026-11');
    await drawn(page, 'sankey');
    const [grid, f, m, t, g] = [await box(page, '.dashgrid'), await box(page, '.funnelcard'), await box(page, '.mixcard'), await box(page, '.trendcard'), await box(page, '.goalscard')];
    expect(Math.abs(m.y - f.y)).toBeLessThanOrEqual(2);
    expect(Math.abs(g.y - t.y)).toBeLessThanOrEqual(2);
    expect(f.width / grid.width).toBeGreaterThan(0.6);
    expect(f.width / grid.width).toBeLessThan(0.7);
    expect(m.width / grid.width).toBeGreaterThan(0.3);
    expect(m.width / grid.width).toBeLessThan(0.36);
    expect(Math.abs(t.x - f.x)).toBeLessThanOrEqual(2);
    expect(t.y).toBeGreaterThan(f.y + f.height - 1);
    const chart = await box(page, '#nwchart');
    expect(chart.height).toBeGreaterThanOrEqual(220);
    expect(t.y + t.height - (chart.y + chart.height)).toBeLessThanOrEqual(24); // the chart fills its card
    const [k1, k2] = [await box(page, '.kpigroup:nth-child(1)'), await box(page, '.kpigroup:nth-child(2)')];
    expect(Math.abs(k1.y - k2.y)).toBeLessThanOrEqual(2);
    expect(await noSideScroll(page)).toBe(true);
  });
}

for (const width of [800, 390]) {
  test(`T-99.8 at ${width}px one column in order, KPI cards ${width === 800 ? 'side by side' : 'stacked'}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto('/?month=2026-11');
    const ys = [];
    for (const s of ['.kpis', '.funnelcard', '.mixcard', '.trendcard', '.goalscard']) ys.push((await box(page, s)).y);
    expect([...ys].sort((a, b) => a - b)).toEqual(ys);
    expect(new Set(ys).size).toBe(5);
    const [k1, k2] = [await box(page, '.kpigroup:nth-child(1)'), await box(page, '.kpigroup:nth-child(2)')];
    if (width === 800) {
      expect(Math.abs(k1.y - k2.y)).toBeLessThanOrEqual(2);
      expect(k1.width).toBeGreaterThanOrEqual(300);
      expect(k2.width).toBeGreaterThanOrEqual(300);
    } else {
      expect(k2.y).toBeGreaterThan(k1.y + k1.height - 1);
    }
    expect(await noSideScroll(page)).toBe(true);
  });
}

test('T-99.9 first check-in (baseline): money card and Asset mix full width, trend beside Goals', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-08');
  await expect(page.locator('[data-testid=dash-warning]')).toBeVisible();
  await expect(page.locator('#sankey')).toHaveCount(0);
  const [grid, f, m, t, g] = [await box(page, '.dashgrid'), await box(page, '.funnelcard'), await box(page, '.mixcard'), await box(page, '.trendcard'), await box(page, '.goalscard')];
  expect(f.width).toBeGreaterThan(grid.width - 2);
  expect(m.width).toBeGreaterThan(grid.width - 2);
  expect(Math.abs(g.y - t.y)).toBeLessThanOrEqual(2);
  expect(t.width).toBeLessThan(grid.width * 0.7);
});

test('T-99.9 funnel but no Asset mix: money card full width, trend beside Goals', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-11');
  await drawn(page, 'sankey');
  await page.evaluate(() => document.querySelector('.mixcard')!.remove()); // the seed always has a mix; take it away
  const [grid, f, t, g] = [await box(page, '.dashgrid'), await box(page, '.funnelcard'), await box(page, '.trendcard'), await box(page, '.goalscard')];
  expect(f.width).toBeGreaterThan(grid.width - 2);
  expect(Math.abs(g.y - t.y)).toBeLessThanOrEqual(2);
  expect(t.width).toBeLessThan(grid.width * 0.7);
});

test('T-99.9 no check-in for the month: one KPI card and the empty card, both full width', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-06');
  await expect(page.locator('.kpigroup')).toHaveCount(1);
  const [kpis, k, e, grid] = [await box(page, '.kpis'), await box(page, '.kpigroup'), await box(page, '[data-testid=dash-empty]'), await box(page, '.dashgrid')];
  expect(k.width).toBeGreaterThan(kpis.width - 2);
  expect(e.width).toBeGreaterThan(grid.width - 2);
});

test('T-99.9 negative net worth tints the first KPI card red', async ({ page }) => {
  await page.goto('/?month=2026-11');
  expect(Number(await page.locator('[data-testid=nw-value]').getAttribute('data-paise'))).toBeLessThan(0);
  await expect(page.locator('.kpigroup').first()).toHaveClass(/tone-neg/);
});

test('T-99.9 no goals: the empty line sits beside the trend, the chart stays 220px tall', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-11');
  await page.evaluate(() => { // other specs may have added goals; show the empty card
    const c = document.querySelector('.goalscard')!;
    c.querySelectorAll('.gitem, .empty').forEach((e) => e.remove());
    c.insertAdjacentHTML('beforeend', '<p class="empty">No goals for this Scope.</p>');
  });
  await expect(page.locator('.goalscard')).toContainText('No goals for this Scope.');
  const [t, g, chart] = [await box(page, '.trendcard'), await box(page, '.goalscard'), await box(page, '#nwchart')];
  expect(Math.abs(g.y - t.y)).toBeLessThanOrEqual(2);
  expect(chart.height).toBeGreaterThanOrEqual(220);
});

test('T-99.9 an opened Asset mix class stays inside the card, below the chart', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-11');
  await page.locator('.mixlegend details > summary').first().click();
  await expect(page.locator('.mixlegend details[open] .mixaccts').first()).toBeVisible();
  const [legend, card] = [await box(page, '.mixlegend'), await box(page, '.mixcard')];
  expect(legend.y + legend.height).toBeLessThanOrEqual(card.y + card.height);
  expect((await box(page, '#mixchart')).y + 150).toBeLessThanOrEqual(legend.y + 1); // chart above the legend
  expect(await page.locator('.mixcard').evaluate((c) => c.scrollHeight <= c.clientHeight + 1)).toBe(true);
});

test('T-99.9 resizing 1440 to 390 to 1440 redraws the charts inside their cards', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-11');
  await drawn(page, 'nwchart');
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await page.waitForTimeout(300);
    for (const [chart, card] of [['#nwchart', '.trendcard'], ['#mixchart', '.mixcard']]) {
      const [c, k, canvas] = [await box(page, chart), await box(page, card), await box(page, `${chart} canvas`)];
      expect(canvas.x + canvas.width, `${chart} at ${width}`).toBeLessThanOrEqual(k.x + k.width + 1);
      expect(Math.abs(canvas.width - c.width), `${chart} at ${width}`).toBeLessThanOrEqual(2);
    }
    expect(await noSideScroll(page)).toBe(true);
  }
});
