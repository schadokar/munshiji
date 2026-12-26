import { test, expect } from '../fixtures';
import { archiveAccounts } from '../lib/cleanup';
import { expectDrawerClosed, expectDrawerOpen, htmxIdle } from '../lib/ui';

// Full-screen drawers on a phone (D-128): runs only in the mobile-* projects, 390x844.
test.afterAll(async ({ baseURL }, info) => archiveAccounts(baseURL!, info.project.name));
test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });

// Load the drawer the way a tap would: the same GET into #drawer-body.
async function openAt(page: any, url: string) {
  await page.waitForFunction(() => (window as any).htmx);
  await page.evaluate((u: string) => (window as any).htmx.ajax('GET', u, '#drawer-body'), url);
  await expectDrawerOpen(page);
  await htmxIdle(page);
  await page.waitForFunction(() => document.getElementById('drawer')!.getBoundingClientRect().x === 0); // slide-in done
}
const attr = (page: any, sel: string) => page.locator(sel).first().getAttribute('hx-get');

async function expectFullScreenWithSave(page: any) {
  const d = (await page.locator('#drawer').boundingBox())!;
  expect([d.x, d.y, d.width, d.height]).toEqual([0, 0, 390, 844]);
  expect(await page.evaluate(() => getComputedStyle(document.getElementById('drawer')!).borderLeftWidth)).toBe('0px');
  const save = page.locator('#drawer button[type=submit]:not(.linkbtn)').first();
  const inView = async () => { const b = (await save.boundingBox())!; return b.y >= 0 && b.y + b.height <= 844 && b.x >= 0 && b.x + b.width <= 390; };
  expect(await inView(), 'Save is visible without scrolling').toBe(true);
  const last = page.locator('#drawer form.dbody input:not([type=hidden]):not([type=checkbox]):visible').last();
  if (await last.count()) {
    await last.focus();
    await page.keyboard.type('1');
    expect(await inView(), 'Save stays visible after typing in the last field').toBe(true);
  }
  expect(await page.evaluate(() => document.getElementById('drawer')!.scrollWidth <= 390)).toBe(true);
  const x = (await page.locator('#drawer .dhead .x').boundingBox())!;
  const h = (await page.locator('#drawer .dhead h2').boundingBox())!;
  expect(x.x, '× sits left of the title').toBeLessThan(h.x);
}

const drawers: [string, string, (p: any) => Promise<string>][] = [
  ['add account', '/accounts', async () => '/accounts/drawer'],
  ['add loan account', '/accounts', async () => '/accounts/drawer?kind=home_loan'],
  ['edit account', '/accounts', async (p) => (await attr(p, '[data-testid=acct-row]'))!],
  ['goal', '/goals', async () => '/goals/drawer'],
  ['commitment', '/commitments', async () => '/commitments/drawer'],
  ['settings profile', '/settings/profiles', async () => '/settings/drawer?kind=profile'],
  ['settings tag', '/settings/tags', async () => '/settings/drawer?kind=tag'],
  ['settings category', '/settings/categories', async () => '/settings/drawer?kind=category'],
  ['settings login', '/settings/logins', async () => '/settings/drawer?kind=login'],
  ['settings reset', '/settings/logins', async (p) => (await attr(p, '[data-testid=reset]'))!],
  ['loan rate', '/loans', async (p) => (await attr(p, '#cr'))!],
];

for (const [name, path, url] of drawers) {
  test(`T-71.1 ${name} fills the screen and keeps Save visible`, async ({ page }) => {
    await page.goto(path);
    await openAt(page, await url(page));
    await expectFullScreenWithSave(page);
  });
}

test('T-71.1 edit goal and edit commitment fill the screen and keep Save visible', async ({ page }, info) => {
  const goal = `Goal ${info.project.name}`, com = `Bill ${info.project.name}`;
  await page.goto('/goals');
  await page.waitForFunction(() => (window as any).htmx);
  await openAt(page, '/goals/drawer');
  await page.locator('#drawer input[name=name]').fill(goal);
  await page.locator('#drawer input[name=target]').fill('1,00,000');
  await page.locator('#save').click();
  await expect(page.locator('[data-testid=goal-card]', { hasText: goal })).toBeVisible();
  await openAt(page, (await attr(page, `[data-testid=goal-card]:has-text("${goal}") [data-testid=goal-edit]`))!);
  await expectFullScreenWithSave(page);

  await page.goto('/commitments');
  await page.waitForFunction(() => (window as any).htmx);
  await openAt(page, '/commitments/drawer');
  await page.locator('#drawer select[name=type]').selectOption('bills');
  await htmxIdle(page);
  await page.locator('#drawer input[name=name]').fill(com);
  await page.locator('#drawer input[name=amount]').fill('1,200');
  await page.locator('#drawer select[name=frequency]').selectOption('yearly');
  await htmxIdle(page);
  await page.locator('#drawer select[name=due_month]').selectOption('6');
  await page.locator('#drawer .actions button[type=submit]').click();
  const row = page.locator('[data-testid=commitment-row]', { hasText: com });
  await expect(row).toBeVisible();
  await openAt(page, (await row.getAttribute('hx-get'))!);
  await expectFullScreenWithSave(page);
  await page.locator('#drawer [form=cdelete]').click(); // leave the household as the seed built it
  await expect(row).toHaveCount(0);
  await page.goto('/goals');
  await openAt(page, (await attr(page, `[data-testid=goal-card]:has-text("${goal}") [data-testid=goal-edit]`))!);
  await page.locator('#drawer [form=archiveform]').click();
  await expect(page.locator('[data-testid=goal-card]', { hasText: goal })).toHaveCount(0);
});

test('T-71.1 edit account with Additional details stays usable', async ({ page }, info) => {
  const name = `Coin gold ${info.project.name}`;
  await page.goto('/accounts');
  await page.waitForFunction(() => (window as any).htmx);
  await page.evaluate(() => (window as any).htmx.ajax('GET', '/accounts/drawer?kind=gold', '#drawer-body'));
  await expectDrawerOpen(page);
  await htmxIdle(page);
  await page.locator('#drawer input[name=name]').fill(name);
  await page.locator('#drawer input[name=invested]').fill('4,000');
  await page.locator('#drawer input[name=current]').fill('5,000');
  await page.locator('#drawer button[type=submit]:not(.linkbtn)').first().click();
  const row = page.locator('[data-testid="acct-row"]', { hasText: name });
  await expect(row).toBeVisible();
  await openAt(page, (await row.getAttribute('hx-get'))!);
  await expectFullScreenWithSave(page);
  await page.locator('#drawer [data-testid=extra] summary').click();
  const add = page.locator('#drawer [data-testid=entry-form]');
  await add.scrollIntoViewIfNeeded();
  for (const n of ['date', 'amount', 'qty', 'price']) {
    const b = (await add.locator(`input[name=${n}]`).boundingBox())!;
    expect(b.width, n).toBeGreaterThan(40);
    expect(b.x + b.width, n).toBeLessThanOrEqual(390);
  }
  expect(await page.evaluate(() => document.getElementById('drawer')!.scrollWidth <= 390)).toBe(true);
});

test('T-71.2 × closes the drawer and the page keeps its scroll position', async ({ page }) => {
  await page.goto('/commitments');
  await page.evaluate(() => { document.querySelector<HTMLElement>('.content')!.style.minHeight = '3000px'; scrollTo(0, 400); });
  await openAt(page, '/commitments/drawer');
  await page.locator('#drawer .dhead .x').click();
  await expectDrawerClosed(page);
  expect(await page.evaluate(() => scrollY)).toBe(400);
});
