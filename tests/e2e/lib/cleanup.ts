import { APIRequestContext, request } from '@playwright/test';
import { ownerAuth, readState } from './state';

// Specs share one household. Anything a spec adds to it (accounts) is archived at the end, so the
// next spec and the screenshot baselines see the household the seed built.
export async function archiveAccounts(baseURL: string, suffix: string) {
  const ctx = await request.newContext({ baseURL, storageState: ownerAuth });
  const html = await (await ctx.get('/accounts')).text();
  for (const m of html.matchAll(/data-testid="acct-row" data-id="([^"]+)"[\s\S]*?<b>([^<]+)<\/b>/g)) {
    if (m[2].endsWith(suffix)) await ctx.post(`/accounts/${m[1]}/archive`);
  }
  await dropMonthSnapshots(ctx, Object.values(readState().profiles));
  await ctx.dispose();
}

// Saving an account value (D-134) opens a snapshot for the current month. The seed history ends in an earlier
// month, so deleting this month's snapshot restores the seeded household. Both local today and tomorrow
// (checkinDate) are tried, so a month boundary or a UTC/local gap cannot hide it.
export async function dropMonthSnapshots(ctx: APIRequestContext, profileIds: string[]) {
  const day = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  const dates = [day(new Date()), day(new Date(Date.now() + 864e5))];
  for (const id of profileIds) {
    for (const date of dates) {
      const page = await (await ctx.get(`/checkins/new?profile=${id}&date=${date}`)).text(); // 409 carries the page
      const m = page.match(/data-testid="exists"[^>]*>.*?href="\/checkins\/([^"]+)"/);
      if (m) await ctx.post(`/checkins/${m[1]}/delete`);
    }
  }
}
