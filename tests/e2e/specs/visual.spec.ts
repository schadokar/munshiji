import { test, expect } from '../fixtures';
import { checkinDate, htmxIdle, profileId } from '../lib/ui';

// V cases: screenshot baselines (tests/e2e/specs/visual.spec.ts-snapshots/). A changed baseline is
// reviewed by eye: `npm run update` rewrites them. The footer carries the build version, so it is masked.
const mask = (page: any) => [page.locator('.foot'), page.locator('[data-pick=date]')];
const shot = (page: any, name: string, target?: any) =>
  expect(target ?? page).toHaveScreenshot(name + '.png', { mask: mask(page), fullPage: !target, maxDiffPixelRatio: 0.03 });

async function ready(page: any, url: string) {
  await page.goto(url);
  await page.waitForLoadState('networkidle');
  await htmxIdle(page);
  await page.evaluate(() => document.fonts.ready);
}

test('R-01 Monthly summary: bars for income, spent, invested and loan principal, then the table', async ({ page }) => {
  await ready(page, '/reports?from=2026-10&to=2026-11'); // a fixed range: the default moves with the calendar
  await shot(page, 'r01-reports-summary');
});

test('R-07 Account timeline: value line and the By check-in table', async ({ page }) => {
  await ready(page, '/reports?tab=timeline');
  await page.selectOption('select[name=account]', { label: 'Axis Bluechip Fund · Shubham' });
  await page.waitForURL(/account=/);
  await ready(page, page.url());
  await shot(page, 'r07-reports-timeline');
});

test('D-02 the funnel: income lines on the left, where it went on the right', async ({ page }) => {
  await ready(page, '/?month=2026-11');
  await shot(page, 'd02-funnel', page.locator('.card', { has: page.locator('#sankey') }));
});

test('D-08 the net worth card', async ({ page }) => {
  await ready(page, '/?month=2026-11');
  await shot(page, 'd08-net-worth', page.locator('.card', { has: page.locator('#nwchart') }));
});

test('X-10 flow colours: the KPI strip and the funnel share one palette', async ({ page }) => {
  await ready(page, '/?month=2026-11');
  await shot(page, 'x10-flow-colours', page.locator('.kpis'));
  const dots = await page.locator('.kpi .sq').evaluateAll((els) => els.map((e) => getComputedStyle(e).backgroundColor));
  // net worth (accent), assets (income), liabilities (spending), income, spent, savings rate (cash)
  expect(dots).toEqual(['rgb(79, 70, 229)', 'rgb(22, 163, 74)', 'rgb(225, 29, 72)', 'rgb(22, 163, 74)', 'rgb(225, 29, 72)', 'rgb(13, 148, 136)']);
});

test('X-04 amount columns are right-aligned in every table', async ({ page }) => {
  await ready(page, '/reports?from=2026-10&to=2026-11'); // a table whose rows no other spec adds to
  await shot(page, 'x04-reports-table', page.locator('.tablecard').first());
  for (const url of ['/accounts', '/transactions', '/reports?from=2026-10&to=2026-11']) {
    await page.goto(url);
    const aligns = await page.locator('.val, .rtable td[data-col="income"], .tx > .r').evaluateAll((els) => els.map((e) => getComputedStyle(e).textAlign));
    expect(aligns.length, url).toBeGreaterThan(0);
    expect(new Set(aligns), url).toEqual(new Set(['right']));
    expect(await page.evaluate(() => getComputedStyle(document.body).fontVariantNumeric)).toContain('tabular-nums');
  }
});

test.describe('X-09 narrower than 1024 px', () => {
  test.use({ viewport: { width: 900, height: 800 } });
  for (const [name, url] of [['dashboard', '/'], ['accounts', '/accounts'], ['reports', '/reports?from=2026-10&to=2026-11'], ['check-in form', `/checkins/new?profile=${'P'}&date=${checkinDate()}`]] as const) {
    test(`${name}: the sidebar collapses and nothing scrolls sideways`, async ({ page }) => {
      await ready(page, url.replace('P', profileId('Shubham')));
      const side = await page.locator('.side').boundingBox();
      expect(side!.width, 'the sidebar is a strip, not a column').toBeGreaterThan(800);
      expect(side!.height).toBeLessThan(120);
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      if (name !== 'reports') expect(wide, 'horizontal scroll').toBeLessThanOrEqual(0); // the monthly table scrolls inside its card
      if (name === 'dashboard' || name === 'check-in form') await shot(page, `x09-${name.replace(' ', '-')}`);
    });
  }
});

test('C-26 the Live panel stays in view while the form scrolls', async ({ page }) => {
  await ready(page, `/checkins/new?profile=${profileId('Shubham')}&date=${checkinDate()}`);
  const panel = page.locator('#live');
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  await page.waitForTimeout(100);
  const box = await panel.boundingBox();
  const viewport = page.viewportSize()!;
  expect(box!.y).toBeGreaterThanOrEqual(0);
  expect(box!.y + Math.min(box!.height, 200)).toBeLessThanOrEqual(viewport.height);
  await shot(page, 'c26-live-panel-scrolled', undefined);
});
