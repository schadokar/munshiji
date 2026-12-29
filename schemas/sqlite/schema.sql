-- munshiji schema DRAFT (design only). Built into schemas/sqlite/schema.sql at build step 0.
-- Conventions (D-028): STRICT tables; id TEXT ULID; money INTEGER minor units; dates TEXT 'YYYY-MM-DD';
-- timestamps TEXT RFC 3339 UTC; foreign_keys=ON per connection; created_at/updated_at on every table;
-- IF NOT EXISTS so the file applies idempotently at startup; retire rows with archived_at (NULL = active).
--
-- Schema version (backup manifests and restore checks read it back with PRAGMA user_version).
-- Bump rule: raise the number whenever the schema changes after the first publish, together with
-- a new numbered migration. Before the first publish this single file may still change and the
-- number stays 1. A restore refuses a backup whose version is higher than the running app's.
PRAGMA user_version = 1;

-- ===== Group 1: household, logins, sessions, profiles =====

-- One row: install settings (D-008, D-009, D-018)
CREATE TABLE IF NOT EXISTS household (
  id            TEXT PRIMARY KEY CHECK (id = 'household'),
  market        TEXT NOT NULL,              -- pack id, 'in'
  base_currency TEXT NOT NULL,              -- 'INR'
  backup_dir    TEXT,                       -- NULL = <data dir>/backups
  backup_keep   INTEGER NOT NULL DEFAULT 3 CHECK (backup_keep > 0),
  catalogue_version TEXT,                   -- last imported catalogue snapshot (D-055)
  created_at    TEXT NOT NULL,
  updated_at    TEXT NOT NULL
) STRICT;

-- D-021, D-022
CREATE TABLE IF NOT EXISTS logins (
  id            TEXT PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE,       -- lowercased by the app (portable; no COLLATE NOCASE)
  password_hash TEXT NOT NULL,              -- argon2id PHC string
  is_owner      INTEGER NOT NULL DEFAULT 0 CHECK (is_owner IN (0,1)),
  created_at    TEXT NOT NULL,
  updated_at    TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX IF NOT EXISTS logins_one_owner ON logins(is_owner) WHERE is_owner = 1;

-- Raw token only in the cookie; failed-login counters are in memory (single process).
CREATE TABLE IF NOT EXISTS sessions (
  token_hash    TEXT PRIMARY KEY,           -- sha256 of the cookie token
  login_id      TEXT NOT NULL REFERENCES logins(id) ON DELETE CASCADE,
  last_seen_at  TEXT NOT NULL,              -- 7-day idle expiry
  created_at    TEXT NOT NULL
) STRICT;

-- D-007, D-023. Not linked to logins (D-021).
CREATE TABLE IF NOT EXISTS profiles (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,
  archived_at TEXT,
  in_household INTEGER NOT NULL DEFAULT 1 CHECK (in_household IN (0,1)),  -- D-141: 0 = outside the Household Scope
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
) STRICT;

-- ===== Group 2: tags, accounts, account_owners (D-029) =====
-- "account" = anything holding a balance: savings, card, cash, FD, MF, stock, PPF, loan.

CREATE TABLE IF NOT EXISTS tags (            -- F-3, user-managed list
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,          -- trimmed + compared lowercased by the app
  archived_at TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
) STRICT;

-- Market catalogue (D-055): embedded snapshot, upserted at startup when its version is newer.
-- id = '<market>:<type>:<code>' (stable); rows are never deleted, only set inactive.
CREATE TABLE IF NOT EXISTS catalogue_items (
  id          TEXT PRIMARY KEY,
  market      TEXT NOT NULL,                 -- 'in'
  type        TEXT NOT NULL CHECK (type IN ('bank','brokerage','mf','stock')),
  code        TEXT NOT NULL,                 -- bank short code / broker slug / AMFI scheme code
  isin        TEXT,                          -- mutual funds
  name        TEXT NOT NULL,
  name_lc     TEXT NOT NULL,                 -- lowercased name for LIKE search (portable, no FTS)
  extra       TEXT,                          -- AMC for mutual funds
  scheme_type TEXT,                          -- mf, D-143: equity, debt, hybrid, solution or other; NULL for user rows
  category    TEXT,                          -- mf, D-143: SEBI category, e.g. Flexi Cap Fund; NULL for user rows
  active      INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)),
  version     TEXT NOT NULL,                 -- snapshot that last wrote the row; 'user' for user rows
  source      TEXT NOT NULL DEFAULT 'pack' CHECK (source IN ('pack','user')),  -- D-136: user rows survive snapshots
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  UNIQUE (market, type, code)
) STRICT;
CREATE INDEX IF NOT EXISTS catalogue_items_type ON catalogue_items(market, type, active);

-- Account kinds (D-147): the shipped pack is upserted as source='pack' on every start; Settings adds source='user' rows.
-- No FK from accounts.kind: the usecase checks it, and deletes are blocked while a kind is in use.
CREATE TABLE IF NOT EXISTS kinds (
  id              TEXT PRIMARY KEY,           -- pack: 'savings'; user: generated
  label           TEXT NOT NULL,
  nature          TEXT NOT NULL CHECK (nature IN ('asset','liability')),
  class           TEXT NOT NULL CHECK (class IN ('cash','investment','loan','receivable')),
  asset_class     TEXT CHECK (asset_class IS NULL OR asset_class IN ('equity','intl_equity','debt','gold','cash')),  -- D-143
  catalogue       TEXT CHECK (catalogue IS NULL OR catalogue IN ('bank','brokerage','mf','stock')),  -- D-055; pack rows only
  requires_parent TEXT,                       -- kinds.id of the parent account's kind; pack rows only
  source          TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('pack','user')),  -- pack rows are read-only
  archived_at     TEXT,
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
) STRICT;

CREATE TABLE IF NOT EXISTS accounts (
  id          TEXT PRIMARY KEY,
  profile_id  TEXT NOT NULL REFERENCES profiles(id),  -- single owner (D-031; joint deferred)
  name        TEXT NOT NULL,                 -- 'HDFC Salary', 'FD1', 'Home loan'
  kind       TEXT NOT NULL,                 -- kind id from the market pack (validated by usecase)
  nature      TEXT NOT NULL CHECK (nature IN ('asset','liability')),  -- copied from pack at creation
  class       TEXT NOT NULL CHECK (class IN ('cash','investment','loan','receivable')),  -- copied from pack (D-032, D-047)
  currency    TEXT NOT NULL,                 -- ISO 4217, default = household base (D-009)
  tag_id      TEXT REFERENCES tags(id),      -- one tag (F-3)
  credit_limit INTEGER CHECK (credit_limit IS NULL OR credit_limit > 0),  -- credit cards only, account currency (D-064)
  parent_account_id TEXT REFERENCES accounts(id),        -- brokerage for MF/stock holdings (D-055); one level
  catalogue_item_id TEXT REFERENCES catalogue_items(id), -- NULL = typed by hand / unlinked (D-055)
  archived_at TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
) STRICT;

CREATE INDEX IF NOT EXISTS accounts_profile ON accounts(profile_id);
CREATE INDEX IF NOT EXISTS accounts_parent ON accounts(parent_account_id);
-- account_owners (joint shares) removed by D-031; joint accounts deferred.
-- loan_details: group 5. Check-in values: group 4.

-- ===== Group 3: categories (D-030) =====

CREATE TABLE IF NOT EXISTS categories (       -- seeded from the market pack, user-editable
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL,
  type        TEXT NOT NULL CHECK (type IN ('income','expense')),
  archived_at TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  UNIQUE (name, type)
) STRICT;

-- transactions: moved to group 4 (independent dated rows, D-083)
-- transaction_splits: later, if needed.

-- ===== Group 4: check-ins + transactions (D-031, D-032, D-040) =====
-- Per profile, any date, one per calendar month. First check-in = baseline.
-- spending  = income + (cash+receivable)(opening) - (cash+receivable)(closing) - contributions + loan interest + withdrawals   (D-033, D-035, D-047; cash signed: cards negative; base currency via each check-in's rates)
-- loan interest = sum over loans of (EMI paid - (opening outstanding - closing outstanding))
-- withdrawals   = sum of withdrawal transactions of this check-in (D-035, D-040)
-- negative spending or untracked => warning 'unrecorded withdrawal or income?' (D-035)
-- untracked = spending - loan interest - expense transactions of this check-in (D-040, D-058)

CREATE TABLE IF NOT EXISTS checkins (
  id          TEXT PRIMARY KEY,
  profile_id  TEXT NOT NULL REFERENCES profiles(id),
  checked_on  TEXT NOT NULL,
  month       TEXT GENERATED ALWAYS AS (substr(checked_on,1,7)) STORED,
  note        TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  UNIQUE (profile_id, month)
) STRICT;

CREATE TABLE IF NOT EXISTS checkin_balances (
  checkin_id  TEXT NOT NULL REFERENCES checkins(id) ON DELETE CASCADE,
  account_id  TEXT NOT NULL REFERENCES accounts(id),
  balance     INTEGER NOT NULL,                     -- account currency; amount owed for liabilities
  invested    INTEGER CHECK (invested IS NULL OR invested >= 0),  -- cost basis typed per check-in, assets only; NULL = not tracked (D-064)
  PRIMARY KEY (checkin_id, account_id)
) STRICT;

CREATE TABLE IF NOT EXISTS checkin_income (
  checkin_id  TEXT NOT NULL REFERENCES checkins(id) ON DELETE CASCADE,
  category_id TEXT NOT NULL REFERENCES categories(id),   -- income category (usecase check)
  amount      INTEGER NOT NULL CHECK (amount >= 0),      -- base currency
  PRIMARY KEY (checkin_id, category_id)
) STRICT;

-- Dated entries, several per account (D-084); owned by the check-in, the date is detail, not a key.
CREATE TABLE IF NOT EXISTS checkin_contributions (
  id          TEXT PRIMARY KEY,
  checkin_id  TEXT NOT NULL REFERENCES checkins(id) ON DELETE CASCADE,
  account_id  TEXT NOT NULL REFERENCES accounts(id),     -- class investment or loan (usecase check)
  amount      INTEGER NOT NULL CHECK (amount > 0),       -- that account's currency
  paid_on     TEXT NOT NULL CHECK (paid_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]')  -- usecase: <= the check-in date
) STRICT;
CREATE INDEX IF NOT EXISTS checkin_contributions_checkin ON checkin_contributions(checkin_id);

CREATE TABLE IF NOT EXISTS checkin_fx_rates (
  checkin_id  TEXT NOT NULL REFERENCES checkins(id) ON DELETE CASCADE,
  currency    TEXT NOT NULL,
  rate_micros INTEGER NOT NULL CHECK (rate_micros > 0),  -- 1 unit = rate_micros / 1e6 base units
  PRIMARY KEY (checkin_id, currency)
) STRICT;

-- Dated rows of their own (D-083); a check-in's transactions are those of its profile dated after the
-- previous check-in and up to its own date. NULL account = outside world.
-- Allowed kinds (usecase): expense = own account -> outside (expense category);
--                          withdrawal = own investment/loan account -> own cash account (no category).
-- Income and contributions are check-in lines, never transactions (no double counting).
-- Both sides must be accounts of the profile (or outside).
CREATE TABLE IF NOT EXISTS transactions (
  id              TEXT PRIMARY KEY,
  profile_id      TEXT NOT NULL REFERENCES profiles(id),
  occurred_on     TEXT NOT NULL,                          -- 'YYYY-MM-DD'
  from_account_id TEXT REFERENCES accounts(id),
  to_account_id   TEXT REFERENCES accounts(id),
  from_amount     INTEGER CHECK (from_amount > 0),        -- in from-account currency
  to_amount       INTEGER CHECK (to_amount > 0),          -- in to-account currency
  category_id     TEXT REFERENCES categories(id),
  note            TEXT,
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL,
  CHECK (from_account_id IS NOT NULL OR to_account_id IS NOT NULL),
  CHECK (from_account_id IS NULL OR to_account_id IS NULL OR from_account_id <> to_account_id),
  CHECK ((from_account_id IS NULL) = (from_amount IS NULL)),
  CHECK ((to_account_id IS NULL) = (to_amount IS NULL))
) STRICT;
CREATE INDEX IF NOT EXISTS transactions_profile_date ON transactions(profile_id, occurred_on);

-- ===== Group 5: loans (D-033) =====
-- Interest is derived from check-ins; terms are for projections only (schedule computed on the fly, never stored).
CREATE TABLE IF NOT EXISTS loan_details (           -- 1:1 with accounts where class = 'loan'
  account_id      TEXT PRIMARY KEY REFERENCES accounts(id),
  principal       INTEGER NOT NULL CHECK (principal > 0),        -- sanctioned amount, account currency
  tenure_months   INTEGER NOT NULL CHECK (tenure_months > 0),
  start_on        TEXT NOT NULL,                                 -- first EMI date
  emi             INTEGER NOT NULL CHECK (emi > 0),              -- bank's figure, not recomputed
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
) STRICT;

-- Rate history (D-044). Editing the rate adds a row; rows are never changed. Current rate = latest effective_from.
CREATE TABLE IF NOT EXISTS loan_rates (
  account_id      TEXT NOT NULL REFERENCES accounts(id),
  effective_from  TEXT NOT NULL,                                 -- 'YYYY-MM-DD'
  annual_rate_ppm INTEGER NOT NULL CHECK (annual_rate_ppm >= 0), -- 8.675% = 86750
  created_at      TEXT NOT NULL,
  PRIMARY KEY (account_id, effective_from)
) STRICT;
-- Optional records on an account (D-127): buys/sells, down payment, fee, asset price. Never read into totals.
CREATE TABLE IF NOT EXISTS account_entries (
  id          TEXT PRIMARY KEY,
  account_id  TEXT NOT NULL REFERENCES accounts(id),
  on_date     TEXT,                                              -- 'YYYY-MM-DD'; NULL for asset_price and fee
  type        TEXT NOT NULL CHECK (type IN ('buy','sell','down_payment','fee','asset_price')),
  amount      INTEGER NOT NULL CHECK (amount > 0),               -- minor units
  quantity    INTEGER CHECK (quantity > 0),                      -- x1000: 10 g = 10000
  unit_price  INTEGER CHECK (unit_price > 0),                    -- minor units
  note        TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
) STRICT;
CREATE INDEX IF NOT EXISTS account_entries_account ON account_entries(account_id);

-- Check-in loan balance = principal outstanding after the latest EMI (from the loan statement), not the live balance on the check-in date (D-044).

-- ===== Group 6: goals (D-034) =====
-- Usecase rules: >=1 member; only members' own cash/investment asset accounts can be allocated (no receivable, D-047);
-- one account's share_bp across active goals <= 10000; removing a member removes their allocations.
-- progress = sum(account value at its profile's latest check-in, in base via that check-in's rate, x share); achieved is derived.

CREATE TABLE IF NOT EXISTS goals (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL,
  target_amount INTEGER NOT NULL CHECK (target_amount > 0), -- base currency
  target_on     TEXT,                                       -- optional
  milestone_amount INTEGER CHECK (milestone_amount > 0 AND milestone_amount < target_amount), -- optional, base currency (D-069)
  archived_at   TEXT,
  created_at    TEXT NOT NULL,
  updated_at    TEXT NOT NULL
) STRICT;

CREATE TABLE IF NOT EXISTS goal_members (           -- 1 member = personal, 2+ = shared
  goal_id     TEXT NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
  profile_id  TEXT NOT NULL REFERENCES profiles(id),
  PRIMARY KEY (goal_id, profile_id)
) STRICT;

CREATE TABLE IF NOT EXISTS goal_allocations (
  goal_id     TEXT NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
  account_id  TEXT NOT NULL REFERENCES accounts(id),
  share_bp    INTEGER NOT NULL CHECK (share_bp BETWEEN 1 AND 10000),
  PRIMARY KEY (goal_id, account_id)
) STRICT;
-- ===== Group 7: commitments (D-068) =====
-- A plan, not what was paid. Only active sip (investment account) and debt (loan account) commitments feed the check-in's Contributions.
-- Due in a check-in's month: one-time = due_on; else monthly = always, yearly = due_month. Amount is in the linked account's currency.

CREATE TABLE IF NOT EXISTS commitments (
  id          TEXT PRIMARY KEY,
  profile_id  TEXT NOT NULL REFERENCES profiles(id),
  name        TEXT NOT NULL,
  amount      INTEGER NOT NULL CHECK (amount > 0),
  account_id  TEXT REFERENCES accounts(id),
  due_day     INTEGER NOT NULL CHECK (due_day BETWEEN 1 AND 31),
  payment     TEXT NOT NULL CHECK (payment IN ('fixed','one-time')),
  frequency   TEXT NOT NULL CHECK (frequency IN ('monthly','yearly')),
  due_month   INTEGER CHECK (due_month BETWEEN 1 AND 12),   -- yearly
  due_on      TEXT,                                          -- one-time, 'YYYY-MM'
  autopay     INTEGER NOT NULL CHECK (autopay IN (0,1)),
  type        TEXT NOT NULL CHECK (type IN ('debt','sip','subscription','bills')),
  active      INTEGER NOT NULL CHECK (active IN (0,1)),
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
) STRICT;
CREATE INDEX IF NOT EXISTS commitments_profile ON commitments(profile_id);

-- ===== Group 8: insights (D-130) =====
-- One set of assumptions for the household. Targets in basis points, rates in parts per million.

CREATE TABLE IF NOT EXISTS insight_assumptions (
  key   TEXT PRIMARY KEY,
  value INTEGER NOT NULL
) STRICT;
INSERT OR IGNORE INTO insight_assumptions (key, value) VALUES
  ('emergency_months_min', 6), ('emergency_months_ideal', 12), ('emi_income_max_bp', 3000),
  ('savings_rate_min_bp', 2000), ('debt_assets_max_bp', 4000), ('inflation_ppm', 60000), ('expected_return_ppm', 120000);

-- Accounts Sir picked as the emergency fund; nothing is inferred.
CREATE TABLE IF NOT EXISTS insight_emergency_accounts (
  account_id TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE
) STRICT;

-- Asset class override (D-143): rows per account add up to 10000 (usecase). No rows = resolve from the catalogue and pack.
CREATE TABLE IF NOT EXISTS account_asset_mix (
  account_id  TEXT NOT NULL REFERENCES accounts(id),
  asset_class TEXT NOT NULL CHECK (asset_class IN ('equity','intl_equity','debt','gold','cash')),
  share_bp    INTEGER NOT NULL CHECK (share_bp > 0 AND share_bp <= 10000),
  PRIMARY KEY (account_id, asset_class)
) STRICT;

-- End of P1 schema. F-4 summary is read-only; backups are files.
