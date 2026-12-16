import * as fs from 'fs';
import * as path from 'path';
import { repoRoot } from '../lib/server';

export const demoDir = path.join(repoRoot, 'build', 'docs', 'demo');
export const mediaDir = path.join(repoRoot, 'build', 'docs', 'media');

// Pages the demo cannot serve: sign-out, the scope switch (sets a cookie), backup download and CSV export, and the
// check-in row adders (they need the form's profile and date).
export const skip = /^\/(logout|scope|settings\/backup\/|checkins\/rows\/)/;

// The static host ignores query strings, so each one becomes part of the file name:
// "/reports?tab=timeline" -> "/demo/reports/index~tab=timeline.html"; "/accounts" -> "/demo/accounts/".
export function demoURL(url: string): string {
  const [rest, hash = ''] = url.split('#');
  const [p, q] = rest.split('?');
  const h = hash && '#' + hash;
  if (p.startsWith('/static/') || skip.test(p)) return '/demo' + url;
  const dir = '/demo' + (p === '/' ? '/' : p.replace(/\/?$/, '/'));
  return q ? `${dir}index~${q.replace(/&/g, '_').replace(/[^\w=.,_-]/g, '-')}.html${h}` : dir + h;
}

// The file a /demo URL is saved as, relative to demoDir.
export function demoFile(url: string): string {
  const u = demoURL(url).split('#')[0].replace(/^\/demo\//, '');
  return u.endsWith('/') || u === '' ? u + 'index.html' : u;
}

// The seeded server global-setup.ts started.
export const readState = (): { baseURL: string } =>
  JSON.parse(fs.readFileSync(path.join(__dirname, '.state', 'state.json'), 'utf8'));
