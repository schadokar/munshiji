import { test, expect } from '../fixtures';
import { checkinDate, htmxIdle, live, profileId, rupees } from '../lib/ui';

// a date no seeded check-in uses, so the form opens as a new check-in prefilled from the last one
const form = () => `/checkins/new?profile=${profileId('Shubham')}&date=${checkinDate()}`;

test('C-06 changing a balance updates the Live panel after ~300 ms', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const before = {
    assets: rupees(await live(page, 'assets').innerText()),
    networth: rupees(await live(page, 'networth').innerText()),
    spent: rupees(await live(page, 'spent').innerText()),
    untracked: rupees(await live(page, 'untracked').innerText()),
  };
  const hdfc = page.getByLabel('HDFC Savings', { exact: true });
  const current = rupees(await hdfc.inputValue());
  await hdfc.fill(String(current + 10000));

  await expect.poll(async () => rupees(await live(page, 'assets').innerText())).toBe(before.assets + 10000);
  expect(rupees(await live(page, 'networth').innerText())).toBe(before.networth + 10000);
  expect(rupees(await live(page, 'spent').innerText())).toBe(before.spent - 10000);
  expect(rupees(await live(page, 'untracked').innerText())).toBe(before.untracked - 10000);
});

test('C-06 section totals in the headers follow the panel', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const before = rupees(await page.locator('#sumA').innerText());
  await page.getByLabel('HDFC Savings', { exact: true }).fill('5,00,000');
  await expect.poll(async () => rupees(await page.locator('#sumA').innerText())).not.toBe(before);
});

test('C-14 "1,84,200", "184200" and "1 84 200" all read as 184200 and reformat on blur', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const field = page.getByLabel('HDFC Savings', { exact: true });
  await field.fill('184200');
  await field.blur();
  await expect.poll(async () => rupees(await live(page, 'assets').innerText())).toBeGreaterThan(0);
  await htmxIdle(page);
  const assets = rupees(await live(page, 'assets').innerText());
  for (const typed of ['1,84,200', '184200', '1 84 200']) {
    await field.fill(typed);
    await field.blur();
    await expect(field).toHaveValue('1,84,200');
    await htmxIdle(page);
    expect(rupees(await live(page, 'assets').innerText())).toBe(assets);
  }
});

test('C-24 sections collapse and expand; their totals stay visible', async ({ page }) => {
  await page.goto(form());
  const s1 = page.locator('#s1');
  await s1.locator('> header').click();
  await expect(s1).toHaveClass(/closed/);
  await expect(s1.locator('.body')).toBeHidden();
  await expect(page.locator('#sumA')).toBeVisible();
  await page.locator('#s3 > header').click();
  await page.locator('#expandAll').click();
  await expect(page.locator('.sec.closed')).toHaveCount(0);
  await expect(s1.locator('.body')).toBeVisible();
});

test.describe('C-25 leaving the form with unsaved changes', () => {
  const leave = async (page: any) => page.locator('a[href="/accounts"]').first().click({ timeout: 2000 }).catch(() => {});

  test('asks first; staying keeps what was typed', async ({ page }) => {
    await page.goto(form());
    await htmxIdle(page);
    await page.getByLabel('HDFC Savings', { exact: true }).fill('9,99,999');
    const seen: string[] = [];
    page.on('dialog', async (d) => { seen.push(d.type()); await d.dismiss(); });
    await leave(page);
    expect(seen).toEqual(['beforeunload']);
    await expect(page).toHaveURL(/\/checkins\/new/);
    await expect(page.getByLabel('HDFC Savings', { exact: true })).toHaveValue('9,99,999');
  });

  test('leaving anyway goes on to the other page', async ({ page }) => {
    await page.goto(form());
    await htmxIdle(page);
    await page.getByLabel('HDFC Savings', { exact: true }).fill('9,99,999');
    page.on('dialog', (d) => d.accept());
    await page.locator('a[href="/accounts"]').first().click();
    await expect(page).toHaveURL(/\/accounts$/);
  });

  test('an untouched form does not ask', async ({ page }) => {
    await page.goto(form());
    await htmxIdle(page);
    page.on('dialog', () => { throw new Error('asked about an untouched form'); });
    await page.locator('a[href="/accounts"]').first().click();
    await expect(page).toHaveURL(/\/accounts$/);
  });

  test('adding a row counts as a change', async ({ page }) => {
    await page.goto(form());
    await htmxIdle(page);
    const rows = await page.locator('#inc-rows .row').count();
    await page.locator('#addi').click();
    await expect(page.locator('#inc-rows .row')).toHaveCount(rows + 1);
    const seen: string[] = [];
    page.on('dialog', async (d) => { seen.push(d.type()); await d.dismiss(); });
    await leave(page);
    expect(seen).toEqual(['beforeunload']);
  });

  test('saving is not leaving: no question, and the check-in is saved', async ({ page }) => {
    await page.goto('/checkins');
    await page.locator('[data-testid="ci-row"]', { hasText: 'Priya' }).filter({ hasText: '28 Nov' }).locator('a[data-testid="edit"]').click();
    await htmxIdle(page);
    const balance = page.locator('input[name^="acc."]').first();
    await balance.fill(await balance.inputValue()); // an edit with the same figure
    page.on('dialog', () => { throw new Error('asked while saving'); });
    await page.locator('button[type=submit]', { hasText: 'Save check-in' }).click();
    await expect(page).toHaveURL(/\/accounts\?saved=1/);
  });
});

// phase 2 (D-121): the check-in has no Expenses or Withdrawals while transactions are off
test.skip('C-12 a withdrawal row with accounts in the same currency needs one amount', async ({ page }) => {
  await page.goto(form());
  await page.locator('[data-tab="wd"]').click();
  await htmxIdle(page);
  await page.locator('#addw').click();
  const row = page.locator('#wd-rows .xrow').first();
  await expect(row).toBeVisible();
  await htmxIdle(page);
  await expect(row.locator('input[aria-label="Amount received"]')).toBeHidden();
});

// phase 2 (D-121)
test.skip('adding and removing an expense row updates the panel', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const tracked = rupees(await live(page, 'tracked').innerText());
  await page.locator('#addx').click();
  const row = page.locator('#exp-rows .xrow').first();
  await expect(row).toBeVisible();
  await htmxIdle(page);
  await row.locator('input[aria-label="Expense amount"]').fill('5000');
  await expect.poll(async () => rupees(await live(page, 'tracked').innerText())).toBe(tracked + 5000);
  await row.locator('[data-testid="remove-row"]').click();
  await expect(page.locator('#exp-rows .xrow')).toHaveCount(0);
  await expect.poll(async () => rupees(await live(page, 'tracked').innerText())).toBe(tracked);
});

test('T-40.4 account kind icons render at 14px and inherit the label colour', async ({ page }) => {
  await page.goto(form());
  const tag = page.locator('.row .name span.tag').first();
  const ic = tag.locator('svg.ic');
  const box = await ic.boundingBox();
  expect([box!.width, box!.height]).toEqual([14, 14]);
  const [stroke, text] = await ic.evaluate((el) => [getComputedStyle(el).color, getComputedStyle(el.parentElement!).color]);
  expect(stroke).toBe(text);
  await expect(ic.locator('use')).toHaveAttribute('href', /^\/static\/icons\.svg#i-/);
});

test('T-44.5 the Contributions (i) shows on hover, pins on click without collapsing, closes on Esc or outside click; Spent still works after a swap', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const sec = page.locator('#s4');
  const icon = sec.getByRole('button', { name: 'About Contributions' });
  const tip = sec.getByRole('tooltip');
  const closed = await sec.evaluate((s) => s.classList.contains('closed'));
  await icon.hover();
  await expect(tip).toBeVisible();
  await icon.click();
  await expect(icon).toHaveAttribute('aria-expanded', 'true');
  expect(await sec.evaluate((s) => s.classList.contains('closed'))).toBe(closed);
  await page.mouse.move(0, 0);
  await expect(tip).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(tip).toBeHidden();
  await icon.click();
  await page.locator('h1, .head').first().click();
  await expect(icon).toHaveAttribute('aria-expanded', 'false');

  await page.getByLabel('HDFC Savings', { exact: true }).fill('5,00,000');
  await htmxIdle(page);
  const spent = page.getByRole('button', { name: 'About Spent' });
  await spent.click();
  await expect(page.getByRole('tooltip').filter({ hasText: 'untracked = spent' })).toBeVisible();
});

test('T-46.7 "+ add entry" adds an amount + date row; the account subtotal and the Live panel follow what is typed', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  await page.locator('#s4 > header').click(); // the section opens collapsed
  const fund = page.locator('#s4 .row.con').filter({ hasNotText: 'EMI ·' }).first();
  const dates = fund.locator('input[data-pick="date"]');
  const entries = await dates.count();
  const sub = rupees(await fund.locator('[data-sub]').innerText());
  const invested = rupees(await live(page, 'invested').innerText());

  await fund.getByRole('button', { name: '+ add entry' }).click();
  await expect(dates).toHaveCount(entries + 1);
  await expect(dates.last()).toHaveValue(checkinDate());
  await htmxIdle(page); // the new row is wired to the preview once htmx has settled
  await fund.getByLabel(/^Amount, /).last().fill('20,000');

  await expect(fund.locator('[data-sub]')).toHaveText(`₹${(sub + 20000).toLocaleString('en-IN')}`);
  await expect.poll(async () => rupees(await live(page, 'invested').innerText())).toBe(invested + 20000);
});

test.describe('narrow', () => {
  test.use({ viewport: { width: 390, height: 800 } });
  test('T-44.6 an opened tooltip stays inside the viewport without widening the page', async ({ page }) => {
    await page.goto(form());
    await htmxIdle(page);
    const width = () => page.evaluate(() => document.documentElement.scrollWidth);
    const before = await width();
    await page.locator('#s4').getByRole('button', { name: 'About Contributions' }).click();
    const box = await page.locator('#s4').getByRole('tooltip').boundingBox();
    expect(box!.x).toBeGreaterThanOrEqual(0);
    expect(box!.x + box!.width).toBeLessThanOrEqual(390);
    expect(await width()).toBe(before); // the page's own width at 390px is not this step's concern
  });
});

test('T-47.5 "Add SIPs" fills Invested and the SIP entry, off restores the last values, on brings them back; nothing is stored', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const invested = page.getByLabel('Invested in Axis Bluechip Fund');
  const accId = (await invested.getAttribute('name'))!.split('.')[1];
  const owner = profileId('Shubham');
  const res = await page.request.post('/commitments', { form: { owner, name: 'Axis SIP', type: 'sip', amount: '5,000', account: accId, due_day: '5', payment: 'fixed', frequency: 'monthly', active: '1' } });
  expect(res.ok()).toBeTruthy();
  const rows = await (await page.request.get('/commitments')).text();
  const commitmentId = rows.match(/data-testid="commitment-row" data-id="([^"]+)"[^]*?Axis SIP/)![1];
  try {
    await page.goto(form());
    await htmxIdle(page);
    await page.locator('#s4 > header').click(); // the section opens collapsed
    const sw = page.getByLabel('Add SIPs');
    const fund = page.locator(`[data-testid="con-${accId}"]`);
    const entry = fund.locator('.conentry[data-sip]');
    const sum = async () => rupees(await page.locator('#sumC').innerText());
    await expect(sw).toBeChecked();
    await expect(invested).toHaveValue('4,55,000');
    await expect(entry.getByLabel(/^Amount, /)).toHaveValue('5,000');
    const withSip = await sum();
    const liveInvested = rupees(await live(page, 'invested').innerText());

    await sw.uncheck();
    await expect(invested).toHaveValue('4,50,000');
    await expect(entry).toBeHidden();
    await expect.poll(sum).toBe(withSip - 5000);
    await expect.poll(async () => rupees(await live(page, 'invested').innerText())).toBe(liveInvested - 5000);

    await sw.check();
    await expect(invested).toHaveValue('4,55,000');
    await expect(entry).toBeVisible();
    // a typed Invested is shifted by the SIP, not replaced
    await invested.fill('5,00,000');
    await sw.uncheck();
    await expect(invested).toHaveValue('4,95,000');
    await sw.check();
    await expect(invested).toHaveValue('5,00,000');
    await expect.poll(sum).toBe(withSip);
    await expect.poll(async () => rupees(await live(page, 'invested').innerText())).toBe(liveInvested);
  } finally {
    await page.request.post(`/commitments/${commitmentId}/delete`);
  }
});

test('T-47.6 editing a saved check-in shows stored values and no "Add SIPs" switch', async ({ page }) => {
  await page.goto('/checkins');
  await page.locator('[data-testid="edit"]').first().click();
  await expect(page.getByText('Editing the check-in')).toBeVisible();
  await expect(page.getByLabel('Add SIPs')).toHaveCount(0);
});
