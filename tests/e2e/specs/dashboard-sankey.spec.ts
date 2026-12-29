import { test, expect } from '../fixtures';
import { profileId } from '../lib/ui';

// the centre of the funnel is what flowed through: Money in (D-139)
const centre = (page: any) =>
  page.evaluate(() => {
    const chart = (window as any).echarts.getInstanceByDom(document.getElementById('sankey'));
    return chart.getOption().series[0].data.find((n: any) => n.name === 'Money in').label.formatter as string;
  });

// phase 2 (D-121): the seed's withdrawal is ignored while transactions are off
test.skip('D-02 a month with a withdrawal labels the centre "Money in", shares are of that total', async ({ page }) => {
  await page.goto('/?month=2026-11'); // Shubham's FD withdrawal of ₹1,50,000
  expect(await centre(page)).toMatch(/^Money in ₹/);
  const sinks = await page.evaluate(() => {
    const chart = (window as any).echarts.getInstanceByDom(document.getElementById('sankey'));
    return chart.getOption().series[0].data.map((n: any) => n.label.formatter as string).filter((l: string) => /· \d+%/.test(l));
  });
  const shares = sinks.map((l: string) => parseInt(l.match(/· (\d+)%/)![1], 10));
  expect(shares.reduce((a: number, b: number) => a + b, 0)).toBeGreaterThanOrEqual(98); // the right side sums to the whole
  expect(shares.reduce((a: number, b: number) => a + b, 0)).toBeLessThanOrEqual(102);
});

test('D-02 a Scope without withdrawals labels the centre "Money in"', async ({ page }) => {
  await page.goto(`/scope?to=${profileId('Priya')}&next=/%3Fmonth%3D2026-11`);
  try {
    expect(await centre(page)).toMatch(/^Money in ₹/);
  } finally {
    await page.goto('/scope?to=household&next=/'); // leave the shared session as we found it
  }
});

// T-38: hourglass layout, read from the chart's own node layouts
const layout = (page: any) =>
  page.evaluate(() => {
    const el = document.getElementById('sankey')!;
    const chart = (window as any).echarts.getInstanceByDom(el);
    const sk = JSON.parse(document.getElementById('sankey-data')!.textContent!);
    const data = chart.getModel().getSeriesByIndex(0).getData();
    const val: Record<string, number> = {};
    for (const l of sk.links) { val[l.target] = (val[l.target] || 0) + l.value; if (l.source !== 'Money in') val[l.source] = (val[l.source] || 0) + l.value; }
    const nodes = sk.nodes.map((n: any) => {
      // ECharts applies localY when drawing, so read the drawn node, not the item layout
      const i = data.indexOfName(n.name), l = data.getItemLayout(i), r = data.getItemGraphicEl(i).shape;
      return { side: n.side, label: n.label, y: r.y, dy: l.dy, value: val[n.name] };
    });
    return { nodes, H: el.clientHeight - 40 };
  });

test('T-38.1 and T-38.2 the funnel is an hourglass with proportional bands', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-11');
  await page.waitForFunction(() => (window as any).echarts?.getInstanceByDom(document.getElementById('sankey')));
  const { nodes, H } = await layout(page);
  const side = (s: string) => nodes.filter((n: any) => n.side === s);
  const mid = side('middle')[0], left = side('left'), right = side('right');
  const top = Math.min(...nodes.map((n: any) => n.y));
  expect(H).toBe(294); // T-99.2: #sankey is 334px, less 40px of padding
  expect(Math.abs(mid.dy / H - 4 / 7)).toBeLessThanOrEqual(0.02);
  expect(Math.abs(mid.dy - 168)).toBeLessThanOrEqual(2);
  expect(Math.abs(mid.y - top - (H - mid.dy) / 2)).toBeLessThanOrEqual(2);
  for (const s of [left, right]) {
    expect(Math.abs(s[0].y - top)).toBeLessThanOrEqual(2);
    const last = s[s.length - 1];
    expect(Math.abs(last.y + last.dy - (top + H))).toBeLessThanOrEqual(2);
  }
  const k = mid.dy / mid.value;
  for (const n of right) expect(Math.abs(n.dy / n.value / k - 1)).toBeLessThanOrEqual(0.01);
});

// T-99.3: half the old gap (84px) between the four right-hand branches
test('T-99.3 the gap between right-hand branches is about 42px', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-11');
  await page.waitForFunction(() => (window as any).echarts?.getInstanceByDom(document.getElementById('sankey')));
  const right = (await layout(page)).nodes.filter((n: any) => n.side === 'right').sort((a: any, b: any) => a.y - b.y);
  expect(right.length).toBe(4);
  for (let i = 1; i < right.length; i++) expect(Math.abs(right[i].y - (right[i - 1].y + right[i - 1].dy) - 42)).toBeLessThanOrEqual(2);
});

// T-99.4: Sep 2026 has six income lines; the left side shares the tighter spacing
test('T-99.4 Sep 2026 has six left nodes (T-38.3 checks they do not overlap)', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/?month=2026-09');
  await page.waitForFunction(() => (window as any).echarts?.getInstanceByDom(document.getElementById('sankey')));
  expect((await layout(page)).nodes.filter((n: any) => n.side === 'left').length).toBeGreaterThanOrEqual(6);
});

for (const month of ['2026-11', '2026-09']) {
  test(`T-38.3 no funnel label overlaps in ${month} at 1440px`, async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(`/?month=${month}`);
    await page.waitForFunction(() => (window as any).echarts?.getInstanceByDom(document.getElementById('sankey')));
    const texts = await page.evaluate(() => {
      const zr = (window as any).echarts.getInstanceByDom(document.getElementById('sankey')).getZr();
      return zr.storage.getDisplayList().filter((e: any) => e.style?.text && !e.ignore)
        .map((e: any) => { const r = e.getBoundingRect().clone(); r.applyTransform(e.getComputedTransform() || undefined); return { t: e.style.text, x: r.x, y: r.y, w: r.width, h: r.height }; });
    });
    expect(texts.length).toBeGreaterThan(3);
    for (let i = 0; i < texts.length; i++) for (let j = i + 1; j < texts.length; j++) {
      const a = texts[i], b = texts[j];
      expect(a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h, `${a.t} overlaps ${b.t}`).toBe(false);
    }
  });
}

test('T-38.3 a Scope with one income line has it centred', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/scope?to=${profileId('Priya')}&next=/%3Fmonth%3D2026-11`);
  try {
    const { nodes, H } = await layout(page);
    const left = nodes.filter((n: any) => n.side === 'left');
    test.skip(left.length !== 1, 'Priya has more than one income line in the seed');
    const top = Math.min(...nodes.map((n: any) => n.y));
    expect(Math.abs(left[0].y - top - (H - left[0].dy) / 2)).toBeLessThanOrEqual(2);
  } finally {
    await page.goto('/scope?to=household&next=/');
  }
});
