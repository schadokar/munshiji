import { test, expect } from '../fixtures';
import { archiveAccounts } from '../lib/cleanup';
import { checkinDate, htmxIdle, profileId, smallText } from '../lib/ui';

// T-35: the production polish pass (D-071). Computed styles, not pixels.
test.afterAll(async ({ baseURL }, info) => archiveAccounts(baseURL!, info.project.name));

const form = () => `/checkins/new?profile=${profileId('Shubham')}&date=${checkinDate()}`;
const css = (loc: any, prop: string) => loc.evaluate((e: Element, p: string) => getComputedStyle(e).getPropertyValue(p), prop);
// WCAG contrast of the element's text colour on its own background (opaque colours only)
const contrast = (loc: any) => loc.evaluate((e: Element) => {
  const lum = (c: string) => {
    const v = c.match(/\d+/g)!.slice(0, 3).map((n) => { const x = +n / 255; return x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4; });
    return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
  };
  const s = getComputedStyle(e);
  const [a, b] = [lum(s.color), lum(s.backgroundColor)].sort((x, y) => y - x);
  return (a + 0.05) / (b + 0.05);
});

test('T-35.1 income rows: 14px name, amount inputs as tall as the asset rows', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  await page.locator('#s3 > header').click().catch(() => {});
  await page.locator('#expandAll').click();
  const name = page.locator('.row.rm .name').first();
  expect(await css(name, 'font-size')).toBe('14px');
  const inc = (await page.locator('.row.rm input.amt').first().boundingBox())!.height;
  const asset = (await page.locator('#s1 input.amt').first().boundingBox())!.height;
  expect(inc).toBe(asset);
});

test('T-35.2 Live panel: label and value share a line, no Settings top border', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const rows = page.locator('#live .kv');
  expect(await rows.count()).toBeGreaterThan(8);
  for (const kv of await rows.all()) {
    const [k, v] = [await kv.locator('> :first-child').boundingBox(), await kv.locator('> :last-child').boundingBox()];
    expect(Math.abs(k!.y - v!.y), await kv.innerText()).toBeLessThan(6);
    if (!(await kv.getAttribute('class'))!.includes('big')) expect((await kv.boundingBox())!.height).toBeLessThan(30);
    expect(await css(kv, 'border-top-width')).toBe('0px');
  }
});

test('T-35.3 drawer Cancel is dark on white; Save account and the footer stay on one line', async ({ page }) => {
  await page.goto('/accounts');
  await page.locator('[data-testid="acct-row"]').first().click();
  const cancel = page.locator('#drawer .dfoot button[data-close]');
  await expect(cancel).toBeVisible();
  expect(await css(cancel, 'background-color')).toBe('rgb(255, 255, 255)');
  expect(await contrast(cancel)).toBeGreaterThanOrEqual(4.5);
  const [hist, save] = [await page.locator('#drawer .dfoot .hist').boundingBox(), await page.locator('#drawer .dfoot button[type=submit]').boundingBox()];
  expect(Math.abs(hist!.y + hist!.height / 2 - (save!.y + save!.height / 2))).toBeLessThan(4);
  expect(save!.height).toBeLessThanOrEqual(36);
  expect(await page.locator('#drawer .dfoot').evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  await page.goto('/goals');
  await page.locator('#new').click();
  expect(await css(page.locator('#drawer button[data-close]', { hasText: 'Cancel' }), 'background-color')).toBe('rgb(255, 255, 255)');
});

test('T-35.4 buttons: near-black primary, secondary Cancel, one height', async ({ page }) => {
  await page.goto(form());
  const save = page.getByRole('button', { name: 'Save snapshot' });
  expect(await css(save, 'background-color')).toBe('rgb(24, 24, 27)');
  expect(await css(save, 'color')).toBe('rgb(255, 255, 255)');
  const cancel = page.getByRole('link', { name: 'Cancel' });
  expect(await css(cancel, 'background-color')).toBe('rgb(255, 255, 255)');
  expect(await css(cancel, 'border-top-width')).toBe('1px');
  const heights = [save, cancel].map(async (l) => (await l.boundingBox())!.height);
  expect(await Promise.all(heights)).toEqual([36, 36]);
});

test('T-35.5 each shared class name is one CSS block', async ({ request }) => {
  const css = await (await request.get('/static/css/app.css')).text();
  for (const cls of ['x', 'goal', 'chip', 'legend', 'sub']) {
    const rules = css.split('}').filter((r) => new RegExp(`(^|[,\\s}])\\.${cls}[\\s,{:.\\[]`).test(r.split('{')[0].trim() + ' ')).map((r) => r.split('{')[0].trim());
    // every selector for the class is either one bare block, or scoped/compounded under the same parent
    const parents = new Set(rules.flatMap((s) => s.split(',').map((p) => p.trim()).filter((p) => p.includes(`.${cls}`)).map((p) => p.split(`.${cls}`)[0].replace(/\s+$/, ''))));
    expect([...parents].filter((p) => p !== '').length, `.${cls}: ${[...parents]}`).toBeLessThanOrEqual(1);
  }
  expect(css).not.toMatch(/\.kv\.sub|\.row\.x\b/);
});

test('T-35.6 check-ins list and commitments: 14px text, ink links, padded empty state', async ({ page }) => {
  await page.goto('/accounts?tab=history');
  const cell = page.locator('.cilist tbody td').first();
  expect(await css(cell, 'font-size')).toBe('14px');
  const edit = page.locator('[data-testid="edit"]').first();
  expect(await css(edit, 'text-decoration-line')).toBe('none');
  expect(await css(edit, 'color')).toBe('rgb(24, 24, 27)');
  await page.goto('/commitments');
  const pill = page.locator('[data-testid="filter-all"]');
  expect(await css(pill, 'text-decoration-line')).toBe('none');
  expect(await css(pill, 'color')).toBe('rgb(24, 24, 27)');
  await page.goto('/commitments?type=nonexistent');
  const empty = page.locator('[data-testid="commitments-empty"]');
  if (await empty.count()) expect(parseInt(await css(empty, 'padding-top'))).toBeGreaterThanOrEqual(24);
});

test('T-35.7 Loans: Schedule variance is neutral at 0 and Sanctioned shows whole rupees', async ({ page }) => {
  await page.goto('/loans');
  const n = await page.locator('[data-testid="loan-item"]').count();
  for (let i = 0; i < n; i++) {
    await page.locator('[data-testid="loan-item"]').nth(i).click();
    const amt = await page.locator('[data-testid="stat-sanctioned"] .v').innerText();
    expect(amt).toMatch(/^₹[\d,]+$/);
    const gap = page.locator('[data-testid="stat-gap"] .v');
    if ((await gap.innerText()).startsWith('₹0')) expect(await css(gap, 'color')).toBe('rgb(24, 24, 27)');
  }
});

test.describe('T-35.8 the primary action sits on the title line', () => {
  for (const [url, action] of [['/accounts', '#add'], ['/goals', '#new'], ['/commitments', '#new']] as const) {
    test(url, async ({ page }) => {
      await page.goto(url);
      const [h1, btn] = [await page.locator('h1').boundingBox(), await page.locator(action).first().boundingBox()];
      expect(btn!.y + btn!.height).toBeGreaterThan(h1!.y);
      expect(btn!.y).toBeLessThan(h1!.y + h1!.height);
      expect(btn!.x).toBeGreaterThan(h1!.x + h1!.width);
    });
  }
  test.describe('under 1024px', () => {
    test.use({ viewport: { width: 900, height: 800 } });
    for (const url of ['/accounts', '/goals', '/commitments', '/settings/profiles']) {
      test(`${url} does not scroll sideways`, async ({ page }) => {
        await page.goto(url);
        expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
      });
    }
  });
});

test('T-34.1 refined by D-071: neutral surfaces, near-black primary, Inter', async ({ page }) => {
  await page.goto('/accounts');
  expect(await css(page.locator('body'), 'background-color')).toBe('rgb(247, 247, 248)');
  expect(await css(page.locator('body'), 'color')).toBe('rgb(24, 24, 27)');
  expect(await css(page.locator('.card').first(), 'background-color')).toBe('rgb(255, 255, 255)');
  expect(await css(page.locator('[data-testid=snapshot-btn]'), 'background-color')).toBe('rgb(24, 24, 27)'); // T-92.1: + Add account is secondary now
  expect(await css(page.locator('[data-testid=snapshot-btn]'), 'color')).toBe('rgb(255, 255, 255)');
  expect(await css(page.locator('body'), 'font-family')).toMatch(/^Inter/);
});

// T-41.6: icons are 14px, take the text colour, never scroll the page sideways, and no label wraps.
test('T-41.6 icons across the app', async ({ page }) => {
  const pages = ['/', '/accounts', '/goals', '/loans', '/settings/profiles', form()];
  for (const [width, label] of [[1440, 'wide'], [1000, 'narrow']] as const) {
    await page.setViewportSize({ width, height: 900 });
    for (const p of pages) {
      await page.goto(p);
      await htmxIdle(page);
      const icons = page.locator('svg.ic');
      expect(await icons.count(), `${p} has icons`).toBeGreaterThan(7);
      for (const box of await icons.evaluateAll((els) => els.map((e) => e.getBoundingClientRect()))) {
        if (box.width > 0) expect([box.width, box.height], `${p} icon size`).toEqual([14, 14]);
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `${p} ${label} scrolls sideways`).toBe(true);
    }
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/accounts');
  const on = page.locator('.nav a.on');
  expect(await css(on.locator('svg.ic'), 'color')).toBe(await css(on, 'color'));
  for (const h of await page.locator('.nav a').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height))) expect(h).toBe(36);
  await page.goto('/settings/profiles');
  for (const h of await page.locator('.setnav a').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height))) expect(h).toBe(36);
  await page.goto('/');
  const labels = page.locator('.kpi .label');
  for (const h of await labels.evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height))) expect(h).toBeLessThan(24);
});

// T-50.5: the mascot image loads on the sign-in page and the empty dashboard (D-099).
test('T-50.5 mascot loads on login and the empty dashboard', async ({ page, browser, baseURL }) => {
  const anon = await browser.newContext({ baseURL });
  const login = await anon.newPage();
  await login.goto('/login');
  expect(await login.locator('img.mascot').evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0);
  await anon.close();
  await page.goto('/?month=2000-01');
  expect(await page.locator('[data-testid=dash-empty] img.mascot').evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0);
});

// T-64.2: the Snapshot header actions sit at the right edge, Take snapshot left of + Add account (D-124).
test('T-64.2 /accounts header actions are right-aligned', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/accounts');
  const head = (await page.locator('.phead').boundingBox())!;
  const add = (await page.locator('#add').boundingBox())!;
  const snap = (await page.locator('[data-testid=snapshot-btn]').boundingBox())!;
  expect(head.x + head.width - (add.x + add.width)).toBeLessThanOrEqual(2);
  expect(add.x - (snap.x + snap.width)).toBeLessThan(20);
  expect(snap.x + snap.width).toBeLessThanOrEqual(add.x);
});

// the Add account drawer shows a blank required value in the app's own error style, not the browser's bubble
test('Add account: blank Current shows the inline error, not the browser bubble', async ({ page }) => {
  await page.goto('/accounts');
  await page.locator('#add').click();
  await page.locator('#drawer input[name=name]').fill('Blank value');
  await page.locator('#drawer button[type=submit]').click();
  const err = page.locator('#drawer [data-testid=err-current]');
  await expect(err).toBeVisible();
  // the field is outlined in red; a field without an error keeps the normal border
  expect(await css(page.locator('#drawer input[name=current]'), 'border-top-color')).not.toBe(await css(page.locator('#drawer input[name=name]'), 'border-top-color'));
});

// T-92.24: no visible text under 12px on any page.
test('T-92.24 no visible text computes to under 12px', async ({ page }) => {
  const sections = ['mylogin', 'profiles', 'tags', 'categories', 'kinds', 'logins', 'backup', 'market'];
  const small: string[] = [];
  for (const p of ['/', '/accounts', '/accounts?tab=history', '/loans', '/goals', '/reports', '/reports?tab=timeline', '/commitments', '/insights', '/settings',
    ...sections.map((s) => `/settings/${s}`), form()]) {
    await page.goto(p);
    await htmxIdle(page);
    for (const t of await smallText(page)) small.push(`${p} ${t}`);
  }
  expect(small).toEqual([]);
});
