-- Sample household for `munshiji demo`. SQLite-only by design (date functions); applied once, in one
-- transaction, to a fresh database after schema.sql. Amounts below are in rupees and multiplied by 100
-- on insert. Dates are relative to "today": six month-end check-ins, the latest being last month's end.
--
-- Hand-checkable figures (the Go test asserts these):
--   Meera, latest check-in: spending 67,000 = income 150,000 + cash 524,000 - cash 568,000 - SIPs and EMIs 44,000 + loan interest 5,000.
--   Household net worth, latest check-in: 1,343,000 (Meera) + -63,000 (Arjun) = 1,280,000.
-- Check-in balances are chosen so every month's spending and untracked figure is positive.

-- "Today" can be pinned by creating demo_anchor(today) before this file runs (tests do).
CREATE TEMP TABLE IF NOT EXISTS demo_anchor (today TEXT NOT NULL);
INSERT INTO demo_anchor SELECT date('now') WHERE NOT EXISTS (SELECT 1 FROM demo_anchor);

-- n = 1 (oldest) .. 6: the last day of each of the six months before this one.
CREATE TEMP TABLE demo_month AS
SELECT n, date((SELECT today FROM demo_anchor), 'start of month', printf('-%d months', 6 - n), '-1 day') AS on_date
FROM (SELECT 1 AS n UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4 UNION ALL SELECT 5 UNION ALL SELECT 6);

-- ===== What first-run setup writes: household, owner login (demo / demo1234), categories =====
INSERT INTO household (id, market, base_currency, created_at, updated_at)
VALUES ('household', 'in', 'INR', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');

INSERT INTO logins (id, username, password_hash, is_owner, created_at, updated_at)
VALUES ('l-demo', 'demo', '$argon2id$v=19$m=65536,t=3,p=4$MIGL40e+hB30uPpdE62RAA$4eSOQLW3gefljDE3/9xDe3oZ8tWNlumGyQXekan6j+o', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');

-- Same names as packs/in.yaml. Tags come from the app's own startup (newApp), so accounts look them up by name.
INSERT INTO categories (id, name, type, created_at, updated_at)
SELECT 'c-' || lower(replace(name, ' ', '-')), name, type, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'
FROM (SELECT 'income' AS type, value AS name FROM json_each('["Salary","Side income","Interest","Dividends","Rent received","Gift received","Other income"]')
      UNION ALL
      SELECT 'expense', value FROM json_each('["Rent","Groceries","Utilities","Dining out","Transport","Shopping","Health","Education","Travel","Entertainment","Insurance","Family transfer","Other"]'));

-- ===== Household =====
INSERT INTO profiles (id, name, created_at, updated_at) VALUES
  ('p-1-meera', 'Meera', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('p-2-arjun', 'Arjun', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');

-- Stocks have no shipped list (D-136): each is a user catalogue row, as the drawer's "+ Add" creates it.
INSERT INTO catalogue_items (id, market, type, code, name, name_lc, version, source, created_at, updated_at)
SELECT 'in:stock:u-' || code, 'in', 'stock', 'u-' || code, name, lower(name), 'user', 'user', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'
FROM (SELECT 'infy' AS code, 'Infosys' AS name UNION ALL SELECT 'hdfcbank', 'HDFC Bank' UNION ALL SELECT 'tcs', 'TCS'
      UNION ALL SELECT 'itc', 'ITC' UNION ALL SELECT 'reliance', 'Reliance Industries' UNION ALL SELECT 'tatasteel', 'Tata Steel'
      UNION ALL SELECT 'asianpaint', 'Asian Paints' UNION ALL SELECT 'sbin', 'State Bank of India' UNION ALL SELECT 'lt', 'Larsen & Toubro');

-- Accounts: kind/nature/class as in packs/in.yaml. Bank, brokerage and fund accounts link to the shipped catalogue
-- (cat = item id), stocks to the rows above; accounts.name is the nickname (D-136). Cards have no catalogue.
-- The shipped rows are imported after this file (the household row, which holds the catalogue version, is made here),
-- so seedDemo switches foreign keys off for the load.
WITH v(id, profile_id, name, kind, nature, class, tag, credit_limit, parent, cat) AS (VALUES
  ('a-m-sav', 'p-1-meera', 'HDFC Bank Salary', 'savings', 'asset', 'cash', 'Salary', NULL, NULL, 'in:bank:HDFC'),
  ('a-m-sav2', 'p-1-meera', 'SBI Emergency Savings', 'savings', 'asset', 'cash', 'Emergency', NULL, NULL, 'in:bank:SBI'),
  ('a-m-sav3', 'p-1-meera', 'ICICI Travel Savings', 'savings', 'asset', 'cash', 'Travel', NULL, NULL, 'in:bank:ICICI'),
  ('a-m-card', 'p-1-meera', 'HDFC Regalia Gold', 'credit_card', 'liability', 'cash', 'Expenses', 200000, NULL, NULL),
  ('a-m-card2', 'p-1-meera', 'SBI Cashback', 'credit_card', 'liability', 'cash', 'Expenses', 150000, NULL, NULL),
  ('a-m-card3', 'p-1-meera', 'Axis Atlas', 'credit_card', 'liability', 'cash', 'Expenses', 300000, NULL, NULL),
  ('a-m-fd', 'p-1-meera', 'Tax-saver FD', 'fixed_deposit', 'asset', 'investment', 'Tax saving', NULL, NULL, NULL),
  ('a-m-brk', 'p-1-meera', 'Zerodha Kite', 'brokerage', 'asset', 'cash', 'Investment', NULL, NULL, 'in:brokerage:ZERODHA'),
  ('a-m-idx', 'p-1-meera', 'UTI Nifty 50 Index', 'mutual_fund', 'asset', 'investment', 'Investment', NULL, 'a-m-brk', 'in:mf:120716'),
  ('a-m-mid', 'p-1-meera', 'HDFC Mid Cap', 'mutual_fund', 'asset', 'investment', 'Investment', NULL, 'a-m-brk', 'in:mf:118989'),
  ('a-m-flexi', 'p-1-meera', 'Parag Parikh Flexi Cap', 'mutual_fund', 'asset', 'investment', 'Investment', NULL, 'a-m-brk', 'in:mf:122639'),
  ('a-m-elss', 'p-1-meera', 'Axis ELSS Tax Saver', 'mutual_fund', 'asset', 'investment', 'Tax saving', NULL, 'a-m-brk', 'in:mf:120503'),
  ('a-m-liq', 'p-1-meera', 'HDFC Liquid', 'mutual_fund', 'asset', 'investment', 'Emergency', NULL, 'a-m-brk', 'in:mf:119091'),
  ('a-m-intl', 'p-1-meera', 'Kotak Global Innovation FoF', 'mutual_fund', 'asset', 'investment', 'Investment', NULL, 'a-m-brk', 'in:mf:149059'),
  ('a-m-infy', 'p-1-meera', 'Infosys', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-m-brk', 'in:stock:u-infy'),
  ('a-m-hdfc', 'p-1-meera', 'HDFC Bank', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-m-brk', 'in:stock:u-hdfcbank'),
  ('a-m-tcs', 'p-1-meera', 'TCS', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-m-brk', 'in:stock:u-tcs'),
  ('a-m-itc', 'p-1-meera', 'ITC', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-m-brk', 'in:stock:u-itc'),
  ('a-m-ppf', 'p-1-meera', 'PPF', 'ppf', 'asset', 'investment', 'Retirement', NULL, NULL, NULL),
  ('a-m-gold', 'p-1-meera', 'Gold coins', 'gold', 'asset', 'investment', 'Investment', NULL, NULL, NULL),
  ('a-m-car', 'p-1-meera', 'Car loan', 'car_loan', 'liability', 'loan', 'Bills', NULL, NULL, NULL),
  ('a-m-edu', 'p-1-meera', 'Education loan', 'education_loan', 'liability', 'loan', 'Education', NULL, NULL, NULL),
  ('a-a-sav', 'p-2-arjun', 'Axis Bank Everyday', 'savings', 'asset', 'cash', 'Expenses', NULL, NULL, 'in:bank:AXIS'),
  ('a-a-sav2', 'p-2-arjun', 'Kotak Salary', 'savings', 'asset', 'cash', 'Salary', NULL, NULL, 'in:bank:KOTAK'),
  ('a-a-sav3', 'p-2-arjun', 'IDFC FIRST Rainy Day', 'savings', 'asset', 'cash', 'Emergency', NULL, NULL, 'in:bank:IDFCFIRST'),
  ('a-a-card', 'p-2-arjun', 'IndianOil HDFC', 'credit_card', 'liability', 'cash', 'Expenses', 100000, NULL, NULL),
  ('a-a-card2', 'p-2-arjun', 'Amazon Pay ICICI', 'credit_card', 'liability', 'cash', 'Expenses', 150000, NULL, NULL),
  ('a-a-card3', 'p-2-arjun', 'IDFC FIRST Millennia', 'credit_card', 'liability', 'cash', 'Expenses', 75000, NULL, NULL),
  ('a-a-brk', 'p-2-arjun', 'Groww', 'brokerage', 'asset', 'cash', 'Investment', NULL, NULL, 'in:brokerage:GROWW'),
  ('a-a-idx', 'p-2-arjun', 'Axis Nasdaq 100 FoF', 'mutual_fund', 'asset', 'investment', 'Investment', NULL, 'a-a-brk', 'in:mf:150751'),
  ('a-a-us', 'p-2-arjun', 'Franklin US Opportunities FoF', 'mutual_fund', 'asset', 'investment', 'Investment', NULL, 'a-a-brk', 'in:mf:118551'),
  ('a-a-small', 'p-2-arjun', 'Nippon India Small Cap', 'mutual_fund', 'asset', 'investment', 'Investment', NULL, 'a-a-brk', 'in:mf:118778'),
  ('a-a-debt', 'p-2-arjun', 'HDFC Short Term', 'mutual_fund', 'asset', 'investment', 'Savings', NULL, 'a-a-brk', 'in:mf:119016'),
  ('a-a-arb', 'p-2-arjun', 'Kotak Arbitrage', 'mutual_fund', 'asset', 'investment', 'Savings', NULL, 'a-a-brk', 'in:mf:119771'),
  ('a-a-hyb', 'p-2-arjun', 'HDFC Balanced Advantage', 'mutual_fund', 'asset', 'investment', 'Retirement', NULL, 'a-a-brk', 'in:mf:118968'),
  ('a-a-rel', 'p-2-arjun', 'Reliance Industries', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-a-brk', 'in:stock:u-reliance'),
  ('a-a-tata', 'p-2-arjun', 'Tata Steel', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-a-brk', 'in:stock:u-tatasteel'),
  ('a-a-asian', 'p-2-arjun', 'Asian Paints', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-a-brk', 'in:stock:u-asianpaint'),
  ('a-a-sbin', 'p-2-arjun', 'State Bank of India', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-a-brk', 'in:stock:u-sbin'),
  ('a-a-lt', 'p-2-arjun', 'Larsen & Toubro', 'stock', 'asset', 'investment', 'Investment', NULL, 'a-a-brk', 'in:stock:u-lt'),
  ('a-a-loan', 'p-2-arjun', 'Home loan', 'home_loan', 'liability', 'loan', 'Home', NULL, NULL, NULL),
  ('a-a-car', 'p-2-arjun', 'Car loan', 'car_loan', 'liability', 'loan', 'Bills', NULL, NULL, NULL),
  ('a-a-dgold', 'p-2-arjun', 'Digital gold', 'digital_gold', 'asset', 'investment', 'Investment', NULL, NULL, NULL),
  ('a-a-lent', 'p-2-arjun', 'Loan to Kabir', 'money_lent', 'asset', 'receivable', 'Lent', NULL, NULL, NULL))
INSERT INTO accounts (id, profile_id, name, kind, nature, class, currency, tag_id, credit_limit, parent_account_id, catalogue_item_id, created_at, updated_at)
SELECT id, profile_id, name, kind, nature, class, 'INR', (SELECT id FROM tags WHERE name = tag), credit_limit * 100, parent, cat, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'
FROM v;

INSERT INTO loan_details (account_id, principal, tenure_months, start_on, emi, created_at, updated_at) VALUES
  ('a-a-loan', 1200000 * 100, 180, date((SELECT today FROM demo_anchor), 'start of month', '-84 months', '+4 days'), 12000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('a-m-car', 600000 * 100, 60, date((SELECT today FROM demo_anchor), 'start of month', '-24 months', '+4 days'), 13000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('a-m-edu', 500000 * 100, 84, date((SELECT today FROM demo_anchor), 'start of month', '-36 months', '+4 days'), 8000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('a-a-car', 500000 * 100, 60, date((SELECT today FROM demo_anchor), 'start of month', '-18 months', '+4 days'), 11000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
INSERT INTO loan_rates (account_id, effective_from, annual_rate_ppm, created_at) VALUES
  ('a-a-loan', date((SELECT today FROM demo_anchor), 'start of month', '-84 months', '+4 days'), 85000, '2026-01-01T00:00:00Z'),
  ('a-m-car', date((SELECT today FROM demo_anchor), 'start of month', '-24 months', '+4 days'), 90000, '2026-01-01T00:00:00Z'),
  ('a-m-edu', date((SELECT today FROM demo_anchor), 'start of month', '-36 months', '+4 days'), 100000, '2026-01-01T00:00:00Z'),
  ('a-a-car', date((SELECT today FROM demo_anchor), 'start of month', '-18 months', '+4 days'), 95000, '2026-01-01T00:00:00Z');

-- Asset classes (D-143) all resolve from the catalogue or the kind: the Nifty 50 index and Balanced Advantage funds
-- stay Unclassified, the arbitrage fund counts as debt, the overseas funds as international equity.

-- Emergency fund picks for Insights (D-130): each profile's emergency savings and a liquid or debt fund.
INSERT INTO insight_emergency_accounts (account_id) VALUES ('a-m-sav2'), ('a-m-liq'), ('a-a-sav3'), ('a-a-debt');

-- ===== Check-ins: one per profile per month-end =====
INSERT INTO checkins (id, profile_id, checked_on, created_at, updated_at)
SELECT 'ck-m-' || n, 'p-1-meera', on_date, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z' FROM demo_month;
INSERT INTO checkins (id, profile_id, checked_on, created_at, updated_at)
SELECT 'ck-a-' || n, 'p-2-arjun', on_date, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z' FROM demo_month;

-- Balances (loan and card: amount owed) and the cost basis ("invested") where tracked.
WITH v(owner, n, account, balance, invested) AS (VALUES
  ('m', 1, 'a-m-sav', 157000, NULL), ('m', 2, 'a-m-sav', 217000, NULL), ('m', 3, 'a-m-sav', 271000, NULL), ('m', 4, 'a-m-sav', 336000, NULL), ('m', 5, 'a-m-sav', 389000, NULL), ('m', 6, 'a-m-sav', 435000, NULL),
  ('m', 1, 'a-m-sav2', 100000, NULL), ('m', 2, 'a-m-sav2', 105000, NULL), ('m', 3, 'a-m-sav2', 110000, NULL), ('m', 4, 'a-m-sav2', 115000, NULL), ('m', 5, 'a-m-sav2', 120000, NULL), ('m', 6, 'a-m-sav2', 125000, NULL),
  ('m', 1, 'a-m-sav3', 30000, NULL), ('m', 2, 'a-m-sav3', 35000, NULL), ('m', 3, 'a-m-sav3', 40000, NULL), ('m', 4, 'a-m-sav3', 45000, NULL), ('m', 5, 'a-m-sav3', 50000, NULL), ('m', 6, 'a-m-sav3', 45000, NULL),
  ('m', 1, 'a-m-card', 12000, NULL), ('m', 2, 'a-m-card', 18000, NULL), ('m', 3, 'a-m-card', 17000, NULL), ('m', 4, 'a-m-card', 19000, NULL), ('m', 5, 'a-m-card', 27000, NULL), ('m', 6, 'a-m-card', 24000, NULL),
  ('m', 1, 'a-m-card2', 6000, NULL), ('m', 2, 'a-m-card2', 8000, NULL), ('m', 3, 'a-m-card2', 7000, NULL), ('m', 4, 'a-m-card2', 9000, NULL), ('m', 5, 'a-m-card2', 8000, NULL), ('m', 6, 'a-m-card2', 10000, NULL),
  ('m', 1, 'a-m-card3', 0, NULL), ('m', 2, 'a-m-card3', 4000, NULL), ('m', 3, 'a-m-card3', 0, NULL), ('m', 4, 'a-m-card3', 0, NULL), ('m', 5, 'a-m-card3', 5000, NULL), ('m', 6, 'a-m-card3', 8000, NULL),
  ('m', 1, 'a-m-fd', 200000, 200000), ('m', 2, 'a-m-fd', 202000, 200000), ('m', 3, 'a-m-fd', 203000, 200000), ('m', 4, 'a-m-fd', 205000, 200000), ('m', 5, 'a-m-fd', 206000, 200000), ('m', 6, 'a-m-fd', 208000, 200000),
  ('m', 1, 'a-m-brk', 5000, NULL), ('m', 2, 'a-m-brk', 5000, NULL), ('m', 3, 'a-m-brk', 5000, NULL), ('m', 4, 'a-m-brk', 5000, NULL), ('m', 5, 'a-m-brk', 5000, NULL), ('m', 6, 'a-m-brk', 5000, NULL),
  ('m', 1, 'a-m-idx', 120000, 110000), ('m', 2, 'a-m-idx', 131000, 120000), ('m', 3, 'a-m-idx', 142000, 130000), ('m', 4, 'a-m-idx', 155000, 140000), ('m', 5, 'a-m-idx', 166000, 150000), ('m', 6, 'a-m-idx', 179000, 160000),
  ('m', 1, 'a-m-mid', 80000, 70000), ('m', 2, 'a-m-mid', 85000, 73000), ('m', 3, 'a-m-mid', 91000, 76000), ('m', 4, 'a-m-mid', 85000, 69000), ('m', 5, 'a-m-mid', 91000, 72000), ('m', 6, 'a-m-mid', 98000, 75000),
  ('m', 1, 'a-m-flexi', 99000, 90000), ('m', 2, 'a-m-flexi', 106000, 95000), ('m', 3, 'a-m-flexi', 113000, 100000), ('m', 4, 'a-m-flexi', 115000, 105000), ('m', 5, 'a-m-flexi', 123000, 110000), ('m', 6, 'a-m-flexi', 131000, 115000),
  ('m', 1, 'a-m-elss', 67000, 60000), ('m', 2, 'a-m-elss', 71000, 63000), ('m', 3, 'a-m-elss', 75000, 66000), ('m', 4, 'a-m-elss', 77000, 69000), ('m', 5, 'a-m-elss', 82000, 72000), ('m', 6, 'a-m-elss', 86000, 75000),
  ('m', 1, 'a-m-liq', 41000, 40000), ('m', 2, 'a-m-liq', 43000, 42000), ('m', 3, 'a-m-liq', 46000, 44000), ('m', 4, 'a-m-liq', 48000, 46000), ('m', 5, 'a-m-liq', 50000, 48000), ('m', 6, 'a-m-liq', 52000, 50000),
  ('m', 1, 'a-m-infy', 48000, 45000), ('m', 2, 'a-m-infy', 50000, 45000), ('m', 3, 'a-m-infy', 49000, 45000), ('m', 4, 'a-m-infy', 52000, 45000), ('m', 5, 'a-m-infy', 54000, 45000), ('m', 6, 'a-m-infy', 56000, 45000),
  ('m', 1, 'a-m-hdfc', 63000, 60000), ('m', 2, 'a-m-hdfc', 62000, 60000), ('m', 3, 'a-m-hdfc', 65000, 60000), ('m', 4, 'a-m-hdfc', 66000, 60000), ('m', 5, 'a-m-hdfc', 68000, 60000), ('m', 6, 'a-m-hdfc', 70000, 60000),
  ('m', 1, 'a-m-tcs', 34000, 35000), ('m', 2, 'a-m-tcs', 36000, 35000), ('m', 3, 'a-m-tcs', 37000, 35000), ('m', 4, 'a-m-tcs', 36000, 35000), ('m', 5, 'a-m-tcs', 38000, 35000), ('m', 6, 'a-m-tcs', 39000, 35000),
  ('m', 1, 'a-m-itc', 22000, 20000), ('m', 2, 'a-m-itc', 23000, 20000), ('m', 3, 'a-m-itc', 23000, 20000), ('m', 4, 'a-m-itc', 24000, 20000), ('m', 5, 'a-m-itc', 23000, 20000), ('m', 6, 'a-m-itc', 24000, 20000),
  ('m', 1, 'a-m-ppf', 300000, 250000), ('m', 2, 'a-m-ppf', 302000, 250000), ('m', 3, 'a-m-ppf', 304000, 250000), ('m', 4, 'a-m-ppf', 305000, 250000), ('m', 5, 'a-m-ppf', 307000, 250000), ('m', 6, 'a-m-ppf', 309000, 250000),
  ('m', 1, 'a-m-car', 390000, NULL), ('m', 2, 'a-m-car', 380000, NULL), ('m', 3, 'a-m-car', 371000, NULL), ('m', 4, 'a-m-car', 361000, NULL), ('m', 5, 'a-m-car', 351000, NULL), ('m', 6, 'a-m-car', 341000, NULL),
  ('m', 1, 'a-m-edu', 340000, NULL), ('m', 2, 'a-m-edu', 335000, NULL), ('m', 3, 'a-m-edu', 329000, NULL), ('m', 4, 'a-m-edu', 323000, NULL), ('m', 5, 'a-m-edu', 318000, NULL), ('m', 6, 'a-m-edu', 312000, NULL),
  ('a', 1, 'a-a-sav', 100000, NULL), ('a', 2, 'a-a-sav', 103000, NULL), ('a', 3, 'a-a-sav', 102000, NULL), ('a', 4, 'a-a-sav', 110000, NULL), ('a', 5, 'a-a-sav', 116000, NULL), ('a', 6, 'a-a-sav', 119000, NULL),
  ('a', 1, 'a-a-sav2', 60000, NULL), ('a', 2, 'a-a-sav2', 65000, NULL), ('a', 3, 'a-a-sav2', 72000, NULL), ('a', 4, 'a-a-sav2', 78000, NULL), ('a', 5, 'a-a-sav2', 85000, NULL), ('a', 6, 'a-a-sav2', 90000, NULL),
  ('a', 1, 'a-a-sav3', 50000, NULL), ('a', 2, 'a-a-sav3', 55000, NULL), ('a', 3, 'a-a-sav3', 60000, NULL), ('a', 4, 'a-a-sav3', 65000, NULL), ('a', 5, 'a-a-sav3', 70000, NULL), ('a', 6, 'a-a-sav3', 75000, NULL),
  ('a', 1, 'a-a-card', 4000, NULL), ('a', 2, 'a-a-card', 4000, NULL), ('a', 3, 'a-a-card', 5000, NULL), ('a', 4, 'a-a-card', 4000, NULL), ('a', 5, 'a-a-card', 5000, NULL), ('a', 6, 'a-a-card', 5000, NULL),
  ('a', 1, 'a-a-card2', 8000, NULL), ('a', 2, 'a-a-card2', 9000, NULL), ('a', 3, 'a-a-card2', 7000, NULL), ('a', 4, 'a-a-card2', 11000, NULL), ('a', 5, 'a-a-card2', 10000, NULL), ('a', 6, 'a-a-card2', 9000, NULL),
  ('a', 1, 'a-a-card3', 0, NULL), ('a', 2, 'a-a-card3', 2000, NULL), ('a', 3, 'a-a-card3', 0, NULL), ('a', 4, 'a-a-card3', 2000, NULL), ('a', 5, 'a-a-card3', 0, NULL), ('a', 6, 'a-a-card3', 1000, NULL),
  ('a', 1, 'a-a-brk', 3000, NULL), ('a', 2, 'a-a-brk', 3000, NULL), ('a', 3, 'a-a-brk', 3000, NULL), ('a', 4, 'a-a-brk', 3000, NULL), ('a', 5, 'a-a-brk', 3000, NULL), ('a', 6, 'a-a-brk', 3000, NULL),
  ('a', 1, 'a-a-idx', 76000, 70000), ('a', 2, 'a-a-idx', 83000, 75000), ('a', 3, 'a-a-idx', 88000, 80000), ('a', 4, 'a-a-idx', 92000, 85000), ('a', 5, 'a-a-idx', 99000, 90000), ('a', 6, 'a-a-idx', 106000, 95000),
  ('a', 1, 'a-a-small', 53000, 45000), ('a', 2, 'a-a-small', 58000, 48000), ('a', 3, 'a-a-small', 59000, 51000), ('a', 4, 'a-a-small', 60000, 54000), ('a', 5, 'a-a-small', 66000, 57000), ('a', 6, 'a-a-small', 70000, 60000),
  ('a', 1, 'a-a-debt', 83000, 80000), ('a', 2, 'a-a-debt', 86000, 82000), ('a', 3, 'a-a-debt', 88000, 84000), ('a', 4, 'a-a-debt', 91000, 86000), ('a', 5, 'a-a-debt', 93000, 88000), ('a', 6, 'a-a-debt', 96000, 90000),
  ('a', 1, 'a-a-hyb', 108000, 100000), ('a', 2, 'a-a-hyb', 113000, 104000), ('a', 3, 'a-a-hyb', 118000, 108000), ('a', 4, 'a-a-hyb', 122000, 112000), ('a', 5, 'a-a-hyb', 127000, 116000), ('a', 6, 'a-a-hyb', 133000, 120000),
  ('a', 1, 'a-a-rel', 53000, 50000), ('a', 2, 'a-a-rel', 55000, 50000), ('a', 3, 'a-a-rel', 54000, 50000), ('a', 4, 'a-a-rel', 57000, 50000), ('a', 5, 'a-a-rel', 59000, 50000), ('a', 6, 'a-a-rel', 60000, 50000),
  ('a', 1, 'a-a-tata', 36000, 30000), ('a', 2, 'a-a-tata', 34000, 30000), ('a', 3, 'a-a-tata', 33000, 30000), ('a', 4, 'a-a-tata', 31000, 30000), ('a', 5, 'a-a-tata', 32000, 30000), ('a', 6, 'a-a-tata', 34000, 30000),
  ('a', 1, 'a-a-asian', 24000, 25000), ('a', 2, 'a-a-asian', 24000, 25000), ('a', 3, 'a-a-asian', 25000, 25000), ('a', 4, 'a-a-asian', 26000, 25000), ('a', 5, 'a-a-asian', 26000, 25000), ('a', 6, 'a-a-asian', 27000, 25000),
  ('a', 1, 'a-a-loan', 800000, NULL), ('a', 2, 'a-a-loan', 794000, NULL), ('a', 3, 'a-a-loan', 787000, NULL), ('a', 4, 'a-a-loan', 781000, NULL), ('a', 5, 'a-a-loan', 774000, NULL), ('a', 6, 'a-a-loan', 768000, NULL),
  ('a', 1, 'a-a-car', 380000, NULL), ('a', 2, 'a-a-car', 373000, NULL), ('a', 3, 'a-a-car', 365000, NULL), ('a', 4, 'a-a-car', 357000, NULL), ('a', 5, 'a-a-car', 350000, NULL), ('a', 6, 'a-a-car', 342000, NULL),
  ('m', 1, 'a-m-intl', 20000, 20000), ('m', 2, 'a-m-intl', 21000, 20000), ('m', 3, 'a-m-intl', 23000, 20000), ('m', 4, 'a-m-intl', 22000, 20000), ('m', 5, 'a-m-intl', 24000, 20000), ('m', 6, 'a-m-intl', 26000, 20000),
  ('a', 1, 'a-a-us', 40000, 40000), ('a', 2, 'a-a-us', 42000, 40000), ('a', 3, 'a-a-us', 41000, 40000), ('a', 4, 'a-a-us', 44000, 40000), ('a', 5, 'a-a-us', 46000, 40000), ('a', 6, 'a-a-us', 48000, 40000),
  ('a', 1, 'a-a-arb', 50000, 50000), ('a', 2, 'a-a-arb', 50000, 50000), ('a', 3, 'a-a-arb', 51000, 50000), ('a', 4, 'a-a-arb', 51000, 50000), ('a', 5, 'a-a-arb', 52000, 50000), ('a', 6, 'a-a-arb', 52000, 50000),
  ('a', 1, 'a-a-sbin', 30000, 28000), ('a', 2, 'a-a-sbin', 31000, 28000), ('a', 3, 'a-a-sbin', 30000, 28000), ('a', 4, 'a-a-sbin', 32000, 28000), ('a', 5, 'a-a-sbin', 33000, 28000), ('a', 6, 'a-a-sbin', 34000, 28000),
  ('a', 1, 'a-a-lt', 45000, 42000), ('a', 2, 'a-a-lt', 46000, 42000), ('a', 3, 'a-a-lt', 48000, 42000), ('a', 4, 'a-a-lt', 47000, 42000), ('a', 5, 'a-a-lt', 50000, 42000), ('a', 6, 'a-a-lt', 52000, 42000),
  ('m', 1, 'a-m-gold', 138000, 120000), ('m', 2, 'a-m-gold', 140000, 120000), ('m', 3, 'a-m-gold', 142000, 120000), ('m', 4, 'a-m-gold', 145000, 120000), ('m', 5, 'a-m-gold', 148000, 120000), ('m', 6, 'a-m-gold', 150000, 120000),
  ('a', 1, 'a-a-dgold', 44000, 40000), ('a', 2, 'a-a-dgold', 45000, 40000), ('a', 3, 'a-a-dgold', 45000, 40000), ('a', 4, 'a-a-dgold', 46000, 40000), ('a', 5, 'a-a-dgold', 47000, 40000), ('a', 6, 'a-a-dgold', 48000, 40000),
  ('a', 1, 'a-a-lent', 20000, NULL), ('a', 2, 'a-a-lent', 20000, NULL), ('a', 3, 'a-a-lent', 20000, NULL), ('a', 4, 'a-a-lent', 15000, NULL), ('a', 5, 'a-a-lent', 15000, NULL), ('a', 6, 'a-a-lent', 15000, NULL))
INSERT INTO checkin_balances (checkin_id, account_id, balance, invested)
SELECT 'ck-' || owner || '-' || n, account, balance * 100, invested * 100 FROM v;

-- Income lines (none on the first, baseline check-in).
WITH v(owner, n, category, amount) AS (VALUES
  ('m', 2, 'c-salary', 150000), ('m', 3, 'c-salary', 150000), ('m', 4, 'c-salary', 150000), ('m', 5, 'c-salary', 150000), ('m', 6, 'c-salary', 150000),
  ('a', 2, 'c-salary', 120000), ('a', 3, 'c-salary', 120000), ('a', 4, 'c-salary', 120000), ('a', 5, 'c-salary', 120000), ('a', 6, 'c-salary', 120000),
  ('a', 3, 'c-side-income', 8000), ('a', 5, 'c-side-income', 8000))
INSERT INTO checkin_income (checkin_id, category_id, amount)
SELECT 'ck-' || owner || '-' || n, category, amount * 100 FROM v;

-- Contributions: SIPs and loan EMIs, paid on the 5th of the month the check-in covers.
WITH v(owner, account, amount) AS (VALUES
  ('m', 'a-m-idx', 10000),
  ('m', 'a-m-mid', 3000),
  ('m', 'a-m-flexi', 5000),
  ('m', 'a-m-elss', 3000),
  ('m', 'a-m-liq', 2000),
  ('a', 'a-a-idx', 5000),
  ('a', 'a-a-small', 3000),
  ('a', 'a-a-debt', 2000),
  ('a', 'a-a-hyb', 4000),
  ('a', 'a-a-loan', 12000),
  ('m', 'a-m-car', 13000),
  ('m', 'a-m-edu', 8000),
  ('a', 'a-a-car', 11000))
INSERT INTO checkin_contributions (id, checkin_id, account_id, amount, paid_on)
SELECT 'cc-' || substr(v.account, 3) || '-' || m.n, 'ck-' || v.owner || '-' || m.n, v.account, v.amount * 100, date(p.on_date, '+5 days')
FROM v JOIN demo_month m JOIN demo_month p ON p.n = m.n - 1;

-- ===== Transactions: dated inside the period after the previous check-in (day = days after it, at most 27) =====
-- Expenses leave a cash account or card for the outside; the one withdrawal moves fund money to savings.
WITH v(owner, n, day, from_account, category, amount, note) AS (VALUES
  ('a', 2,  1, 'a-a-sav',  'c-rent',      25000, 'Monthly rent'),
  ('m', 2,  9, 'a-m-card2', 'c-groceries',  8000, 'Weekly groceries'),
  ('m', 2, 12, 'a-m-sav',  'c-utilities',  3000, 'Electricity and internet'),
  ('m', 2, 18, 'a-m-card', 'c-dining-out', 4000, 'Dinner out'),
  ('m', 2, 23, 'a-m-card3', 'c-shopping',   6000, 'Clothes'),
  ('a', 3,  1, 'a-a-sav',  'c-rent',      25000, 'Monthly rent'),
  ('m', 3,  8, 'a-m-card2', 'c-groceries',  9000, 'Weekly groceries'),
  ('m', 3, 13, 'a-m-sav',  'c-utilities',  4000, 'Electricity and internet'),
  ('m', 3, 19, 'a-m-card', 'c-dining-out', 5000, 'Dinner out'),
  ('m', 3, 25, 'a-m-card', 'c-transport',  3000, 'Cab rides'),
  ('a', 4,  1, 'a-a-sav',  'c-rent',      25000, 'Monthly rent'),
  ('m', 4, 10, 'a-m-card2', 'c-groceries',  8000, 'Weekly groceries'),
  ('m', 4, 12, 'a-m-sav',  'c-utilities',  3000, 'Electricity and internet'),
  ('m', 4, 17, 'a-m-card', 'c-dining-out', 4000, 'Dinner out'),
  ('m', 4, 22, 'a-m-card', 'c-health',     7000, 'Dental check-up'),
  ('a', 5,  1, 'a-a-sav',  'c-rent',      25000, 'Monthly rent'),
  ('m', 5,  9, 'a-m-card2', 'c-groceries',  9000, 'Weekly groceries'),
  ('m', 5, 13, 'a-m-sav',  'c-utilities',  3000, 'Electricity and internet'),
  ('m', 5, 20, 'a-m-card', 'c-dining-out', 6000, 'Birthday dinner'),
  ('m', 5, 26, 'a-m-card3', 'c-shopping',  12000, 'Festival shopping'),
  ('a', 6,  1, 'a-a-sav',  'c-rent',      25000, 'Monthly rent'),
  ('m', 6,  9, 'a-m-card2', 'c-groceries',  9000, 'Weekly groceries'),
  ('m', 6, 12, 'a-m-sav',  'c-utilities',  3000, 'Electricity and internet'),
  ('m', 6, 18, 'a-m-card', 'c-dining-out', 5000, 'Dinner out'),
  ('m', 6, 24, 'a-m-card3', 'c-travel',    10000, 'Weekend trip'),
  ('a', 2,  3, 'a-a-sav',  'c-groceries',  9000, 'Monthly groceries'),
  ('a', 2, 11, 'a-a-sav',  'c-utilities',  4000, 'Electricity and gas'),
  ('a', 2, 15, 'a-a-card',  'c-transport',  3000, 'Fuel'),
  ('a', 2, 20, 'a-a-sav',  'c-family-transfer', 10000, 'Sent to parents'),
  ('a', 3,  3, 'a-a-sav',  'c-groceries',  10000, 'Monthly groceries'),
  ('a', 3, 11, 'a-a-sav',  'c-utilities',  5000, 'Electricity and gas'),
  ('a', 3, 15, 'a-a-card',  'c-transport',  3000, 'Fuel'),
  ('a', 3, 20, 'a-a-sav',  'c-family-transfer', 10000, 'Sent to parents'),
  ('a', 3, 24, 'a-a-sav',  'c-insurance', 12000, 'Annual health insurance'),
  ('a', 4,  3, 'a-a-sav',  'c-groceries',  9000, 'Monthly groceries'),
  ('a', 4, 11, 'a-a-sav',  'c-utilities',  4000, 'Electricity and gas'),
  ('a', 4, 15, 'a-a-card',  'c-transport',  3000, 'Fuel'),
  ('a', 4, 20, 'a-a-sav',  'c-family-transfer', 10000, 'Sent to parents'),
  ('a', 5,  3, 'a-a-sav',  'c-groceries', 10000, 'Monthly groceries'),
  ('a', 5, 11, 'a-a-sav',  'c-utilities',  4000, 'Electricity and gas'),
  ('a', 5, 15, 'a-a-card',  'c-transport',  4000, 'Fuel'),
  ('a', 5, 20, 'a-a-sav',  'c-family-transfer', 10000, 'Sent to parents'),
  ('a', 5, 26, 'a-a-card2',  'c-entertainment', 4000, 'Concert tickets'),
  ('a', 6,  3, 'a-a-sav',  'c-groceries',  9000, 'Monthly groceries'),
  ('a', 6, 11, 'a-a-sav',  'c-utilities',  4000, 'Electricity and gas'),
  ('a', 6, 15, 'a-a-card',  'c-transport',  3000, 'Fuel'),
  ('a', 6, 20, 'a-a-sav',  'c-family-transfer', 10000, 'Sent to parents'))
INSERT INTO transactions (id, profile_id, occurred_on, from_account_id, from_amount, category_id, note, created_at, updated_at)
SELECT 't-' || v.owner || '-' || v.n || '-' || v.day, CASE v.owner WHEN 'm' THEN 'p-1-meera' ELSE 'p-2-arjun' END,
       date(p.on_date, '+' || v.day || ' days'), v.from_account, v.amount * 100, v.category, v.note, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'
FROM v JOIN demo_month p ON p.n = v.n - 1;

INSERT INTO transactions (id, profile_id, occurred_on, from_account_id, to_account_id, from_amount, to_amount, note, created_at, updated_at)
SELECT 't-m-4-w', 'p-1-meera', date(on_date, '+15 days'), 'a-m-mid', 'a-m-sav', 10000 * 100, 10000 * 100, 'Part redemption', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'
FROM demo_month WHERE n = 3;

-- ===== Commitments: the SIPs and EMIs, matching the contributions above =====
INSERT INTO commitments (id, profile_id, name, amount, account_id, due_day, payment, frequency, autopay, type, active, created_at, updated_at) VALUES
  ('cm-sip', 'p-1-meera', 'UTI Nifty 50 Index SIP', 10000 * 100, 'a-m-idx', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-mid', 'p-1-meera', 'HDFC Mid Cap SIP', 3000 * 100, 'a-m-mid', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-flexi', 'p-1-meera', 'Parag Parikh Flexi Cap SIP', 5000 * 100, 'a-m-flexi', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-elss', 'p-1-meera', 'Axis ELSS SIP', 3000 * 100, 'a-m-elss', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-liq', 'p-1-meera', 'HDFC Liquid SIP', 2000 * 100, 'a-m-liq', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-next', 'p-2-arjun', 'Axis Nasdaq 100 SIP', 5000 * 100, 'a-a-idx', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-small', 'p-2-arjun', 'Nippon India Small Cap SIP', 3000 * 100, 'a-a-small', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-debt', 'p-2-arjun', 'HDFC Short Term SIP', 2000 * 100, 'a-a-debt', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-hyb', 'p-2-arjun', 'HDFC Balanced Advantage SIP', 4000 * 100, 'a-a-hyb', 5, 'fixed', 'monthly', 1, 'sip', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-emi', 'p-2-arjun', 'Home loan EMI', 12000 * 100, 'a-a-loan', 5, 'fixed', 'monthly', 1, 'debt', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-mcar', 'p-1-meera', 'Car loan EMI', 13000 * 100, 'a-m-car', 5, 'fixed', 'monthly', 1, 'debt', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-edu', 'p-1-meera', 'Education loan EMI', 8000 * 100, 'a-m-edu', 5, 'fixed', 'monthly', 1, 'debt', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-acar', 'p-2-arjun', 'Car loan EMI', 11000 * 100, 'a-a-car', 5, 'fixed', 'monthly', 1, 'debt', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
-- Rent and subscriptions: plans only, they add no contribution.
INSERT INTO commitments (id, profile_id, name, amount, account_id, due_day, payment, frequency, due_month, autopay, type, active, created_at, updated_at) VALUES
  ('cm-rent',    'p-2-arjun', 'House rent',     25000 * 100, 'a-a-sav',    1, 'fixed', 'monthly', NULL, 0, 'bills',        1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-netflix', 'p-1-meera', 'Netflix',          1000 * 100, 'a-m-card2',  7, 'fixed', 'monthly', NULL, 1, 'subscription', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-gym',     'p-1-meera', 'Gym membership',  2000 * 100, 'a-m-card',   3, 'fixed', 'monthly', NULL, 1, 'subscription', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('cm-prime',   'p-2-arjun', 'Amazon Prime',    2000 * 100, 'a-a-card2', 12, 'fixed', 'yearly',     3, 1, 'subscription', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');

-- ===== Goals =====
INSERT INTO goals (id, name, target_amount, target_on, milestone_amount, created_at, updated_at) VALUES
  ('g-emergency', 'Emergency fund',      600000 * 100, date((SELECT today FROM demo_anchor), '+12 months'),  300000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('g-travel',    'Travel fund',         200000 * 100, date((SELECT today FROM demo_anchor), '+8 months'),   100000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('g-home',      'Home down payment',  2000000 * 100, date((SELECT today FROM demo_anchor), '+4 years'),   1000000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('g-crore',     'First crore',       10000000 * 100, date((SELECT today FROM demo_anchor), '+12 years'),  5000000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('g-retire',    'Retirement corpus', 30000000 * 100, date((SELECT today FROM demo_anchor), '+25 years'), 15000000 * 100, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
INSERT INTO goal_members (goal_id, profile_id) VALUES
  ('g-emergency', 'p-2-arjun'), ('g-travel', 'p-1-meera'),
  ('g-home', 'p-1-meera'), ('g-home', 'p-2-arjun'), ('g-crore', 'p-1-meera'), ('g-crore', 'p-2-arjun'),
  ('g-retire', 'p-1-meera'), ('g-retire', 'p-2-arjun');
INSERT INTO goal_allocations (goal_id, account_id, share_bp) VALUES
  ('g-emergency', 'a-a-sav', 5000), ('g-emergency', 'a-a-sav3', 10000),
  ('g-travel', 'a-m-sav3', 10000),
  ('g-home', 'a-m-fd', 10000), ('g-home', 'a-a-debt', 10000),
  ('g-crore', 'a-m-idx', 10000), ('g-crore', 'a-m-flexi', 10000), ('g-crore', 'a-a-idx', 10000), ('g-crore', 'a-a-small', 10000),
  ('g-crore', 'a-m-infy', 10000), ('g-crore', 'a-m-hdfc', 10000), ('g-crore', 'a-a-rel', 10000),
  ('g-retire', 'a-m-ppf', 10000), ('g-retire', 'a-m-mid', 10000), ('g-retire', 'a-a-hyb', 10000);

-- ===== Optional records (D-127): buys on gold and holdings, loan facts. Never in totals. =====
-- quantity x1000 (10 g = 10000); amount and unit_price in rupees, x100 on insert.
WITH v(id, account, ago, type, amount, qty, price) AS (VALUES
  ('e-m-gold-1', 'a-m-gold', 48, 'buy', 48000, 10000, 4800),
  ('e-m-gold-2', 'a-m-gold', 25, 'buy', 30000, 5000, 6000),
  ('e-m-gold-3', 'a-m-gold', 13, 'buy', 42000, 5000, 8400),
  ('e-a-dgold-1', 'a-a-dgold', 20, 'buy', 20000, 2500, 8000),
  ('e-a-dgold-2', 'a-a-dgold', 9, 'buy', 20000, 2000, 10000),
  ('e-m-idx-1', 'a-m-idx', 30, 'buy', 60000, 400000, 150),
  ('e-m-idx-2', 'a-m-idx', 12, 'buy', 50000, 250000, 200),
  ('e-m-idx-3', 'a-m-idx', 3, 'buy', 50000, 200000, 250),
  ('e-m-infy-1', 'a-m-infy', 26, 'buy', 30000, 20000, 1500),
  ('e-m-infy-2', 'a-m-infy', 14, 'buy', 30000, 20000, 1500),
  ('e-m-infy-3', 'a-m-infy', 8, 'sell', 15000, 10000, 1500),
  ('e-a-idx-1', 'a-a-idx', 18, 'buy', 95000, 1900000, 50),
  ('e-a-rel-1', 'a-a-rel', 22, 'buy', 50000, 20000, 2500))
INSERT INTO account_entries (id, account_id, on_date, type, amount, quantity, unit_price, note, created_at, updated_at)
SELECT id, account, date((SELECT today FROM demo_anchor), 'start of month', printf('-%d months', ago), '+9 days'), type, amount * 100, qty, price * 100, NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'
FROM v;
INSERT INTO account_entries (id, account_id, on_date, type, amount, quantity, unit_price, note, created_at, updated_at) VALUES
  ('e-a-loan-price', 'a-a-loan', NULL, 'asset_price', 1500000 * 100, NULL, NULL, NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('e-a-loan-down', 'a-a-loan', date((SELECT today FROM demo_anchor), 'start of month', '-85 months', '+9 days'), 'down_payment', 300000 * 100, NULL, NULL, NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('e-a-loan-fee', 'a-a-loan', NULL, 'fee', 10000 * 100, NULL, NULL, NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('e-m-car-price', 'a-m-car', NULL, 'asset_price', 800000 * 100, NULL, NULL, NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  ('e-m-car-down', 'a-m-car', date((SELECT today FROM demo_anchor), 'start of month', '-24 months'), 'down_payment', 200000 * 100, NULL, NULL, NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');

DROP TABLE demo_month;
DROP TABLE demo_anchor;
