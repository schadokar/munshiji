import { request } from '@playwright/test';
import { ownerAuth } from './state';

// Specs share one household. Anything a spec adds to it (accounts) is archived at the end, so the
// next spec and the screenshot baselines see the household the seed built.
export async function archiveAccounts(baseURL: string, suffix: string) {
  const ctx = await request.newContext({ baseURL, storageState: ownerAuth });
  const html = await (await ctx.get('/accounts')).text();
  for (const m of html.matchAll(/data-testid="acct-row" data-id="([^"]+)"[\s\S]*?<b>([^<]+)<\/b>/g)) {
    if (m[2].endsWith(suffix)) await ctx.post(`/accounts/${m[1]}/archive`);
  }
  await ctx.dispose();
}
