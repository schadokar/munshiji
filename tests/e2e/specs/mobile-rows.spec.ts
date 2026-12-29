import { test, expect } from '../fixtures';
import { expectDrawerOpen, htmxIdle, profileId, smallText } from '../lib/ui';

// Rows instead of tables on a phone (D-128): runs only in the mobile-* projects.
test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });

const sections = ['mylogin', 'profiles', 'tags', 'categories', 'kinds', 'logins', 'backup', 'market'];
const pages = () => ['/', '/accounts', '/accounts?tab=history', '/loans', '/goals', '/reports', '/reports?tab=timeline',
  '/commitments', '/insights', '/settings', ...sections.map((s) => `/settings/${s}`), `/checkins/new?profile=${profileId('Shubham')}`];
const attr = (page: any, sel: string) => page.locator(sel).first().getAttribute('hx-get');
const sideways = (page: any) => page.evaluate(() => ({ page: document.documentElement.scrollWidth, win: innerWidth }));

for (const w of [360, 390]) {
  test(`T-72.1 no page scrolls sideways at ${w}px`, async ({ page }) => {
    await page.setViewportSize({ width: w, height: 844 });
    const wide: string[] = [];
    for (const p of pages()) {
      await page.goto(p);
      const s = await sideways(page);
      if (s.page > w) wide.push(`${p} ${s.page}`);
      // clipped containers (overflow:hidden) hide a scrollWidth overflow, so look at every box too
      const out = await page.evaluate((vw: number) => [...document.querySelectorAll<HTMLElement>('.content *')].filter((e) => e.offsetParent !== null && e.getBoundingClientRect().width > 0
        && e.getBoundingClientRect().right > vw + 1 && !e.closest('.tip,.dp,#bars,#line,#flow,svg,canvas,[hidden]')).slice(0, 3).map((e) => `${e.tagName}.${e.className}`), w);
      if (out.length) wide.push(`${p} boxes past the edge: ${out.join(' ')}`);
    }
    expect(wide).toEqual([]);
  });

  test(`T-72.1 no drawer scrolls sideways at ${w}px`, async ({ page }) => {
    await page.setViewportSize({ width: w, height: 844 });
    const drawers: [string, (p: any) => Promise<string>][] = [
      ['/accounts', async () => '/accounts/drawer'], ['/accounts', async () => '/accounts/drawer?kind=home_loan'],
      ['/accounts', async () => '/accounts/drawer?kind=gold'],
      ['/accounts', async (p) => (await attr(p, '[data-testid=acct-row]'))!],
      ['/goals', async () => '/goals/drawer'],
      ['/commitments', async () => '/commitments/drawer'],
      ['/settings/profiles', async () => '/settings/drawer?kind=profile'], ['/settings/logins', async () => '/settings/drawer?kind=login'],
      ['/settings/logins', async (p) => (await attr(p, '[data-testid=reset]'))!], ['/loans', async (p) => (await attr(p, '#cr'))!],
    ];
    const wide: string[] = [];
    for (const [path, url] of drawers) {
      await page.goto(path);
      await page.waitForFunction(() => (window as any).htmx);
      const u = await url(page);
      await page.evaluate((x: string) => (window as any).htmx.ajax('GET', x, '#drawer-body'), u);
      await expectDrawerOpen(page);
      await htmxIdle(page);
      await page.waitForFunction(() => document.getElementById('drawer')!.getBoundingClientRect().x === 0);
      const d = await page.evaluate(() => { const e = document.getElementById('drawer')!; return { s: e.scrollWidth, c: e.clientWidth, b: document.documentElement.scrollWidth }; });
      if (d.s > innerWidthOf(w) || d.b > w) wide.push(`${u} drawer ${d.s} page ${d.b}`);
      // every control and heading stays inside the screen
      const out = await page.evaluate((vw: number) => [...document.querySelectorAll<HTMLElement>('#drawer-body *')].filter((e) => e.offsetParent !== null)
        .filter((e) => e.getBoundingClientRect().right > vw + 1 && !e.closest('[hidden]')).slice(0, 3).map((e) => e.outerHTML.slice(0, 50)), w);
      if (out.length) wide.push(`${u} overflows: ${out.join(' | ')}`);
    }
    expect(wide).toEqual([]);
  });
}
const innerWidthOf = (w: number) => w;

test('T-72.2 Snapshot balances are two-line rows with the value on the right', async ({ page }) => {
  await page.goto('/accounts');
  await expect(page.locator('.arow.h').first()).toBeHidden();
  const row = page.locator('[data-testid=acct-row]').first();
  const nm = (await row.locator('.nm b').boundingBox())!, kind = (await row.locator('.kind').boundingBox())!, val = (await row.locator('.val').boundingBox())!;
  expect(kind.y, 'kind/owner on the second line').toBeGreaterThan(nm.y + nm.height - 2);
  expect(val.x + val.width, 'value right-aligned').toBeGreaterThan(390 - 40);
  expect(val.x + val.width).toBeLessThanOrEqual(390);
  expect(nm.x).toBeGreaterThanOrEqual(0);
  // every visible row keeps name and value inside the screen
  const bad = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>('[data-testid=acct-row],[data-testid=brk-sum]')].flatMap((r) =>
    [r.querySelector<HTMLElement>('.nm b'), r.querySelector<HTMLElement>('.val')].map((e) => e && e.getBoundingClientRect()).filter((b) => !b || b.width === 0 || b.left < 0 || b.right > innerWidth)).length);
  expect(bad).toBe(0);
  // group header keeps "+ New" and the total
  const grp = page.locator('.arow.grp').first();
  await expect(grp.locator('[data-testid=grp-new]')).toBeVisible();
  await expect(grp.locator('[data-testid=grp-total]')).toBeVisible();
  const gt = (await grp.locator('[data-testid=grp-total]').boundingBox())!;
  expect(gt.x + gt.width).toBeLessThanOrEqual(390);
  expect(gt.x, 'total sits right of the title').toBeGreaterThan(195);
  // brokerage holdings stay nested
  const brk = page.locator('[data-testid=brk]').first();
  if (await brk.count()) {
    await brk.locator('summary').click();
    const p = (await brk.locator('summary .nm').boundingBox())!, c = (await brk.locator('.child .nm').first().boundingBox())!;
    expect(c.x, 'holding indented under its account').toBeGreaterThan(p.x + 10);
  }
});

test('T-72.3 Reports summary is one card per month with four labelled amounts', async ({ page }) => {
  await page.goto('/reports');
  await expect(page.locator('[data-testid=sum-head]')).toBeHidden();
  const rows = page.locator('[data-testid=sum-row]');
  expect(await rows.count()).toBeGreaterThan(1);
  const first = rows.first();
  const labels = await first.evaluate((tr) => ['money-in', 'money-out', 'invested', 'cash'].map((k) => {
    const td = tr.querySelector<HTMLElement>(`td[data-col=${k}]`)!;
    return td ? [getComputedStyle(td, '::before').content, td.getBoundingClientRect().width > 0 && getComputedStyle(td).display !== 'none'] : null;
  }));
  expect(labels).toEqual([['"Money in"', true], ['"Money out"', true], ['"Invested"', true], ['"Cash left"', true]]);
    const a = (await first.locator('td[data-col=money-in]').boundingBox())!, b = (await first.locator('td[data-col=invested]').boundingBox())!;
  const e = (await first.locator('td[data-col=money-out]').boundingBox())!;
  expect(e.x, 'two columns').toBeGreaterThan(a.x + 20);
  expect(b.y, 'second row of the 2x2').toBeGreaterThan(a.y + 10);
  await expect(page.locator('[data-testid=sum-row] .missing').first()).toBeVisible();
  const r1 = (await rows.nth(0).boundingBox())!, r2 = (await rows.nth(1).boundingBox())!;
  expect(r2.y, 'cards stack').toBeGreaterThan(r1.y + r1.height - 2);
  const tot = page.locator('[data-testid=sum-total]');
  await expect(tot).toBeVisible();
  await expect(tot.locator('td[data-col=money-in]')).toBeVisible();
});

test('T-72.3 Account timeline is one row per check-in with date, value and change', async ({ page }) => {
  await page.goto('/reports?tab=timeline');
  await expect(page.locator('[data-testid=tl-head]')).toBeHidden();
  const rows = page.locator('[data-testid=tl-row]');
  expect(await rows.count()).toBeGreaterThan(0);
  const r = rows.first();
  const [d, v, c] = await Promise.all([r.locator('td').nth(0), r.locator('td').nth(1), r.locator('td.chg')].map((l) => l.boundingBox()));
  for (const b of [d!, v!]) { expect(b.x).toBeGreaterThanOrEqual(0); expect(b.x + b.width).toBeLessThanOrEqual(390); }
  expect(d!.x).toBeLessThan(v!.x);
  expect(c!.x + c!.width).toBeLessThanOrEqual(390);
  const box = (await r.boundingBox())!;
  expect(box.height, 'two lines, not a tall card').toBeLessThan(110);
});

test('T-72.4 Loans EMI rows, History and Commitments rows fit the screen', async ({ page }) => {
  await page.goto('/loans');
  await expect(page.locator('[data-testid=emi-row]').first()).toBeVisible();
  const inside = (page: any, sel: string) => page.evaluate((s: string) => [...document.querySelectorAll<HTMLElement>(s)].filter((e) => e.offsetParent !== null)
    .filter((e) => { const b = e.getBoundingClientRect(); return b.left < 0 || b.right > innerWidth; }).length, sel);
  expect(await inside(page, '[data-testid=emi-row] td, .stat, .dh .btn, .dh button')).toBe(0);
  const s = await page.locator('.ldetail .stats .stat').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().x)));
  expect(s[0]).toBe(s[2]);
  expect(s[0]).not.toBe(s[1]);
  await page.goto('/accounts?tab=history');
  const ci = page.locator('[data-testid=ci-row]').first();
  await expect(ci).toBeVisible();
  await expect(page.locator('.cilist thead')).toBeHidden();
  expect(await inside(page, '[data-testid=ci-row] td, [data-testid=ci-row] a')).toBe(0);
  await expect(ci.getByTestId('edit')).toBeVisible();
  await page.goto('/commitments');
  await page.waitForFunction(() => (window as any).htmx);
  await page.evaluate(() => (window as any).htmx.ajax('GET', '/commitments/drawer', '#drawer-body'));
  await expectDrawerOpen(page);
  await htmxIdle(page);
  await page.locator('#drawer select[name=type]').selectOption('bills');
  await htmxIdle(page);
  await page.locator('#drawer input[name=name]').fill('Rows bill');
  await page.locator('#drawer input[name=amount]').fill('1,200');
  await page.locator('#drawer select[name=frequency]').selectOption('yearly');
  await htmxIdle(page);
  await page.locator('#drawer select[name=due_month]').selectOption('6');
  await page.locator('#drawer .actions button[type=submit]').click();
  const cr = page.locator('[data-testid=commitment-row]', { hasText: 'Rows bill' });
  await expect(cr).toBeVisible();
  expect(await inside(page, '[data-testid=commitment-row] span')).toBe(0);
  expect((await cr.boundingBox())!.height, 'two lines').toBeLessThan(90);
  await page.evaluate((u: string) => (window as any).htmx.ajax('GET', u, '#drawer-body'), (await cr.getAttribute('hx-get'))!);
  await htmxIdle(page);
  await page.locator('#drawer [form=cdelete]').click(); // leave the household as the seed built it
  await expect(cr).toHaveCount(0);
  await page.goto('/settings/profiles');
  const sr = page.locator('[data-testid=set-row]').first();
  await expect(sr).toBeVisible();
  expect(await inside(page, '[data-testid=set-row] button, [data-testid=set-row] b, [data-testid=set-row] small')).toBe(0);
  await page.goto('/settings/logins');
  expect(await inside(page, '[data-testid=set-row] button, [data-testid=set-row] b')).toBe(0);
});

test('T-72.1 goal drawer funding rows do not overlap', async ({ page }) => {
  await page.goto('/goals');
  await page.waitForFunction(() => (window as any).htmx);
  await page.evaluate(() => (window as any).htmx.ajax('GET', '/goals/drawer', '#drawer-body'));
  await htmxIdle(page);
  await page.waitForFunction(() => document.getElementById('drawer')!.getBoundingClientRect().x === 0);
  await page.locator('#drawer .members label', { hasText: 'Shubham' }).locator('input').check();
  await htmxIdle(page);
  const add = page.locator('#drawer select[name=add]');
  await add.selectOption({ index: 1 }); // the dropdown lists accounts not yet in the goal; picking one adds its row
  await expect(page.locator('[data-testid=alloc-row]')).toHaveCount(1);
  await htmxIdle(page);
  await expect(page.locator('.atable .ar.h')).toBeHidden();
  const row = page.locator('[data-testid=alloc-row]').first();
  const [n, v, i] = await Promise.all([row.locator('span').nth(0), row.locator('span').nth(1), row.locator('input.pct')].map((l) => l.boundingBox()));
  expect(n!.x + n!.width, 'name stays left of the value').toBeLessThanOrEqual(v!.x + 1);
  for (const b of [n!, v!, i!]) { expect(b.x).toBeGreaterThanOrEqual(0); expect(b.x + b.width).toBeLessThanOrEqual(390); }
});

// T-92.24: on a phone too, no visible text under 12px, and the tab bar labels stay on one line at 360px.
test('T-92.24 no visible text computes to under 12px; tab labels stay on one line at 360px', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 844 });
  const small: string[] = [];
  for (const p of pages()) {
    await page.goto(p);
    await htmxIdle(page);
    for (const t of await smallText(page)) small.push(`${p} ${t}`);
  }
  expect(small).toEqual([]);
  await page.goto('/');
  const wrapped = await page.evaluate(() => [...document.querySelectorAll('.tabbar > a > span, .tabbar summary > span')]
    .filter((s) => { const r = document.createRange(); r.selectNodeContents(s); return r.getClientRects().length > 1; }).map((s) => s.textContent));
  expect(wrapped).toEqual([]);
});
