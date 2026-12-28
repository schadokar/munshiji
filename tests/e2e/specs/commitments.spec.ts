import { test, expect } from '../fixtures';
import { htmxIdle, openDrawerBy, profileId } from '../lib/ui';

// T-59.7: the commitments made here are deleted at the end so later specs see the seeded household.
test('T-59.7 Commitments KPIs: a monthly SIP and a yearly bill give the outflow', async ({ page }) => {
  await page.goto('/commitments');
  await expect(page.locator('.kpis')).toHaveCount(0);
  const add = async (name: string, amount: string, type?: string) => {
    await openDrawerBy(page, page.locator('#new')); // the page after a save may not have wired htmx yet
    await page.locator('#drawer input[name=name]').fill(name);
    await page.locator('#drawer input[name=amount]').fill(amount);
    if (!type) await page.locator('#drawer select[name=account]').selectOption({ index: 1 }); // a SIP needs an investment account
    if (type) {
      await page.locator('#drawer select[name=type]').selectOption(type);
      await htmxIdle(page);
      await page.locator('#drawer input[name=name]').fill(name);
      await page.locator('#drawer select[name=frequency]').selectOption('yearly');
      await htmxIdle(page);
      await page.locator('#drawer select[name=due_month]').selectOption('6');
    }
    await page.locator('#drawer button[type=submit]', { hasText: 'Save' }).click();
    await expect(page.locator('[data-testid="commitment-row"]', { hasText: name })).toHaveCount(1);
  };
  try {
    await add('SIP e2e', '8,000');
    await add('Insurance e2e', '12,000', 'bills');
    await expect(page.locator('[data-testid="kpi-commit-monthly"]')).toHaveText(/^₹9,000/);
    await expect(page.locator('[data-testid="kpi-commit-yearly"]')).toHaveText('₹1,08,000 a year');
    await expect(page.locator('[data-testid="kpi-commit-sip"]')).toHaveAttribute('data-paise', '800000');
    await expect(page.locator('[data-testid="kpi-commit-bills"]')).toHaveAttribute('data-paise', '100000');
  } finally {
    const html = await (await page.request.get('/commitments')).text();
    for (const m of html.matchAll(/data-testid="commitment-row" data-id="([^"]+)"[^]*?<b>([^<]+)<\/b>/g)) {
      if (m[2].endsWith(' e2e')) await page.request.post(`/commitments/${m[1]}/delete`);
    }
  }
});

// T-92.8: Monthly outflow sits above the four type tiles. Made through the form and deleted again.
test('T-92.8 Monthly outflow spans the full width above the type tiles', async ({ page }) => {
  const r = await page.request.post('/commitments', { form: { owner: profileId('Shubham'), name: 'Layout e2e', type: 'bills', amount: '1,000', account: '', due_day: '5', payment: 'fixed', frequency: 'monthly', active: '1' } });
  expect(r.ok()).toBeTruthy();
  try {
    const boxes = async () => page.evaluate(() => {
      const k = [...document.querySelectorAll('.kpis .kpi')].map((e) => e.getBoundingClientRect());
      return { n: k.length, head: k[0], rest: k.slice(1), grid: document.querySelector('.kpis')!.getBoundingClientRect() };
    });
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/commitments');
    let b = await boxes();
    expect(b.n).toBe(5);
    expect(b.head.width).toBeGreaterThan(b.grid.width - 2);
    expect(new Set(b.rest.map((x) => Math.round(x.top))).size).toBe(1); // one row of four
    expect(b.rest[0].top).toBeGreaterThan(b.head.bottom - 1);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/commitments');
    b = await boxes();
    expect(b.head.width).toBeGreaterThan(b.grid.width - 2);
    expect(new Set(b.rest.map((x) => Math.round(x.top))).size).toBe(2); // 2 x 2
    expect(new Set(b.rest.map((x) => Math.round(x.left))).size).toBe(2);
    expect(b.rest[0].top).toBeGreaterThan(b.head.bottom - 1);
  } finally {
    const html = await (await page.request.get('/commitments')).text();
    for (const m of html.matchAll(/data-testid="commitment-row" data-id="([^"]+)"[^]*?<b>(?:<i[^>]*><\/i>)?([^<]+)<\/b>/g)) {
      if (m[2].endsWith(' e2e')) await page.request.post(`/commitments/${m[1]}/delete`);
    }
  }
});
