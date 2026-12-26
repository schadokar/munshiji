import { test, expect } from '../fixtures';
import { htmxIdle, live, profileId } from '../lib/ui';

// Check-in on a phone (D-128): runs only in the mobile-* projects.
test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });

const url = () => `/checkins/new?profile=${profileId('Shubham')}`;
const height = (page: any) => page.evaluate(() => document.documentElement.scrollHeight);

test('T-74.1 tab bar hidden; name on its own line; inputs 130px, right-aligned, decimal keypad', async ({ page }) => {
  await page.goto(url());
  await expect(page.locator('.tabbar')).toBeHidden();
  const rows = page.locator('#s1 .row');
  expect(await rows.count()).toBeGreaterThan(1);
  for (const r of await rows.all()) {
    const name = (await r.locator('.name').boundingBox())!, amt = (await r.locator('input[name^="acc."]').boundingBox())!, row = (await r.boundingBox())!;
    expect(name.width).toBeGreaterThan(row.width - 2);
    expect(amt.y).toBeGreaterThanOrEqual(name.y + name.height - 1);
    expect(amt.width).toBeCloseTo(130, 0);
    expect(amt.x + amt.width).toBeCloseTo(row.x + row.width, 0);
  }
  for (const i of await page.locator('input.amt').all()) expect(await i.getAttribute('inputmode')).toMatch(/^(decimal|numeric)$/);
  // a brokerage's holdings stay indented under it
  const child = page.locator('#s1 .row.child .name').first();
  if (await child.count()) expect(await child.evaluate((e) => parseFloat(getComputedStyle(e).paddingLeft))).toBeGreaterThanOrEqual(20);
});

test('T-74.2 live net worth and Save stay pinned; typing updates it; Save submits the form', async ({ page }) => {
  await page.goto(`/accounts?tab=history`);
  await page.locator('[data-testid="ci-row"]', { hasText: 'Priya' }).filter({ hasText: '28 Nov' }).locator('a[data-testid="edit"]').click();
  await htmxIdle(page);
  const bar = page.locator('.livebar'), save = page.locator('button[type=submit]', { hasText: 'Save snapshot' });
  const inView = async (l: any) => { const b = (await l.boundingBox())!; return b.y >= 0 && b.y + b.height <= page.viewportSize()!.height + 1; };
  await page.evaluate(() => scrollTo(0, 600));
  await expect(bar).toBeVisible();
  expect(await inView(bar)).toBe(true);
  expect(await inView(save)).toBe(true);
  const before = await bar.locator('[data-testid=bar-networth]').innerText();
  const first = page.locator('input[name^="acc."]').first();
  await first.scrollIntoViewIfNeeded();
  await first.fill('99,99,900');
  await htmxIdle(page);
  await expect(bar.locator('[data-testid=bar-networth]')).not.toHaveText(before);
  await expect(bar.locator('[data-testid=bar-networth]')).toHaveText(await live(page, 'networth').innerText());
  let posted = '';
  await page.route('**/checkins', async (r) => { posted = r.request().postData() ?? ''; await r.fulfill({ status: 200, body: 'ok' }); });
  await save.click();
  await expect.poll(() => posted).toContain('acc.');
});

test('T-74.3 page height at 390 is under 3x the desktop height', async ({ page }) => {
  await page.goto(url());
  const phone = await height(page);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(url());
  const desk = await height(page);
  console.log('heights', phone, desk);
  expect(phone).toBeLessThan(3 * desk);
});

test('T-84.1 phone-only "‹ Cancel" above the title leaves without saving; hidden at 1440px', async ({ page }) => {
  await page.goto(url());
  const back = page.locator('.cicol .setback');
  await expect(back).toBeVisible();
  await back.click();
  await expect(page).toHaveURL(/\/accounts$/);
  await page.goto(url());
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(back).toBeHidden();
  await expect(page.locator('.actions').getByText('Cancel')).toBeVisible();
});
