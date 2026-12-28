import { test, request, expect } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';
import { ownerAuth } from './global-setup';
import { demoDir, demoFile, demoURL, readState, skip } from './urls';

// T-51.1: crawl the seeded app from the dashboard and save a static copy under build/docs/demo/ (D-105).
const decode = (s: string) => s.replace(/&#(\d+);/g, (_, n) => String.fromCharCode(+n)).replace(/&amp;/g, '&'); // html/template writes "+" as &#43;
const isRoot = (u: string) => u.startsWith('/') && !u.startsWith('//');
const ATTR = /\b(href|src|hx-get|hx-post|action)="(\/[^"]*)"/g;
const OPTION = /(<option\b[^>]*?\bvalue=")(\/[^"]*)"/g; // the phone pickers (<select data-nav>)
const CSS_URL = /url\((["']?)(\/[^)"']*)\1\)/g;

function save(file: string, body: string | Buffer) {
  const to = path.join(demoDir, file);
  fs.mkdirSync(path.dirname(to), { recursive: true });
  fs.writeFileSync(to, body);
}

// Every drawer is an hx-get on a button or row, so following href and hx-get finds pages and drawers alike.
function links(html: string): string[] {
  return [...html.matchAll(/\b(?:href|hx-get)="(\/[^"]*)"/g)].map((m) => decode(m[1]).split('#')[0]).filter((u) => isRoot(u) && !skip.test(u));
}

// the app's own demo-mode banner: demo.js says it better for a static copy
const BANNER = /<div class="demo-banner"[^>]*>[^<]*<\/div>\n?/;

const rewriteCSS = (s: string) => s.replace(CSS_URL, (_, q, u) => `url(${q}${demoURL(u)}${q})`);

// saved: the pages the crawl reached. A link to any other page (the dashboard's endless Previous) goes nowhere.
function rewriteHTML(html: string, saved: Set<string>): string {
  return rewriteCSS(html.replace(BANNER, '').replace(OPTION, (_, head, u) => `${head}${demoURL(decode(u))}"`).replace(ATTR, (_, attr, u) => {
    u = decode(u);
    if (!isRoot(u)) return _;
    if ((attr === 'href' || attr === 'hx-get') && !skip.test(u) && !u.startsWith('/static/') && !saved.has(u.split('#')[0])) return `${attr}="#"`;
    return `${attr}="${attr === 'hx-post' || attr === 'action' ? '/demo' + u : demoURL(u)}"`;
  })).replace('</head>', '<link rel="stylesheet" href="/demo/demo.css">\n<script src="/demo/demo.js" defer></script>\n</head>');
}

test('export the demo', async () => {
  const ctx = await request.newContext({ baseURL: readState().baseURL, storageState: ownerAuth });
  fs.rmSync(demoDir, { recursive: true, force: true });
  const seen = new Set<string>(['/']);
  const queue = ['/'];
  const pages = new Map<string, string>();
  const assets = new Set<string>();
  let months = 0; // the dashboard's Previous link never ends; the demo has six months of data
  while (queue.length) {
    const url = queue.shift()!;
    const res = await ctx.get(url);
    expect(res.status(), url).toBe(200);
    const html = await res.text();
    for (const m of html.matchAll(/\b(?:href|src)="(\/static\/[^"#]*)/g)) assets.add(m[1]);
    for (const u of links(html)) {
      if (u.startsWith('/static/')) assets.add(u.split('?')[0]);
      else if (!seen.has(u) && !(u.startsWith('/?month=') && ++months > 6)) { seen.add(u); queue.push(u); }
    }
    pages.set(url, html);
  }
  for (const [url, html] of pages) save(demoFile(url), rewriteHTML(html, seen));
  for (const a of assets) {
    const res = await ctx.get(a);
    expect(res.status(), a).toBe(200);
    if (a.endsWith('.css')) {
      const css = await res.text();
      for (const m of css.matchAll(CSS_URL)) assets.add(m[2]); // fonts; the loop reaches them next
      save(demoFile(a), rewriteCSS(css));
    } else save(demoFile(a), await res.body());
  }
  fs.copyFileSync(path.join(__dirname, 'demo.js'), path.join(demoDir, 'demo.js'));
  fs.copyFileSync(path.join(__dirname, 'demo.css'), path.join(demoDir, 'demo.css'));
  // T-99.11: the phone loan picker (<select data-nav>) leads to saved pages; hidden inputs keep their plain paths
  let options = 0;
  for (const url of pages.keys()) {
    const out = fs.readFileSync(path.join(demoDir, demoFile(url)), 'utf8');
    expect(out, `hidden inputs in ${url}`).not.toMatch(/name="next" value="\/demo/);
    for (const m of out.matchAll(/<option\b[^>]*\bvalue="(\/[^"]*)"/g)) {
      options++;
      expect(m[1], `option in ${url}`).toMatch(/^\/demo\//);
      const file = decode(m[1]).replace(/^\/demo\//, '');
      expect(fs.existsSync(path.join(demoDir, file.endsWith('/') ? file + 'index.html' : file)), `${m[1]} in ${url}`).toBe(true);
    }
  }
  expect(options, 'the Loans pages have a picker').toBeGreaterThan(0);
  console.log(`exported ${seen.size} pages and ${assets.size} assets to ${demoDir}`);
});
