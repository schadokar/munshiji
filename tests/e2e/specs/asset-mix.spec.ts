import { test, expect } from '../fixtures';
import { archiveAccounts } from '../lib/cleanup';
import { expectDrawerOpen, htmxIdle, openDrawerBy, profileId, rupees } from '../lib/ui';

test.afterAll(async ({ baseURL }, info) => archiveAccounts(baseURL!, info.project.name));

// Dashboard Asset mix card: class -> rupees from the legend rows ("Equity · ₹1,30,000 · 28%").
const mix = async (page: any) => {
  const out: Record<string, number> = {};
  for (const d of await page.locator('[data-testid=asset-mix] details[data-class]').all()) {
    out[(await d.getAttribute('data-class'))!] = rupees((await d.locator('summary').innerText()).split('·').slice(1).join('·').trim());
  }
  return out;
};

test('T-98.7 the card and the chart render, a legend row and a donut click show the slice list', async ({ page }) => {
  await page.goto('/');
  const card = page.locator('[data-testid=asset-mix]');
  await expect(card.locator('#mixchart canvas')).toBeVisible();
  const first = card.locator('details[data-class]').first();
  await expect(first.locator('[data-testid=mix-acct]').first()).toBeHidden();
  await first.locator('summary').click();
  await expect(first.locator('[data-testid=mix-acct]').first()).toBeVisible();
  await first.locator('summary').click(); // a donut click on the first slice (it starts at 12 o'clock) opens it again
  const b = (await card.locator('#mixchart canvas').boundingBox())!;
  await page.mouse.click(b.x + b.width / 2 + 4, b.y + b.height / 2 - (0.77 * Math.min(b.width, b.height)) / 2);
  await expect(first.locator('[data-testid=mix-acct]').first()).toBeVisible();

  await page.goto('/reports?tab=summary');
  await expect(page.locator('#mixbars canvas')).toBeVisible();
  await expect(page.locator('[data-testid=asset-mix] .tip')).toHaveText("Uses today's class for every month.");
});

test('T-98.7 on a 360px phone nothing scrolls sideways and the legend is one column', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 });
  for (const path of ['/', '/reports?tab=summary']) {
    await page.goto(path);
    await expect(page.locator('[data-testid=asset-mix] canvas')).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), `${path} scrolls sideways`).toBe(true);
  }
  await page.goto('/');
  const xs = await page.locator('[data-testid=mix-row]').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().x)));
  expect(xs.length).toBeGreaterThan(1);
  expect(new Set(xs).size).toBe(1);
});

test('T-97.4 setting an NPS to Equity moves its value from Unclassified to Equity', async ({ page }, info) => {
  const name = `NPS ${info.project.name}`;
  const res = await page.request.post('/accounts', { form: { name, kind: 'nps', owner: profileId('Shubham'), currency: 'INR', current: '50,000', invested: '40,000' } });
  expect(res.ok()).toBe(true);
  await page.goto('/');
  const before = await mix(page);
  await expect(page.locator('[data-testid=asset-mix] details[data-class=unclassified]')).toContainText(name);

  // "Set class" opens the account's drawer from the Dashboard
  await page.locator('details[data-class=unclassified] summary').click();
  await openDrawerBy(page, page.locator('details[data-class=unclassified] [data-testid=mix-acct]').filter({ hasText: name }).locator('[data-testid=set-class]'));
  await expectDrawerOpen(page);
  await page.locator('#drawer select[name=asset_class]').selectOption('equity');
  await page.getByRole('button', { name: 'Save account' }).click();
  await htmxIdle(page);

  await page.goto('/');
  const after = await mix(page);
  expect((after.equity ?? 0) - (before.equity ?? 0)).toBe(50000);
  expect(before.unclassified - (after.unclassified ?? 0)).toBe(50000);
});
