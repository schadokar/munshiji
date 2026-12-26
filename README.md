# Munshiji

Munshiji is a local-first app for a household's monthly money check-in. Once a month, each person
types the balance of every account (savings, cards, investments, loans, money lent to friends) and
Munshiji works out where the money went: how much was spent, how much was invested, how much
loan principal was repaid and how much was left in cash. Everything runs on your own computer. The
data is one SQLite file, and nothing is sent anywhere.

Money is entered once a month, not transaction by transaction. That is the whole idea: balances are
easy to read off a statement, and spending can be derived from them.

- One small binary per system (macOS, Windows, Linux) with the web interface built in, or Docker.
- Several people in one household, each with their own profile, accounts and check-ins, and a
  combined Household view.
- Built for India first: rupees with lakh/crore grouping, Indian banks, brokerages and mutual funds
  to pick from, PPF, EPF, NPS, fixed deposits. Other markets are a data file away.
- Loans with the bank's EMI, a rate history, payoff projection and expected-versus-actual outstanding.
- Goals funded by a share of real accounts, so progress follows your balances.
- Backups, restore and CSV export.

## Features

**Snapshot**
- One page for the balance sheet: Cash & bank, Investments (brokerages with their funds and stocks,
  then FD, RD, PPF, EPF, NPS, gold) and Money lent, then Credit cards and Loans. Investments show
  their current value and, where you enter it, what you put in and the gain.
- "Take snapshot" is the monthly form for one profile: balances, income and what you put into
  investments and loans, prefilled from last month. A live panel shows spent, invested, loan
  principal repaid, added to cash and net worth as you type, and checks that the month balances.
- Balances and History tabs; any past snapshot can be edited or deleted. The first one is the
  baseline: balances and net worth, no flows.
- "+ New" on each group adds an account of that kind. Banks, brokerages and mutual funds come from a
  built-in list of Indian names, or you type your own.
- Optional records per account, kept for reference and not added to any total: gold buys (grams,
  price per gram), stock and fund buys and sells (units, price), and a loan's property price, down
  payment and processing fee.

**Dashboard**
- Net worth, assets, liabilities, income, spent and savings rate, each with the change from last
  month. Savings rate is (invested + added to cash) / income; loan principal repaid is not counted.
- "Where the money went": a funnel from income to spending, loan interest, investing, loan principal
  and cash.
- A 12-month net worth trend and goal progress.

**Loans**
- Principal, rate, tenure and your bank's EMI. Interest comes from your statement (EMI paid minus the
  drop in outstanding), so prepayments and rate changes always match.
- Outstanding, share repaid, payoff month, interest still to pay, and a rate history.

**Goals**
- A goal claims a share of real accounts, so progress follows your balances. An account can never be
  promised more than 100% across goals.
- Personal or shared goals, with months left and the amount needed per month.
- A summary card: how much is funded, the monthly amount needed across goals, and what is still
  free to promise.

**Commitments**
- Recurring EMIs, SIPs, subscriptions and bills with a due day, and the total monthly and yearly
  outflow. Fixed SIPs prefill the snapshot.

**Reports**
- Monthly summary over a range of months: income, expenses, bills (EMI and card dues), invested and
  cash left, with percentages of income. Months without a snapshot show as missing, never as zero.
- Account timeline: any account's value, change and contributions at each snapshot; loans also show
  EMI, interest and principal.

**Insights**
- Ratios against targets you can edit: emergency cover in months (from the accounts you pick), EMI
  to income, savings rate and debt to assets.
- Net worth growth month on month and year on year, and CAGR once there are 12 months of snapshots.
- A projection of net worth with the expected month for ₹1, 2, 5 and 10 crore.
- What today's essentials and emergency fund will cost in 5, 10 and 20 years at your inflation rate.

**Household and data**
- Several profiles and logins in one install; the Scope switcher shows the Household or one profile
  on every page.
- Works on phones: a bottom tab bar, full-screen forms and stacked rows below 640px.
- Backup now, automatic daily backups (the last 3 by default), restore with a safety snapshot, and
  CSV export.
- One SQLite file on your machine, no network calls, everything embedded in the binary.

## Quick start

### Install

macOS and Linux:

```
curl -fsSL https://raw.githubusercontent.com/schadokar/munshiji-releases/main/install.sh | sh
```

Windows (PowerShell), for both Intel/AMD (x64) and ARM (arm64) PCs:

```
irm https://raw.githubusercontent.com/schadokar/munshiji-releases/main/install.ps1 | iex
```

The script picks the right build for your PC.

The script downloads the latest release for your system, checks its SHA-256 against
`checksums.txt`, and puts `munshiji` in `~/.local/bin` (macOS, Linux) or
`%LOCALAPPDATA%\Programs\munshiji` (Windows, added to your user PATH). It needs no admin rights and
never starts the app. If `~/.local/bin` is not on your PATH it prints the line to add; it does not
edit your shell profile. Read the script first if you like: `install.sh` and `install.ps1` are at the
top of this repository.

Then run:

```
munshiji
```

Your browser opens at http://127.0.0.1:7070 and asks you to set up the household. `munshiji serve`
does the same.

- **Pin a version.** Set `MUNSHIJI_VERSION` to a release tag, for example
  `curl -fsSL https://raw.githubusercontent.com/schadokar/munshiji-releases/main/install.sh | MUNSHIJI_VERSION=v1.0.0 sh`
  (Windows: `$env:MUNSHIJI_VERSION = 'v1.0.0'` before the `irm` line).
- **Upgrade.** Run the same one-liner again. Your data is not touched. On Windows, close munshiji
  first; the script says so if the program is still running.
- **Uninstall.** Delete the binary (`~/.local/bin/munshiji`, or the `%LOCALAPPDATA%\Programs\munshiji`
  folder and its entry in your user PATH). Your data stays where it is: `~/Library/Application Support/munshiji`
  on macOS, `~/.config/munshiji` on Linux, `%AppData%\munshiji` on Windows. It holds your database
  and backups, so delete it only if you want everything gone.
- **First-run warnings.** Binaries are not code-signed yet. A script download should not trigger
  macOS Gatekeeper, but if macOS or Windows SmartScreen does warn about a file you downloaded by
  hand, that is why.

You can also download an archive from the Releases page, check it against `checksums.txt`, unpack it
and run `./munshiji`. Pick the file for your system:

| System | File |
|---|---|
| macOS, Apple silicon / Intel | `munshiji_<version>_darwin_arm64.tar.gz` / `_darwin_amd64.tar.gz` |
| Windows, x64 / ARM | `munshiji_<version>_windows_amd64.zip` / `_windows_arm64.zip` |
| Linux, x64 / ARM | `munshiji_<version>_linux_amd64.tar.gz` / `_linux_arm64.tar.gz` |

Other commands:

```
munshiji demo                           # sample data on its own database (see above)
munshiji version                        # version, commit and build time
munshiji reset-password <login>         # set a new password for any login (see Security)
```

### Try it with sample data

```
munshiji demo
```

This starts Munshiji on http://127.0.0.1:7071 with a made-up household (two people, ten accounts,
six months of check-ins, a home loan, an SIP and two goals). Sign in as `demo` / `demo1234`. It
uses its own database in a `demo` folder inside your data folder and starts from fresh sample data
every time, so anything you change there is lost on the next start. Your real data is never opened.

### Docker

```
make up      # builds the image and starts it on http://127.0.0.1:7070
make down
```

The container keeps its data in `~/munshiji-data` on the host (set `MUNSHIJI_HOST_DATA` to
change it), mounted at `/data`. To run from source on the same data, stop the container and use
`MUNSHIJI_DATA_DIR=~/munshiji-data go run ./cmd/munshiji serve`; only one can run at a time. The
port is published on 127.0.0.1 only, and the container does not try to open a browser.

### From source

You need Go 1.27 or newer. No C compiler is needed: the SQLite driver is pure Go.

```
make build            # writes bin/munshiji
./bin/munshiji
```

## First run

1. **Set up.** The setup page asks for the market (India, INR) and then for the owner's username
   and password (at least 8 characters). The owner can add other logins later. Setup also creates
   the first profile, named after the owner; rename it in Settings.
2. **Add profiles.** A profile is whose money it is: you, a spouse, a parent. Profiles are not the
   same as logins. Every login sees every profile. Add one in Settings > Profiles. The Scope
   switcher in the top bar picks Household (all profiles) or one profile for every page.
3. **Add accounts.** Open Snapshot and choose "+ Add account", or "+ New" on a group to start with
   that group's kind. An account has a kind, an owner, a currency and an optional tag.
   - Banks, brokerages and mutual funds can be picked from the built-in catalogue, or you can type
     a name by hand (it is then shown as "unlinked").
   - Mutual funds and stocks always sit under a **brokerage** account of the same owner, such as
     Zerodha Coin or Groww. Add the brokerage first. The brokerage's own balance is its unused cash.
   - **Money lent** is an account per borrower ("Lent to Ramesh"); its balance is what is still
     owed to you.
   - **Loans** (home, car, personal, education) ask for the principal, the annual rate, the tenure,
     the first EMI date and the EMI your bank charges. The EMI is suggested from the formula, but
     your bank's figure is what is kept.
   - "Additional details (optional)" in the account form keeps records that are not added to any
     total: gold, stock and fund buys, or a loan's property price, down payment and processing fee.
4. **Take the first snapshot.** Choose "Take snapshot" (on the Snapshot page or the Dashboard),
   pick the profile if there is more than one, and type each account's balance (what you owe, for
   cards and loans). For a loan, enter the principal outstanding after the latest EMI, as printed
   on the loan statement. This first snapshot is the **baseline**: there is nothing to compare with
   yet, so it shows balances and net worth but no spending.
5. **Take a snapshot again next month.** The form is prefilled from the last one, and fixed SIP
   commitments are added for you. Update the balances, enter income, what you put into investments
   and the EMI paid. A live panel shows the numbers as you type, and after saving the Dashboard
   shows the month's flow.

Snapshots are per profile and per month. The History tab on the Snapshot page lists them, and any
past snapshot can be edited or deleted.

## How the numbers work

Munshiji does not ask you to record every purchase. It compares two sets of balances and works out
what must have happened in between.

- **Spent** is derived from balances:
  income + cash before - cash now - money put into investments and loans + loan interest + withdrawals.
  "Cash" means savings and current accounts, cash in hand, brokerage cash, and credit cards counted
  as negative (money owed). **Money lent** counts with cash, so lending money out, or getting it back,
  is not spending, and a written-off loan to a friend shows up as spending.
- **Invested** is what you put into investment accounts this month (SIPs, deposits, PPF).
  Market gains and losses on those accounts change their balance but are not spending or saving.
- **Loan interest** comes from your statement, not from a formula: EMI paid minus how much the
  outstanding balance dropped. It always matches the bank, including prepayments and rate changes.
  A loan's first check-in is its own baseline, with no interest for that period.
- **Loan principal repaid** is the EMI paid minus the interest, and includes prepayments. It is shown
  as its own line, apart from "invested".
- **Added to cash** is how much cash grew or shrank over the period.
- **Untracked** is what was spent but not accounted for by the expenses you listed:
  spent - loan interest - listed expenses. Loan interest is known, so it is never untracked.
  Listing expenses is optional; whatever you do not list simply shows as untracked.
- **Withdrawals** are money moved from an investment or loan account into your own cash (an FD
  maturing, a fund redemption). Record them as a withdrawal on the check-in so they are not read as
  income. Interest and dividends you receive are entered as income lines.

Every month balances out: **income + withdrawals = spent + invested + loan principal repaid + added to
cash**. The check-in's live panel shows this identity and the dashboard funnel draws it. The savings
rate is (invested + added to cash) / income: loan principal repaid is not counted as saving.

**Warnings.** If spending, or untracked, comes out negative, Munshiji shows "unrecorded withdrawal or
income?" instead of a number it cannot explain, and asks you to check a balance or add the missing
withdrawal.

**Other currencies.** An account can be in another currency. The check-in then asks for that
currency's rate in rupees, and each check-in is converted with its own rate. Money is kept as whole
paise (integers), never as floating-point numbers.

## Goals

A goal has a name, a target amount, an optional target month and one or more member profiles (one
member is a personal goal, more make a shared one). It does not hold money of its own. Instead it
claims a **percentage of real accounts**: "50% of this mutual fund and all of that savings account".
Only the members' own cash and investment accounts can be used, and an account's shares across
active goals cannot add up to more than 100%, so the same rupee never funds two goals. The drawer
shows how much of each account is still free while you type.

Progress is the value of those shares at each owner's latest check-in. Each goal shows how much is
left, the months to the target date and what you would need to put in per month, and each member's
contribution. A goal is achieved when progress reaches the target. Archived goals stop counting
against the 100% limit.

## Reports

- **Monthly summary:** for a range of months, the income, spending (tracked, untracked and loan
  interest), investing, loan principal repaid and added to cash, with percentages of income and a
  bar chart. Months in which a profile did not check in are marked as missing, never shown as zero.
- **Account timeline:** pick any account and see its value at each check-in, the change, what you
  contributed, expenses paid from it and withdrawals. Loans show the EMI, interest, principal and the
  rate in effect, the same figures as the Loans page.

The Loans page lists each loan with the outstanding amount and the share repaid, projects the
payoff month and the interest still to pay at the current rate, and compares the outstanding
balance on your statement with what the loan terms predict. Changing the rate adds a new row to the
rate history from a chosen date; old rows are never edited.

## Backup, restore and export

All of this is in Settings > Backup & data, and only the owner can use it.

- **Backup now** downloads one zip: a consistent snapshot of the database (`db.sqlite`), your
  `overlay.yaml` if you have one, and a `manifest.json` with the app, schema and catalogue versions.
- **Automatic backups.** The app checks every hour and, if the newest backup is more than a day old,
  writes a new one to the backup folder (by default `backups/` inside the data folder) and keeps
  the newest N (7 by default). Point the folder at Dropbox, iCloud Drive or Google Drive and you have
  off-machine backups without Munshiji ever touching the network. Files not named like backups are
  never deleted.
- **Restore** replaces all data with a backup after you type `RESTORE`. It first checks the zip, the
  checksum and the schema version (a backup from a newer version is refused), then saves a
  "pre-restore" snapshot of today's data, then swaps the data in a single transaction, so a failure
  leaves your current data untouched. Everyone is signed out afterwards.
- **Export CSV** gives a zip with `transactions.csv` (expenses and withdrawals) and
  `checkin_flows.csv` (balances, income, contributions, FX rates and the computed figures), for a
  date range and a profile or all profiles. Amounts are plain decimals; text that starts with
  `=`, `+`, `-` or `@` is prefixed so spreadsheets do not run it as a formula.

## Security model

Munshiji is meant to run on your own machine and listens on `127.0.0.1` by default. Nothing is
reachable from other computers unless you change `MUNSHIJI_ADDR`, and then you should put it behind
something that provides HTTPS.

- **Logins.** The owner creates logins for other people; there is no open sign-up. Passwords are
  hashed with argon2id. Usernames are lowercase, 3 to 32 characters (a-z, 0-9, dot, dash,
  underscore). Passwords are 8 to 128 characters.
- **Sessions.** A random token in an HttpOnly, SameSite=Strict cookie (Secure when served over TLS).
  Only its hash is stored. Sessions end after 7 days without use, and changing a password ends the
  other sessions.
- **Rate limit.** Five failed logins in a minute for a username block that username for the rest of
  the minute. The count is in memory, so a restart clears it.
- **Owner and members.** Everyone sees every profile and can check in for any of them. Only the owner
  adds, resets and removes logins, and uses Backup & data (download, restore, export).
- **Forgotten owner password.** On the computer running Munshiji, run
  `munshiji reset-password <login>`. It asks for the new password twice (or reads two lines from
  standard input if it is not a terminal) and signs that login out everywhere. Physical access to
  the machine is the trust anchor.
- **Browser protections.** A content security policy that forbids inline scripts and framing, a
  check that state-changing requests come from the same site, and no third-party requests of any
  kind: every script, font and style is embedded in the binary.
- **Not covered.** The login protects the app, not the SQLite file on disk. The database is not
  encrypted; use your operating system's disk encryption.

## Configuration

Environment variables:

| Variable | Default | Meaning |
|---|---|---|
| `MUNSHIJI_DATA_DIR` | `munshiji` inside your user config folder | Where `munshiji.db`, `overlay.yaml` and `backups/` live. Created if missing. |
| `MUNSHIJI_ADDR` | `127.0.0.1:7070` | The address to listen on. |
| `MUNSHIJI_NO_BROWSER` | unset | Set to `1` to stop `serve` from opening the browser (the Docker image sets it). |

The default data folder is `~/Library/Application Support/munshiji` on macOS, `~/.config/munshiji`
on Linux and `%AppData%\munshiji` on Windows. Docker uses `/data`.

### Your own account kinds: `overlay.yaml`

The shipped market pack defines the account kinds. To add your own, or change one, create
`overlay.yaml` in the data folder and restart. Entries with the same `id` replace the shipped kind
(give the full definition); new ids are added; `remove_kinds` hides kinds you never use. Unknown keys
and bad values are rejected with the file, line and field.

```yaml
kinds:
  - id: crypto
    label: Crypto
    nature: asset          # asset | liability
    class: investment      # cash | investment | loan | receivable
  - id: savings            # replaces the shipped "savings" kind
    label: My savings
    nature: asset
    class: cash
    catalogue: bank        # optional: bank | brokerage | mf
remove_kinds: [gold]
```

A kind with `requires_parent: brokerage` (investment kinds only) must sit under a brokerage account.
A kind that existing accounts use cannot be removed, and the app refuses to start with an overlay that
tries.

### Catalogue

The pick-lists of banks, brokerages and mutual funds (only Direct + Growth plans) are built into the
binary. They are updated with each release, never over the network: on start, if the built-in
version is newer than the one in your database, the rows are updated, and funds that disappeared are
marked inactive so accounts already linked to them keep working. Maintainers rebuild the lists with
`make catalogue`, which reads AMFI's NAV file and `catalogue/in/src/`.

## Markets

Munshiji ships one market pack, India: INR, the account kinds above, and the seed income and
expense categories. A pack is a YAML file (`packs/in.yaml`) that names the market, the base currency,
the account kinds with their nature and class, and the starting categories; it is embedded in the
binary and checked when it loads. The market is chosen once at setup and fixed after that. Adding
another country means writing a pack file, a catalogue folder under `catalogue/`, and offering it at
setup; the rest of the code reads kinds and currency from the pack and has no India-specific logic
apart from the rupee formatting.

## Project layout

The code follows clean architecture, split per domain inside each layer. Dependencies point inward:
handlers call use cases, use cases call ports that the repository implements, and models know nothing
about any of them.

```
cmd/munshiji/             the binary: serve (the default), version, reset-password; wires everything together
cmd/uipreview/            preview server for the web UI with dummy data (not part of the product)
internal/models/          money, IDs, Scope, domain types and errors; no dependencies
internal/usecase/         one package per domain, each with its ports (small interfaces)
  auth/ household/ ledger/ checkin/ loan/ goal/ report/ export/ backup/ market/ catalogue/
internal/repository/sqlite/   the SQLite implementation of those ports; sqlc-generated code in db/
internal/adapters/        clock, CSV export, backup folder, market pack YAML reader
internal/handlers/http/   HTTP handlers; view/ holds the page view models and template functions;
                          fixtures/ is the dummy data behind the preview server
web/                      HTML templates and static assets, embedded into the binary
schemas/sqlite/           schema.sql (applied at start) and the sqlc queries
packs/                    the embedded market pack
catalogue/                the embedded bank, brokerage and fund lists
tools/catalogue/          the program that builds those lists from AMFI data
tests/e2egoserver/        end-to-end tests of the real binary over HTTP
tests/install/            tests of install.sh and install.ps1 against a locally built release
```

## Development

```
make test             # go test ./... and go vet ./...
make build            # bin/munshiji with the version taken from the git tag
make cross            # build all six release targets (macOS arm64/amd64, Windows amd64/arm64, Linux amd64/arm64)
make release-local    # the release archives and checksums.txt in dist/, as a dry run
make gen              # regenerate the database code with sqlc
make catalogue        # rebuild the catalogue lists from AMFI's live NAV file
make install-test     # install.sh against a locally built release
make e2e              # the Playwright browser tests, when tests/e2e exists
make up / make down   # Docker compose
```

- **Database code.** Queries live in `schemas/sqlite/queries/*.sql`. After changing them or
  `schema.sql`, run `make gen` (sqlc runs as a Go tool, so there is nothing to install) and commit the
  generated files.
- **Tests.** Money and formulas have table tests with fixtures that are round multiples of Rs 100,
  worked out by hand (the "Shubham's February" household). Use cases are tested against a real SQLite
  file, and the HTTP handlers with `httptest` and goquery on top of it. `tests/e2egoserver` builds the
  real binary, starts it on a free port with a temporary data folder and drives it over HTTP:
  setup, accounts, two check-ins, goal, reports, backup, restore, the login lockout and the refusal of
  a newer backup. A Playwright suite in `tests/e2e` (`make e2e`) covers the pages in Chromium, Firefox and WebKit.
- **UI preview.** `go run ./cmd/uipreview` serves every page from dummy data on
  http://127.0.0.1:7071 with a fake sign-in (add `-fresh` to see the setup flow). It is how the pages
  were designed and styled without a database.
- **Releases.** Pushing a tag like `v0.1.0` builds the six binaries with `CGO_ENABLED=0`, packs
  them with a checksums file and attaches them to a GitHub Release. The version comes from the git
  tag.

## Design decisions and trade-offs

- **A monthly check-in instead of a daily ledger.** Balances are the truth; flows are derived. It
  takes about ten minutes a month and survives missed days, but spending is only as detailed as the
  expenses you list, and there are no mid-month entries.
- **SQLite, with Postgres-portable rules.** One file is the simplest thing that can be backed up and
  moved. The schema avoids SQLite-only tricks (text IDs, integer money, no case-insensitive collation,
  archive instead of delete) and all queries are plain SQL through sqlc, so a Postgres repository
  would replace one package.
- **Integer money.** Amounts are int64 paise. Currency conversion and percentages use integer
  arithmetic with explicit rounding (half away from zero).
- **Server-rendered pages with HTMX instead of a single-page app.** Go templates produce the HTML;
  HTMX handles the live check-in panel and the drawers; ECharts draws the charts. There is no build
  step and no JavaScript framework, and the whole UI is embedded in the binary.
- **Everything embedded.** The schema, templates, scripts, fonts, market pack and catalogue are in
  the binary, so it works offline and a release is a single file.
- **Interfaces only at the seams.** Ports exist where a second implementation is expected or a test
  needs a fake (stores, the clock, the market pack source, the exporter), defined by the code that
  uses them. Nothing else is abstracted.
- **Archive, never delete.** Profiles, accounts, tags, categories and goals are archived so history
  stays intact and comes back if unarchived. Archived profiles drop out of the Household view.
- **Localhost first.** The default is a single user machine with a login as a gate, not a hosted
  service.

## Known limits and future work

- No joint accounts: each account has one owner profile.
- No stocks catalogue (stock names are typed by hand) and no price or NAV sync; balances are what
  you enter.
- No bank logos, budgets, reminders or tax reports.
- No receipts or statement import.
- Database migrations are not numbered yet; the schema is one file applied at start. Restoring a
  backup made with an older schema will need a migration step once the first schema change ships.
- Releases are not code-signed.
- Only the India market pack exists.
- The licence has not been chosen yet. Until a licence file is added, all rights are reserved.

## Why Go

One statically linked binary per operating system, built from one command with no C compiler thanks
to a pure-Go SQLite driver, with the web interface embedded: that is the install story, and Go makes it
cheap. The standard library covers the web server, templates, CSV, zip and testing, so the
dependency list is short: the SQLite driver, a YAML parser, argon2, ULIDs and a terminal-password
helper. The cost is some verbose domain code, which the architecture keeps in small, separately
tested packages.
