import { test, expect } from '../fixtures';
import { request } from '@playwright/test';
import { archiveAccounts } from '../lib/cleanup';
import { htmxIdle } from '../lib/ui';

test.afterAll(async ({ baseURL }, info) => archiveAccounts(baseURL!, info.project.name));

test('N-01 Loans: the list shows each loan, the first is selected, a click selects another', async ({ page }) => {
  await page.goto('/loans');
  const items = page.locator('[data-testid="loan-item"]');
  expect(await items.count()).toBeGreaterThanOrEqual(2); // the seed has two; earlier specs may add loans
  await expect(items.first()).toHaveClass(/\bon\b/);
  await expect(items.first()).toContainText('left');
  await expect(items.first()).toContainText('of principal repaid');
  const first = await page.locator('[data-testid="loan-title"]').innerText();
  await items.nth(1).click();
  await expect(page.locator('[data-testid="loan-title"]')).not.toHaveText(first);
  await expect(page.locator('[data-testid="loan-item"].on')).toHaveCount(1);
});

// T-99.1: the EMI table scrolls inside its card; phones keep stacked rows
test('T-99.1 Loans: the EMIs card scrolls sideways at 1120px, stacked rows without a scrollbar at 390px', async ({ page }) => {
  await page.setViewportSize({ width: 1120, height: 900 });
  await page.goto('/loans');
  const card = page.locator('.card:has(>table.emit)').first();
  const m = () => card.evaluate((c) => ({ sw: c.scrollWidth, cw: c.clientWidth, ox: getComputedStyle(c).overflowX }));
  const wide = await m();
  expect(wide.ox).toBe('auto');
  expect(wide.sw).toBeGreaterThan(wide.cw);
  const reach = await card.evaluate((c) => {
    c.scrollLeft = c.scrollWidth;
    const rate = c.querySelector('table.emit th:last-child, table.emit tr:has(>th) > :last-child')!.getBoundingClientRect();
    return rate.right <= c.getBoundingClientRect().right + 1;
  });
  expect(reach).toBe(true);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForTimeout(300);
  const narrow = await m();
  expect(narrow.sw).toBeLessThanOrEqual(narrow.cw);
  expect(await card.locator('table.emit tr:has(td)').first().evaluate((r) => getComputedStyle(r).display)).toBe('grid');
});

// phase 2 (D-121)
test.skip('T-04 Transactions: the Withdrawals switch shows only withdrawals', async ({ page }) => {
  await page.goto('/transactions');
  await expect(page.locator('[data-testid="tx-row"]', { hasText: 'Rent' }).first()).toBeVisible();
  await page.locator('button[name=kind][value=withdrawals]').click();
  await expect(page).toHaveURL(/kind=withdrawals/);
  const rows = page.locator('[data-testid="tx-row"]');
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText('Withdrawal');
  await expect(rows.first()).toContainText('₹1,50,000');
  await expect(page.locator('[data-testid="tx-row"]', { hasText: 'Rent' })).toHaveCount(0);
});

test('R-10 Reports: the account picker is grouped as on Accounts', async ({ page }) => {
  await page.goto('/reports?tab=timeline');
  const labels = await page.locator('select[name=account] optgroup').evaluateAll((els) => els.map((e) => (e as HTMLOptGroupElement).label));
  expect(labels).toEqual(['Cash & bank', 'Investments', 'Money lent', 'Credit cards', 'Loans']);
  await page.selectOption('select[name=account]', { label: 'Home loan · Shubham' });
  await expect(page).toHaveURL(/account=/);
  await expect(page.locator('[data-testid="tl-head"]')).toContainText('EMI paid');
});

test('D-03 the funnel labels each band with its amount and its share of income', async ({ page }) => {
  await page.goto('/');
  const labels = await page.evaluate(() => {
    const chart = (window as any).echarts.getInstanceByDom(document.getElementById('sankey'));
    return chart.getOption().series[0].data.map((n: any) => n.label.formatter as string);
  });
  expect(labels.length).toBeGreaterThan(5);
  expect(labels.filter((l: string) => /₹.*· \d+%/.test(l)).length, 'sink labels with amount and %').toBeGreaterThan(3);
});

test('X-13 keyboard only: Tab goes through the sign-in form with a visible focus, Enter signs in', async ({ browser, baseURL, browserName }) => {
  const ctx = await browser.newContext({ baseURL, storageState: undefined });
  const page = await ctx.newPage();
  await page.goto('/login');
  const seen: string[] = [];
  const stops = browserName === 'webkit' ? 2 : 3; // Safari's Tab skips buttons unless Full Keyboard Access is on
  for (let i = 0; i < stops; i++) {
    await page.keyboard.press('Tab');
    seen.push(await page.evaluate(() => (document.activeElement as HTMLElement).getAttribute('name') ?? document.activeElement!.tagName.toLowerCase()));
    const outline = await page.evaluate(() => getComputedStyle(document.activeElement!).outlineStyle);
    expect(outline, `focus visible on ${seen[i]}`).not.toBe('none');
    if (seen[i] === 'username') await page.keyboard.type('shubham');
    if (seen[i] === 'password') await page.keyboard.type('correct-horse-1');
  }
  expect(seen).toEqual(['username', 'password', 'button'].slice(0, stops));
  if (stops === 3) await page.keyboard.press('Shift+Tab');
  await page.keyboard.press('Enter'); // Enter in the password field submits
  await expect(page).toHaveURL(/\/$/);
  await ctx.close();
});

test('X-13 keyboard only: open the Add account drawer with Enter and save it with Enter', async ({ page }, info) => {
  await page.goto('/accounts');
  await page.locator('#add').focus();
  await page.keyboard.press('Enter');
  await expect(page.locator('body')).toHaveClass(/\bopen\b/);
  await htmxIdle(page);
  const name = `Keyboard ${info.project.name}`;
  await page.locator('#drawer input[name=q]').fill('hdfc');
  await page.locator('#drawer #catres li[data-id]').first().click();
  await page.locator('#drawer input[name=name]').focus(); // the nickname; the first field is now the Kind select
  await page.keyboard.type(name);
  await page.locator('#drawer input[name=current]').fill('5,000');
  await page.keyboard.press('Enter');
  await expect(page.locator('[data-testid="acct-row"]', { hasText: name })).toBeVisible();
});

test('L-09 signing out ends the session; the Back button shows no data', async ({ browser, baseURL }) => {
  const ctx = await browser.newContext({ baseURL, storageState: undefined }); // its own session: the shared one stays valid
  const page = await ctx.newPage();
  await page.goto('/login');
  await page.fill('input[name=username]', 'shubham');
  await page.fill('input[name=password]', 'correct-horse-1');
  await page.locator('button[type=submit]').click();
  await expect(page.locator('[data-testid="kpi-money-in"]')).toBeVisible();
  await page.locator('[data-testid="account-block"] summary').click(); // desktop: sidebar account block (D-149)
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page).toHaveURL(/\/login/);
  await page.goBack();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('[data-testid="kpi-money-in"]')).toHaveCount(0);
  await expect(page.locator('input[name=password]')).toBeVisible();
  await ctx.close();
});

test('T-36 dashboard grid: Asset mix beside the funnel and Goals beside the trend at 1440px, one column under 1024px, chart labelled', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-11');
  const box = async (sel: string) => (await page.locator(sel).first().boundingBox())!;
  const funnel = await box('.card:has(#sankey)'), nw = await box('.card:has(#nwchart)');
  const mix = await box('.mixcard'), goals = await box('.goalscard'), grid = await box('.dashgrid');
  expect(Math.abs(mix.y - funnel.y)).toBeLessThanOrEqual(2); // T-36.1
  expect(Math.abs(goals.y - nw.y)).toBeLessThanOrEqual(2);
  for (const c of [mix, goals]) {
    expect(c.width / grid.width).toBeGreaterThan(0.3);
    expect(c.width / grid.width).toBeLessThan(0.36);
  }
  expect(nw.y).toBeGreaterThan(funnel.y + funnel.height - 1);
  expect(Math.abs(nw.x - funnel.x)).toBeLessThanOrEqual(2);

  // T-36.4 and T-36.5: axis labels and tooltip format, every funnel label drawn without overlapping
  const opt = await page.evaluate(() => {
    const c = (window as any).echarts.getInstanceByDom(document.getElementById('nwchart'));
    const o = c.getOption();
    const labels: string[] = o.xAxis[0].data;
    return {
      first: labels[0], last: labels[labels.length - 1], shown: [0, 1, labels.length - 1].map((i) => o.xAxis[0].axisLabel.interval(i)),
      yFmt: o.yAxis[0].axisLabel.formatter(1234500000), tip: o.tooltip[0].valueFormatter(1234500000),
    };
  });
  expect(opt.shown).toEqual([true, false, true]);
  expect(opt.yFmt).toBe('₹1.2 Cr');
  expect(opt.tip).toBe('₹1,23,45,000');
  // 8 expense categories (seeded Sep 2026): every funnel label is drawn and none overlaps another
  await page.goto('/?month=2026-09');
  await page.waitForFunction(() => (window as any).echarts?.getInstanceByDom(document.getElementById('sankey')));
  const texts = await page.evaluate(() => {
    const zr = (window as any).echarts.getInstanceByDom(document.getElementById('sankey')).getZr();
    return zr.storage.getDisplayList().filter((e: any) => e.type === 'tspan' || e.type === 'text' || e.style?.text)
      .filter((e: any) => e.style?.text && !e.ignore)
      .map((e: any) => { const r = e.getBoundingRect().clone(); r.applyTransform(e.getComputedTransform() || undefined); return { t: e.style.text, x: r.x, y: r.y, w: r.width, h: r.height }; });
  });
  // phase 2 (D-121): the seed's expense rows are ignored while transactions are off, so the 8 category labels are not checked
  for (let i = 0; i < texts.length; i++) for (let j = i + 1; j < texts.length; j++) {
    const a = texts[i], b = texts[j];
    const overlap = a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
    expect(overlap, `${a.t} overlaps ${b.t}`).toBe(false);
  }

  // T-36.2
  await page.setViewportSize({ width: 800, height: 900 });
  await page.waitForTimeout(300);
  const [k, f, n, g] = [await box('.kpis'), await box('.card:has(#sankey)'), await box('.card:has(#nwchart)'), await box('.goalscard')];
  expect(k.y).toBeLessThan(f.y); expect(f.y).toBeLessThan(n.y); expect(n.y).toBeLessThan(g.y);
  expect(Math.abs(g.x - f.x)).toBeLessThanOrEqual(2);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});

test('T-37 six KPIs in two cards, side by side at 1440px and 800px; trend has three named lines and a legend', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-11');
  const labels = await page.locator('.kpis .kpi .label').allTextContents();
  expect(labels.map((l) => l.trim())).toEqual(['Net worth', 'Assets', 'Liabilities', 'Savings rate', 'Money in', 'Money out']);
  const rows = async () => new Set(await page.locator('.kpis .kpi').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)))).size;
  expect(await rows()).toBe(2); // two cards side by side: a lead row, then a row of two figures
  await page.setViewportSize({ width: 800, height: 900 });
  await page.waitForTimeout(300);
  expect(await rows()).toBe(2); // still side by side while each card has 300px
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.waitForFunction(() => (window as any).echarts?.getInstanceByDom(document.getElementById('nwchart')));
  const o = await page.evaluate(() => {
    const c = (window as any).echarts.getInstanceByDom(document.getElementById('nwchart'));
    const o = c.getOption();
    return { series: o.series.map((s: any) => ({ name: s.name, type: s.type, n: s.data.length, min: Math.min(...s.data) })),
      legend: o.legend[0].data ?? null, tip: o.tooltip[0].valueFormatter(3000000000), title: document.querySelector('.card:has(#nwchart) h3')!.textContent };
  });
  expect(o.series.map((s: any) => s.name)).toEqual(['Assets', 'Liabilities', 'Net worth']);
  expect(o.series.every((s: any) => s.type === 'line' && s.n === 12)).toBe(true);
  expect(o.series[1].min).toBeGreaterThanOrEqual(0); // liabilities plotted positive
  expect(o.tip).toBe('₹3,00,00,000');
  expect(o.title).toBe('Net worth trend (12 months)');
});

// T-92.4: the unlinked badge is quiet text, not a bordered tag.
test('T-92.4 the unlinked badge has no border and the muted colour', async ({ page }) => {
  await page.goto('/accounts');
  const badge = page.locator('.unl').first();
  await expect(badge).toHaveText('unlinked');
  await expect(badge).toHaveAttribute('title', 'typed by hand, not linked to the catalogue');
  const [border, colour, muted] = await Promise.all([
    badge.evaluate((e) => getComputedStyle(e).borderTopWidth),
    badge.evaluate((e) => getComputedStyle(e).color),
    page.locator('.nwline .muted').first().evaluate((e) => getComputedStyle(e).color),
  ]);
  expect(border).toBe('0px');
  expect(colour).toBe(muted);
});
