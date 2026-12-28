import { APIRequestContext, request } from '@playwright/test';
import { formFields, selectOptions } from './html';
import { MEMBER, OWNER } from './state';
import { dropMonthSnapshots } from './cleanup';

// The household is built through the same forms a person would use, so the seed also checks that
// setup, accounts and check-ins work end to end.

async function post(ctx: APIRequestContext, url: string, form: Record<string, string>) {
  const res = await ctx.post(url, { form });
  if (!res.ok()) throw new Error(`POST ${url} -> ${res.status()}\n${((await res.text()).match(/data-testid="error"[^>]*>([^<]*)/)?.[1] ?? '').slice(0, 600)}`);
  return res;
}

async function html(ctx: APIRequestContext, url: string) {
  const res = await ctx.get(url);
  if (!res.ok()) throw new Error(`GET ${url} -> ${res.status()}`);
  return res.text();
}

interface Acct {
  name: string;
  kind: string;
  owner: string; // profile name
  parent?: string; // brokerage account name
  loan?: { principal: string; rate: string; tenure: string; start: string; emi: string };
}

const accounts: Acct[] = [
  { name: 'HDFC Savings', kind: 'savings', owner: 'Shubham' },
  { name: 'Zerodha Coin', kind: 'brokerage', owner: 'Shubham' },
  { name: 'Axis Bluechip Fund', kind: 'mutual_fund', owner: 'Shubham', parent: 'Zerodha Coin' },
  { name: 'PPF', kind: 'ppf', owner: 'Shubham' },
  { name: 'SBI FD', kind: 'fixed_deposit', owner: 'Shubham' },
  { name: 'Lent to Ramesh', kind: 'money_lent', owner: 'Shubham' },
  { name: 'ICICI Card', kind: 'credit_card', owner: 'Shubham' },
  { name: 'Home loan', kind: 'home_loan', owner: 'Shubham', loan: { principal: '36,50,000', rate: '8.5', tenure: '135', start: '2023-01-05', emi: '42,100' } },
  { name: 'Kotak Savings', kind: 'savings', owner: 'Priya' },
  { name: 'Groww', kind: 'brokerage', owner: 'Priya' },
  { name: 'Parag Parikh Flexi Cap', kind: 'mutual_fund', owner: 'Priya', parent: 'Groww' },
  { name: 'Car loan', kind: 'car_loan', owner: 'Priya', loan: { principal: '6,50,000', rate: '8.75', tenure: '60', start: '2026-11-05', emi: '13,414' } },
];

interface Checkin {
  profile: string;
  date: string;
  balances: Record<string, string>;
  income: [string, string][];
  contributions: Record<string, string>;
  invested?: Record<string, string>; // cost basis typed on the form; later check-ins prefill it (D-064)
  expenses?: [string, string, string, string][]; // paid from, category, note, amount
  withdrawals?: [string, string, string, string][]; // from, to, note, amount
}

const checkins: Checkin[] = [
  // Aug (baseline) and Sep give Shubham a funnel with 8 expense categories, several small (D-072 label check)
  { profile: 'Shubham', date: '2026-08-31',
    balances: { 'HDFC Savings': '80000', 'Zerodha Coin': '500', 'Axis Bluechip Fund': '480000', PPF: '282500', 'SBI FD': '200000', 'Lent to Ramesh': '50000', 'ICICI Card': '20000', 'Home loan': '2555000' },
    income: [['Salary', '210000']],
    contributions: { 'Axis Bluechip Fund': '40000', PPF: '12500', 'Home loan': '42100' } },
  { profile: 'Shubham', date: '2026-09-30',
    balances: { 'HDFC Savings': '120000', 'Zerodha Coin': '500', 'Axis Bluechip Fund': '520000', PPF: '295000', 'SBI FD': '200000', 'Lent to Ramesh': '50000', 'ICICI Card': '20000', 'Home loan': '2531000' },
    income: [['Salary', '210000'], ['Interest', '2900'], ['Side income', '20000'], ['Rent received', '12000'], ['Dividends', '3000'], ['Other income', '8000']], // six lines: the funnel's left side (T-99.4)
    contributions: { 'Axis Bluechip Fund': '40000', PPF: '12500', 'Home loan': '42100' },
    expenses: [['HDFC Savings', 'Rent', '', '35000'], ['HDFC Savings', 'Groceries', '', '12000'], ['HDFC Savings', 'Utilities', '', '3000'],
      ['HDFC Savings', 'Dining out', '', '6800'], ['HDFC Savings', 'Transport', '', '2500'], ['HDFC Savings', 'Entertainment', '', '1200'],
      ['HDFC Savings', 'Insurance', '', '1500'], ['HDFC Savings', 'Health', '', '2000']] },
  { profile: 'Shubham', date: '2026-10-31',
    balances: { 'HDFC Savings': '150000', 'Zerodha Coin': '500', 'Axis Bluechip Fund': '562000', PPF: '307500', 'SBI FD': '200000', 'Lent to Ramesh': '50000', 'ICICI Card': '28000', 'Home loan': '2507139' },
    income: [['Salary', '210000'], ['Interest', '2900']],
    contributions: { 'Axis Bluechip Fund': '40000', PPF: '12500', 'Home loan': '42100' } },
  { profile: 'Priya', date: '2026-10-30',
    balances: { 'Kotak Savings': '78500', Groww: '500', 'Parag Parikh Flexi Cap': '140000', 'Car loan': '650000' },
    income: [['Salary', '90000']],
    contributions: { 'Parag Parikh Flexi Cap': '35000' } },
  { profile: 'Shubham', date: '2026-11-30',
    balances: { 'HDFC Savings': '184200', 'Zerodha Coin': '2000', 'Axis Bluechip Fund': '610000', PPF: '320000', 'SBI FD': '50000', 'Lent to Ramesh': '50000', 'ICICI Card': '32400', 'Home loan': '2482798' },
    income: [['Salary', '210000'], ['Interest', '3200']],
    contributions: { 'Axis Bluechip Fund': '40000', PPF: '12500', 'Home loan': '42100' },
    invested: { 'Axis Bluechip Fund': '450000' }, // step 47 prefills Invested from it
    expenses: [['HDFC Savings', 'Rent', 'Nov rent', '35000'], ['ICICI Card', 'Groceries', 'BigBasket + local', '14500'],
      ['HDFC Savings', 'Utilities', 'Electricity, broadband', '3200'], ['ICICI Card', 'Dining out', '', '6800']],
    withdrawals: [['SBI FD', 'HDFC Savings', 'FD matured', '150000']] },
  { profile: 'Priya', date: '2026-11-28',
    balances: { 'Kotak Savings': '96500', Groww: '1000', 'Parag Parikh Flexi Cap': '150000', 'Car loan': '641326' },
    income: [['Salary', '118000']],
    contributions: { 'Parag Parikh Flexi Cap': '35000', 'Car loan': '13414' },
    expenses: [['Kotak Savings', 'Groceries', '', '4000']] },
];

async function loginContext(baseURL: string, username: string, password: string) {
  const ctx = await request.newContext({ baseURL });
  await post(ctx, '/login', { username, password, next: '/' });
  return ctx;
}

// seed sets up a fresh install and returns the profile ids. Owner storage state is saved to ownerPath,
// the member's to memberPath.
export async function seed(baseURL: string, ownerPath: string, memberPath: string): Promise<Record<string, string>> {
  const ctx = await request.newContext({ baseURL });
  await post(ctx, '/setup', { market: 'in', username: OWNER.username, password: OWNER.password, confirm: OWNER.password });
  await post(ctx, '/settings/profiles', { name: 'Priya' });
  await post(ctx, '/settings/logins', { username: MEMBER.username, password: MEMBER.password });

  await ctx.get('/scope?to=household'); // the default Scope is one profile, whose drawer has no owner select
  const profiles = selectOptions(await html(ctx, '/accounts/drawer'), 'owner'); // name -> id
  const ids: Record<string, string> = {}; // account name -> id
  for (const a of accounts) {
    const form: Record<string, string> = { name: a.name, kind: a.kind, owner: profiles[a.owner], currency: 'INR', current: '0', invested: '0' }; // D-134: values are required
    if (a.parent) {
      const brokers = selectOptions(await html(ctx, `/accounts/drawer?kind=${a.kind}&owner=${profiles[a.owner]}`), 'parent');
      form.parent = brokers[a.parent];
      if (!form.parent) throw new Error(`no brokerage ${a.parent} for ${a.name}`);
    }
    if (a.loan) Object.assign(form, a.loan);
    await post(ctx, '/accounts', form);
  }

  // Saving an account value (D-134) opened a snapshot dated today; the history below is the baseline, so drop it.
  await dropMonthSnapshots(ctx, Object.values(profiles));

  for (const c of checkins) {
    const page = await html(ctx, `/checkins/new?profile=${profiles[c.profile]}&date=${c.date}`);
    const { fields, labels } = formFields(page);
    for (const k of Object.keys(fields)) if (/^(inc|exp|wd)\./.test(k)) delete fields[k]; // rows are ours
    const id = (name: string) => {
      const field = labels[name]; // "acc.<id>"
      if (!field) throw new Error(`check-in form of ${c.profile} has no ${name}`);
      return field.split('.')[1];
    };
    for (const [name, v] of Object.entries(c.balances)) fields['acc.' + id(name)] = v;
    c.income.forEach(([cat, v], i) => { fields[`inc.s${i}.name`] = cat; fields[`inc.s${i}.val`] = v; });
    for (const k of Object.keys(fields)) if (/^con\..*\.val$/.test(k)) fields[k] = '0'; // entries keep their prefilled dates (D-084)
    for (const [name, v] of Object.entries(c.contributions)) fields[`con.${id(name)}.0.val`] = v;
    for (const [name, v] of Object.entries(c.invested ?? {})) fields['inv.' + id(name)] = v;
    (c.expenses ?? []).forEach(([acc, cat, note, v], i) => {
      fields[`exp.s${i}.acc`] = id(acc); fields[`exp.s${i}.cat`] = cat; fields[`exp.s${i}.note`] = note; fields[`exp.s${i}.val`] = v;
    });
    (c.withdrawals ?? []).forEach(([from, to, note, v], i) => {
      fields[`wd.s${i}.from`] = id(from); fields[`wd.s${i}.to`] = id(to); fields[`wd.s${i}.note`] = note; fields[`wd.s${i}.val`] = v;
    });
    await post(ctx, '/checkins', fields);
  }
  await ctx.get('/scope?to=household'); // specs start on the combined view; scope.spec covers the default
  await ctx.storageState({ path: ownerPath });
  await ctx.dispose();

  const member = await loginContext(baseURL, MEMBER.username, MEMBER.password);
  await member.storageState({ path: memberPath });
  await member.dispose();
  return profiles;
}
