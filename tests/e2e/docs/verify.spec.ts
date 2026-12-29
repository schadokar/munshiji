import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as http from 'http';
import * as path from 'path';
import { expectDrawerOpen } from '../lib/ui';
import { demoDir, skip } from './urls';

// T-51.2 to T-51.5 check what export.spec.ts wrote to build/docs/demo/.
function files(dir: string): string[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? files(path.join(dir, e.name)) : [path.join(dir, e.name)]));
}
const textFiles = () => files(demoDir).filter((f) => /\.(html|css)$/.test(f)); // read at test time: the export runs first
// every root URL in href, src, hx-get, hx-post, action and CSS url(); writes (hx-post, action) have no file to find
const rootURLs = (s: string, writes = true) =>
  [...s.matchAll(/\b(href|src|hx-get|hx-post|action)="(\/[^"]*)"|()url\((["']?)(\/[^)"']*)\4\)/g)]
    .filter((m) => writes || !/^(hx-post|action)$/.test(m[1] ?? ''))
    .map((m) => (m[2] ?? m[5]).replace(/&amp;/g, '&')).filter((u) => !u.startsWith('//'));

test('T-51.1 the export has a page for every sidebar link', () => {
  const dash = fs.readFileSync(path.join(demoDir, 'index.html'), 'utf8');
  const nav = (dash.match(/<nav class="nav">[\s\S]*?<\/nav>/) ?? [''])[0];
  const hrefs = [...nav.matchAll(/<a href="([^"]*)"/g)].map((m) => m[1]);
  expect(hrefs.length).toBeGreaterThan(7);
  for (const h of hrefs) expect(fs.existsSync(path.join(demoDir, h.replace(/^\/demo\//, ''), 'index.html')), 'link ' + h).toBe(true);
});

test('T-51.2 every root URL starts with /demo/', () => {
  for (const f of textFiles()) for (const u of rootURLs(fs.readFileSync(f, 'utf8'))) expect(u.startsWith('/demo/'), `${path.relative(demoDir, f)}: ${u}`).toBe(true);
});

test('T-51.3 every /demo URL resolves to a file', () => {
  for (const f of textFiles()) {
    for (const u of rootURLs(fs.readFileSync(f, 'utf8'), false)) {
      const p = u.split('#')[0].replace(/^\/demo/, '');
      if (skip.test(p)) continue;
      const file = path.join(demoDir, p.endsWith('/') ? p + 'index.html' : p);
      expect(fs.existsSync(file), `${path.relative(demoDir, f)}: ${u}`).toBe(true);
    }
  }
});

test('T-51.5 the export shows the demo.sql household and no real names', () => {
  const sql = fs.readFileSync(path.join(__dirname, '..', '..', '..', 'schemas', 'sqlite', 'demo.sql'), 'utf8');
  const names = [...sql.matchAll(/\('p-\d+-\w+', '(\w+)'/g)].map((m) => m[1]);
  expect(names.length).toBe(2);
  const dash = fs.readFileSync(path.join(demoDir, 'index.html'), 'utf8');
  for (const n of names) expect(dash).toContain(n);
  for (const f of files(demoDir)) {
    const body = fs.readFileSync(f, 'latin1');
    expect(body, f).not.toMatch(/Shubham|Priya/);
    expect(body, f).not.toContain('Demo: sample data'); // the app's banner is stripped
  }
});

test.describe('T-51.4 served as a plain static site under /demo/', () => {
  let server: http.Server;
  let base: string;
  const methods: string[] = [];
  test.beforeAll(async () => {
    server = http.createServer((req, res) => {
      const u = new URL(req.url!, 'http://x');
      methods.push(req.method!);
      if (req.method !== 'GET' || !u.pathname.startsWith('/demo/')) { res.writeHead(404).end(); return; }
      let file = path.join(demoDir, u.pathname.slice('/demo/'.length));
      if (fs.existsSync(file) && fs.statSync(file).isDirectory()) {
        if (!u.pathname.endsWith('/')) { res.writeHead(301, { Location: u.pathname + '/' }).end(); return; } // like GitHub Pages
        file = path.join(file, 'index.html');
      }
      if (!fs.existsSync(file)) { res.writeHead(404).end(); return; }
      const type = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml', '.woff2': 'font/woff2' }[path.extname(file)] ?? 'application/octet-stream';
      res.writeHead(200, { 'Content-Type': type }).end(fs.readFileSync(file));
    });
    await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
    base = `http://127.0.0.1:${(server.address() as any).port}`;
  });
  test.afterAll(() => server.close());

  test('the sidebar reaches every page', async ({ page }) => {
    await page.goto(base + '/demo/');
    const labels = await page.locator('.nav a').allInnerTexts();
    expect(labels.length).toBeGreaterThan(7);
    for (const label of labels) {
      await page.locator('.nav a', { hasText: label.trim() }).click();
      await expect(page.locator('main h1')).toBeVisible();
      await expect(page.locator('.nav a.on')).toContainText(label.trim());
    }
  });

  test('account and goal drawers open', async ({ page }) => {
    await page.goto(base + '/demo/accounts/');
    await page.locator('[data-testid=acct-row]').first().click();
    await expectDrawerOpen(page);
    await expect(page.locator('#drawer-body form').first()).toBeVisible();
    await page.goto(base + '/demo/goals/');
    await page.locator('[data-testid=goal-edit]').first().click();
    await expectDrawerOpen(page);
    await expect(page.locator('#drawer-body form').first()).toBeVisible();
  });

  test('saving shows the demo notice and sends no POST', async ({ page }) => {
    methods.length = 0;
    await page.goto(base + '/demo/checkins/new/');
    await page.locator('main a[href*="profile="]:visible').first().click();
    await page.getByRole('button', { name: 'Save snapshot' }).click();
    await expect(page.locator('.demo-toast.on')).toHaveText("Demo: changes aren't saved");
    await page.goto(base + '/demo/accounts/');
    await page.locator('[data-testid=acct-row]').first().click();
    await expectDrawerOpen(page);
    await page.locator('#drawer-body form button[type=submit]').first().click();
    await expect(page.locator('.demo-toast.on')).toBeVisible();
    expect(methods.filter((m) => m !== 'GET')).toEqual([]);
  });

  test('typing in a balance is silent; "add income line" shows the notice; neither sends a request', async ({ page }) => {
    await page.goto(base + '/demo/checkins/new/');
    await page.locator('main a[href*="profile="]:visible').first().click();
    await page.waitForLoadState('networkidle');
    const sent: string[] = [];
    page.on('request', (r) => sent.push(r.url()));
    await page.locator('input[name^="acc."]').first().pressSequentially('1,23,000');
    await page.waitForTimeout(800); // longer than the 300 ms the preview waits
    await expect(page.locator('.demo-toast.on')).toHaveCount(0);
    await page.locator('#addi').click();
    await expect(page.locator('.demo-toast.on')).toBeVisible();
    expect(sent).toEqual([]);
  });
});
