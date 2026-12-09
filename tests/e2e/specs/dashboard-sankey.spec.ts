import { test, expect } from '../fixtures';
import { profileId } from '../lib/ui';

// the centre of the funnel is what flowed through: income, plus withdrawals when a month has them
const centre = (page: any) =>
  page.evaluate(() => {
    const chart = (window as any).echarts.getInstanceByDom(document.getElementById('sankey'));
    return chart.getOption().series[0].data.find((n: any) => n.name === 'Income').label.formatter as string;
  });

test('D-02 a month with a withdrawal labels the centre "Income + withdrawals", shares are of that total', async ({ page }) => {
  await page.goto('/?month=2026-11'); // Shubham's FD withdrawal of ₹1,50,000
  expect(await centre(page)).toMatch(/^Income \+ withdrawals ₹/);
  const sinks = await page.evaluate(() => {
    const chart = (window as any).echarts.getInstanceByDom(document.getElementById('sankey'));
    return chart.getOption().series[0].data.map((n: any) => n.label.formatter as string).filter((l: string) => /· \d+%/.test(l));
  });
  const shares = sinks.map((l: string) => parseInt(l.match(/· (\d+)%/)![1], 10));
  expect(shares.reduce((a: number, b: number) => a + b, 0)).toBeGreaterThanOrEqual(98); // the right side sums to the whole
  expect(shares.reduce((a: number, b: number) => a + b, 0)).toBeLessThanOrEqual(102);
});

test('D-02 a Scope without withdrawals keeps "Income"', async ({ page }) => {
  await page.goto(`/scope?to=${profileId('Priya')}&next=/%3Fmonth%3D2026-11`);
  try {
    expect(await centre(page)).toMatch(/^Income ₹/);
  } finally {
    await page.goto('/scope?to=household&next=/'); // leave the shared session as we found it
  }
});
