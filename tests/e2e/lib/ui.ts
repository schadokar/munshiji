import { Locator, Page, expect } from '@playwright/test';
import { readState } from './state';

// "₹25,96,200", "−₹5,000" or "▲ ₹1,46,141" as a number of rupees.
export function rupees(text: string): number {
  const amount = text.split('·')[0]; // "₹1,18,600 · 100%": the amount, not the percentage
  const neg = /[−-]/.test(amount);
  const n = parseInt(amount.replace(/[^0-9]/g, ''), 10);
  return neg ? -n : n;
}

// The day after today (UTC): accounts the specs create and archive today are already archived by then,
// so the check-in form does not ask for their balances (a fixed date went stale when the clock reached it).
export const checkinDate = () => new Date(Date.now() + 864e5).toISOString().slice(0, 10);

export const profileId = (name: string) => readState().profiles[name];

export const live = (page: Page, id: string) => page.locator(`[data-testid="live-${id}"]`);

// the drawer is open when <body> carries .open (it slides in by transform, so it is never "hidden")
export async function expectDrawerOpen(page: Page) {
  await expect(page.locator('body')).toHaveClass(/\bopen\b/);
}
export async function expectDrawerClosed(page: Page) {
  await expect(page.locator('body')).not.toHaveClass(/\bopen\b/);
}

export async function openMenu(page: Page, testid: string) {
  await page.locator(`[data-testid="${testid}"]`).click();
}

// htmx works in steps (request, swap, settle). A person never types within 20 ms of a swap, so tests
// wait until nothing is in flight before they touch what was just swapped in.
export async function htmxIdle(page: Page) {
  await page.waitForFunction(() => !document.querySelector('.htmx-request, .htmx-swapping, .htmx-settling'));
}

// A page that has just loaded may not have wired htmx to its rows yet. Click again until the drawer opens,
// as a person would.
export async function openDrawerBy(page: Page, target: Locator) {
  await expect(async () => {
    await target.click();
    await expect(page.locator('body')).toHaveClass(/\bopen\b/, { timeout: 1000 });
  }).toPass({ timeout: 10_000 });
  await htmxIdle(page);
}

// Visible text under 12px on the current page (T-92.24): "<tag.class> 11px text".
export function smallText(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const out: string[] = [];
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      const el = n.parentElement!;
      if (!n.textContent!.trim() || el.closest('script,style,noscript,template,select,[hidden]')) continue;
      const cs = getComputedStyle(el);
      if (cs.visibility === 'hidden' || el.getClientRects().length === 0 || parseFloat(cs.fontSize) >= 12) continue;
      out.push(`<${el.tagName.toLowerCase()}.${el.className}> ${cs.fontSize} ${n.textContent!.trim().slice(0, 30)}`);
    }
    return out.slice(0, 5);
  });
}
