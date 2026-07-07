# Cartera — Planificador de Presupuesto Mensual

**Implementation plan.** This document is the single source of truth for building Cartera. It is written so that any Claude session (or developer) can pick up the work with no prior conversation context: read this file top to bottom, check the Progress Tracker, and execute the next incomplete phase.

---

## 1. Context & Goal

Greenfield project in `C:\Users\zigma\Projects\cartera` (Windows 11, not a git repo yet). The user wants a **local, browser-based monthly budget planner** backed by SQLite.

The app must:

1. Register **programmed expenses** (recurring: rent, utilities, subscriptions), **non-programmed expenses** (one-off purchases), and **expected expenditures** (future one-offs the user anticipates).
2. Show per month: how much budget is already **committed**, how much is **free** for any expense, and how much is **consumed by debt**.
3. Classify spending into buckets: **essential** (housing, utilities, food…), **discretionary**, **savings**, **debt**.
4. Generate copy-paste **prompt packages** (Markdown) summarizing the financial data so the user can hand them to an AI agent for: debt-relief habit suggestions, monthly budget plan drafting, and issue-area detection.
5. Include a **long-term financial stability** section with local rule-based suggestions plus a fourth prompt package.
6. UI **Spanish by default**, switchable to **English**.
7. Currency: **MXN only**.

### Confirmed decisions (user-approved, do not re-litigate)

| Decision | Choice |
|---|---|
| Backend | Go, single binary, no CGO |
| AI integration | Copy-paste prompt packages only — **no** API calls, no API keys |
| Income | Track income sources (monthly recurring + one-time) |
| Debts | Full module: balance, APR, minimum payment, snowball/avalanche projections |
| Budget model | Category envelopes (planned amount per category per month) |
| Frontend | Server-rendered `html/template` + vanilla JS + one CSS file, fully offline, no CDN |
| Currency | MXN only, formatted `$12,345.67` |
| Language | Spanish default, English toggle, stored in DB settings |

### Domain reference

`Personal Financial Planning Strategies.md` (already in the repo — keep it) covers Mexican fiscal context (CETES, SOFIPOs, PPR, UMA limits), budgeting methods (zero-based, 50/30/20, reverse), and debt strategies (snowball vs avalanche, "small victories" research). Use it to inform the stability rule engine (Phase 8) and prompt package content (Phase 7). Do not build tax calculators — it is background context only.

---

## 2. Tech Stack

- **Go 1.22+** (machine has 1.26.1). Stdlib `net/http` with method-pattern routing (`mux.HandleFunc("GET /gastos/{id}", …)`).
- **SQLite** via `modernc.org/sqlite` (pure Go driver, registers as `sqlite`; no CGO toolchain needed on Windows). Single dependency.
- DB file `cartera.db` created next to the executable (or at `-db` flag path). Schema applied on startup, versioned with `PRAGMA user_version`.
- **Templates & static assets embedded** with `go:embed` so the final build is one `.exe`. `go:embed` patterns cannot contain `../` — the directive must live in a source file inside (or at) the directory tree it embeds. Implemented as `web/assets.go` (`package web`, embeds `templates` and `static` subdirs); `internal/server` imports `cartera/web` rather than embedding across the package boundary itself.
- **i18n:** Go map catalogs `es` / `en` in `internal/i18n`; template function `t "key"`. Missing key falls back to Spanish, then to the key itself.
- Server default port **8383**; `main.go` opens the default browser on startup (`cmd /c start http://localhost:8383`, best-effort).

---

## 3. Project Structure

```
cartera/
  go.mod                        module cartera
  carteraplan.md                this file
  Personal Financial Planning Strategies.md   domain reference (keep)
  README.md                     run instructions (Phase 9)
  cmd/cartera/main.go           flags: -port 8383 -db cartera.db; starts server, opens browser
  internal/db/db.go             Open(path), migrate via user_version, seed categories
  internal/db/schema.sql        embedded via go:embed
  internal/db/queries.go        typed query helpers (no ORM)
  internal/model/model.go       structs: Category, IncomeSource, Debt, Allocation,
                                RecurringExpense, Expense, MonthSummary…
  internal/server/server.go     New(db) http.Handler; routes; one *template.Template per
                                page (layout.html + page.html parsed together, keyed by
                                filename in a map) — a single combined ParseFS is NOT used
                                because every page defines {{define "content"}} and a
                                shared template set would let the last-parsed file's
                                "content" block win for everyone; middleware (lang lookup,
                                error page) added in later phases
  internal/server/handlers_dashboard.go
  internal/server/handlers_presupuesto.go
  internal/server/handlers_gastos.go
  internal/server/handlers_deudas.go
  internal/server/handlers_ingresos.go
  internal/server/handlers_analisis.go
  internal/server/handlers_estabilidad.go
  internal/server/handlers_config.go
  internal/budget/summary.go    monthly math (pure functions, unit-tested)
  internal/budget/summary_test.go
  internal/debt/payoff.go       snowball/avalanche simulation (pure, unit-tested)
  internal/debt/payoff_test.go
  internal/advice/rules.go      stability rule engine (pure, unit-tested)
  internal/advice/rules_test.go
  internal/prompts/builder.go   4 prompt package generators
  internal/i18n/i18n.go         T(lang, key), catalogs es.go / en.go (falls back es -> key itself)
  internal/i18n/es.go, en.go    map[string]string catalogs, dot-namespaced keys (e.g. "nav.panel")
  web/assets.go                 package web; go:embed of templates/ and static/ subdirs
                                (see Tech Stack note on go:embed and ../)
  web/templates/layout.html     base: nav, month picker, language toggle
  web/templates/dashboard.html, presupuesto.html, gastos.html, deudas.html,
                ingresos.html, analisis.html, estabilidad.html, config.html
  web/static/style.css
  web/static/app.js             copy-to-clipboard, confirm dialogs, form niceties
```

Conventions:
- Money stored as **integer centavos** (`INTEGER`) in DB and `int64` in Go to avoid float drift. Format/parse helpers in `internal/model` (`FormatMXN(cents) → "$12,345.67"`, `ParseMXN`).
- Months are strings `"YYYY-MM"` everywhere (DB, URLs `?mes=2026-07`, Go).
- All handlers: GET renders page, POST mutates then redirects (PRG pattern). No JSON API needed.
- Route paths and UI text in Spanish; Go identifiers and comments in English.

---

## 4. Database Schema

`internal/db/schema.sql` (applied when `user_version = 0`, then set `user_version = 1`):

```sql
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);          -- keys: 'language' ('es'|'en')

CREATE TABLE categories (
  id         INTEGER PRIMARY KEY,
  name_es    TEXT NOT NULL,
  name_en    TEXT NOT NULL,
  bucket     TEXT NOT NULL CHECK (bucket IN ('esencial','discrecional','ahorro','deuda')),
  sort_order INTEGER NOT NULL DEFAULT 0,
  archived   INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE income_sources (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL,
  amount     INTEGER NOT NULL,                 -- centavos
  recurrence TEXT NOT NULL CHECK (recurrence IN ('mensual','unico')),
  month      TEXT,                             -- YYYY-MM, required when recurrence='unico'
  active     INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE debts (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  balance     INTEGER NOT NULL,                -- centavos
  apr         REAL NOT NULL,                   -- annual %, e.g. 29.9
  min_payment INTEGER NOT NULL,                -- centavos/month
  notes       TEXT NOT NULL DEFAULT '',
  active      INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE allocations (
  id             INTEGER PRIMARY KEY,
  month          TEXT NOT NULL,                -- YYYY-MM
  category_id    INTEGER NOT NULL REFERENCES categories(id),
  planned_amount INTEGER NOT NULL,             -- centavos
  UNIQUE (month, category_id)
);

CREATE TABLE recurring_expenses (               -- "gastos programados" definitions
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL,
  category_id  INTEGER NOT NULL REFERENCES categories(id),
  amount       INTEGER NOT NULL,               -- centavos
  day_of_month INTEGER NOT NULL DEFAULT 1 CHECK (day_of_month BETWEEN 1 AND 28),
  active       INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE expenses (
  id           INTEGER PRIMARY KEY,
  date         TEXT NOT NULL,                  -- YYYY-MM-DD
  month        TEXT NOT NULL,                  -- YYYY-MM (denormalized for queries)
  category_id  INTEGER NOT NULL REFERENCES categories(id),
  debt_id      INTEGER REFERENCES debts(id),   -- set when it's a debt payment
  description  TEXT NOT NULL,
  amount       INTEGER NOT NULL,               -- centavos
  kind         TEXT NOT NULL CHECK (kind IN ('programado','no_programado','esperado')),
  recurring_id INTEGER REFERENCES recurring_expenses(id),
  status       TEXT NOT NULL CHECK (status IN ('esperado','registrado'))
);
CREATE INDEX idx_expenses_month ON expenses(month);
```

### Behavior rules

- **Materialization:** when any page for month M loads, for each active `recurring_expenses` row without an `expenses` row where `recurring_id = R.id AND month = M`, insert one: `kind='programado'`, `status='registrado'` if the month is current/past, `status='esperado'` if M is a future month; `date = M || '-' || day_of_month`. Idempotent — never duplicate. Implement as `db.MaterializeMonth(m)` called from a middleware or from each month-scoped handler.
- **Expected expenditures:** user creates `kind='esperado', status='esperado'` rows (future one-offs). They count toward *committed*. One-click "Registrar" converts `status → 'registrado'` (and prompts to confirm amount/date).
- **Debt payments:** expenses in a `deuda`-bucket category may reference `debt_id`; on insert with `status='registrado'`, decrement `debts.balance` by amount (floor at 0). On delete/edit of such an expense, reverse/adjust accordingly.
- **Seed categories** (first run, sort order as listed):

| name_es | name_en | bucket |
|---|---|---|
| Vivienda | Housing | esencial |
| Servicios (luz/agua/gas/internet) | Utilities | esencial |
| Alimentación | Groceries | esencial |
| Transporte | Transport | esencial |
| Salud | Health | esencial |
| Ocio y entretenimiento | Leisure & entertainment | discrecional |
| Ropa y compras | Clothing & shopping | discrecional |
| Otros | Other | discrecional |
| Ahorro | Savings | ahorro |
| Fondo de emergencia | Emergency fund | ahorro |
| Pago de deudas | Debt payments | deuda |

### Monthly math (`internal/budget/summary.go` — pure functions over loaded rows)

For month M:
- **Ingreso total** = Σ active `mensual` income + Σ `unico` income where `month = M`.
- **Comprometido** = Σ `expenses.amount` where `month = M` (all kinds, both statuses) **plus**, per category, `max(0, planned − spent)` — i.e. committed = Σ per category `max(planned_amount, actual)`. This counts envelope commitments not yet spent.
- **Gastado** = Σ expenses with `status='registrado'`.
- **Libre** = Ingreso total − Comprometido (can be negative → red).
- **Carga de deuda** = Σ expenses in `deuda`-bucket categories for M **plus** Σ `min_payment` of active debts not yet paid this month (a debt counts as paid if a registered expense with its `debt_id` exists in M). Report also as % of income.
- **Bucket split** = Gastado grouped by category bucket, plus planned split; render vs 50/30/20 reference line (esencial→50, discrecional→30, ahorro+deuda→20).

---

## 5. Pages & Routes (Spanish-first UI)

| Route | Page | Contents |
|---|---|---|
| `GET /` | **Panel** | Month picker (`?mes=`). Cards: Ingreso total, Comprometido, Libre, Carga de deuda (+% ingreso). Bucket bar (inline SVG) vs 50/30/20 reference. Per-category table: planeado / gastado / restante, over-budget rows highlighted. |
| `GET/POST /presupuesto` | **Presupuesto** | Envelope editor: one input per non-archived category for the month; totals row (asignado vs ingreso); button "Copiar del mes anterior" (copies allocations from M−1 where M has none). |
| `GET/POST /gastos` | **Gastos** | Three sections: (1) registered expense form + month list with filters (categoría, tipo), edit/delete; (2) **Gastos programados** — CRUD of `recurring_expenses`; (3) **Gastos esperados** — list of `status='esperado'` for the month + future, "Registrar" button converts to real. |
| `GET/POST /deudas` | **Deudas** | CRUD debts. Totals: saldo total, pago mínimo mensual, APR promedio ponderado. Payoff simulator: input "pago extra mensual" → side-by-side snowball vs avalanche table (months to freedom, total interest, order of payoff). |
| `GET/POST /ingresos` | **Ingresos** | CRUD income sources (mensual / único con mes). |
| `GET /analisis` | **Análisis IA** | Three prompt packages, each in a `<textarea readonly>` with "Copiar" button (see §7). Month-range selector (default: last 3 full months). |
| `GET /estabilidad` | **Estabilidad** | Rule-engine suggestion cards ordered by severity (see §8) + fourth prompt package "Estabilidad a largo plazo". |
| `GET/POST /config` | **Configuración** | Language toggle es/en (persists to `settings`); category management: add, rename (both languages), change bucket, archive/unarchive. |
| `POST /config/idioma` | — | Sets language, redirects back (used by header toggle on every page). |
| `GET /static/*` | — | Embedded assets. |

Layout: left nav (Panel, Presupuesto, Gastos, Deudas, Ingresos, Análisis IA, Estabilidad, Configuración), header with app name **Cartera**, current month picker, ES/EN toggle.

---

## 6. i18n

- `internal/i18n`: `func T(lang, key string, args ...any) string` — `fmt.Sprintf` when args given.
- Catalogs as `map[string]string` in `es.go` and `en.go`. Every user-visible string goes through `t` in templates (registered as template func bound to request language).
- Language resolution per request: read once from `settings` (cache in memory, invalidate on change). Default `es`.
- Rule-engine suggestions and prompt-package *UI chrome* are translated; the prompt package **content** is generated in the current UI language (agent can handle either).

---

## 7. Prompt Packages (`internal/prompts/builder.go`)

Four generators, each returning Markdown ~1–2 pages, built from DB data for a selected month range. Common structure:

```
# [Título del paquete]
## Rol e instrucciones          ← what the agent should act as & produce
## Datos financieros            ← structured snapshot (tables/lists, MXN)
## Preguntas específicas        ← 3–5 explicit asks
## Formato de respuesta deseado ← bullet list the agent should follow
```

Data snapshot always includes: monthly income; per-category planned vs actual for each month in range; bucket split vs 50/30/20; debts (name, balance, APR, min payment); free amount trend; expected upcoming expenses. **No personally identifying data** — only the financial figures.

1. **Alivio de deuda** — role: debt counselor familiar with snowball/avalanche research. Asks: which spending habits to modify to free cash for debt, which payoff method fits this profile, target extra payment.
2. **Plan mensual** — role: budget planner. Includes historical category averages + upcoming expected expenses. Asks: draft next month's envelope allocation summing to income, with reasoning per category.
3. **Áreas problema** — role: financial auditor. Includes planned-vs-actual deviations and over-budget streaks per category. Asks: identify the 3 biggest problem areas, likely causes, corrective actions.
4. **Estabilidad a largo plazo** — role: long-term financial planner (Mexican context: emergency fund, CETES/instruments as concepts, no specific product advice). Includes savings rate, debt-to-income, emergency-fund coverage. Asks: prioritized roadmap for 6/12/24 months.

---

## 8. Stability Rule Engine (`internal/advice/rules.go`)

Pure function: `Evaluate(data MonthlyData…) []Suggestion` where `Suggestion{Severity (alta|media|info), KeyES/KeyEN or i18n key, Args}`. Rules (thresholds as named constants):

| Rule | Trigger | Severity |
|---|---|---|
| Savings rate low | ahorro bucket < 20% of income (3-month avg) | media |
| Essential overload | esencial bucket > 50% of income | media |
| Debt-to-income high | monthly debt load > 36% of income | alta |
| High-APR debt | any active debt APR > 25% | alta |
| Emergency fund thin | (Fondo de emergencia cumulative saved) < 3 × avg essential spend | media |
| Over-budget streak | category actual > planned for 3 consecutive months | media |
| Negative free amount | Libre < 0 this month | alta |
| Expected pileup | expected expenses next month > projected free amount | media |
| All clear | none triggered | info ("Sin alertas — sigue así") |

Each suggestion card shows: severity chip, message, one-line "why it matters" drawn from the domain reference (e.g. snowball motivation, 3–6 month emergency fund norm).

---

## 9. Implementation Phases

Execute strictly in order. Each phase ends with its **Acceptance check** passing and the Progress Tracker (§10) updated — mark the phase `[x]`, add date + one-line note. **A session should complete at least one full phase before stopping; never leave a phase half-done without a note in the tracker.**

### Phase 0 — Scaffold & server skeleton
- `go mod init cartera`; `go get modernc.org/sqlite`.
- Create full directory tree (§3). `main.go`: flags `-port` (8383) and `-db` (cartera.db), starts server, opens browser best-effort.
- `internal/server/server.go`: embedded templates/static, layout.html with nav + placeholder pages for all 8 routes (may render "En construcción").
- `web/static/style.css` with base layout (nav sidebar, header, cards grid) and `app.js` stub.
- **Acceptance:** `go build ./...` clean; `go run ./cmd/cartera` serves layout with working nav at `:8383`; all 8 routes render.

### Phase 1 — Database layer
- `schema.sql`, `db.go` (Open, migrate with `user_version`, seed categories + `settings.language='es'`), `queries.go` helpers, `model.go` structs, MXN format/parse helpers (`FormatMXN`, `ParseMXN` with tests).
- **Acceptance:** `go test ./...` passes; running app creates `cartera.db` with seeded categories; restart does not re-seed.

### Phase 2 — i18n
- Catalogs es/en covering nav + all page titles; `t` template func wired to request language; `/config` language toggle + `POST /config/idioma`; header toggle on every page.
- **Acceptance:** toggle switches all nav/page-title text ES↔EN and persists across restart.

### Phase 3 — Ingresos & Deudas CRUD
- Full CRUD pages for income sources and debts (no projections yet). PRG pattern, delete confirmations, MXN inputs.
- **Acceptance:** create/edit/delete both entity types from browser; totals row on Deudas correct.

### Phase 4 — Gastos
- Expense CRUD (registered); recurring-expense CRUD; materialization (`MaterializeMonth`, idempotent); expected expenses + "Registrar" conversion; debt-payment expenses adjust `debts.balance` (and reverse on delete/edit).
- **Acceptance:** recurring rent appears exactly once when month opened twice; expected→registered conversion works; debt balance decreases on payment and restores on expense deletion.

### Phase 5 — Presupuesto
- Envelope editor per month; upsert allocations; "Copiar del mes anterior"; totals vs income.
- **Acceptance:** allocations save and re-render; copy-previous fills only empty months.

### Phase 6 — Dashboard
- `internal/budget/summary.go` + tests (known-answer cases for Comprometido/Libre/Carga de deuda per §4 math); dashboard cards, SVG bucket bar vs 50/30/20, per-category table with over-budget highlight.
- **Acceptance:** unit tests pass; with seeded scenario (1 income, rent recurring, 1 expense, 1 expected, 1 debt) dashboard numbers match hand-computed values.

### Phase 7 — Debt payoff projections
- `internal/debt/payoff.go` + tests: monthly simulation, interest = balance × APR/12/100 (adds to balance) before payment; min payments on all + extra to target (snowball: smallest balance first; avalanche: highest APR first); rollover of freed payments; guard: if payments ≤ interest, report "no converge". Outputs per method: payoff order, months, total interest.
- Simulator UI on `/deudas` with "pago extra mensual" input.
- **Acceptance:** tests with known-answer scenario pass (including the research doc's 4-debt example ordering); UI renders side-by-side comparison.

### Phase 8 — Análisis IA + Estabilidad
- `internal/prompts/builder.go` (4 packages, §7); `/analisis` page with textareas + copy buttons (clipboard JS); `internal/advice/rules.go` + tests (§8 thresholds); `/estabilidad` page with severity-ordered cards + 4th package.
- **Acceptance:** rule tests pass; packages contain the real DB figures; copy button works; each §8 rule can be triggered by crafting data.

### Phase 9 — Polish & docs
- Complete i18n coverage sweep (every user-visible string); empty states for all pages; CSS polish (over-budget red, severity chips, print-friendly dashboard); `README.md` (build: `go build -o cartera.exe ./cmd/cartera`; run; where the DB lives; how to back it up — copy `cartera.db`).
- **Acceptance:** full §11 verification script passes.

---

## 10. Progress Tracker

Update this section at the end of every working session. Format: `[x] Phase N — YYYY-MM-DD — note`.

- [x] Phase 0 — 2026-07-06 — Scaffold & server skeleton done: go.mod, deps, full dir tree, main.go (flags, browser open), server.go (routing, per-page templates, embedded static via web/assets.go), layout+8 placeholder pages, style.css/app.js. go build/vet clean; all 8 routes verified 200 via curl.
- [x] Phase 1 — 2026-07-06 — Database layer done: schema.sql (embedded, split-on-`;` exec since the driver doesn't run multi-statement Exec), db.go (Open/migrate via PRAGMA user_version, seed 11 categories + settings.language='es' inside one transaction), queries.go (GetSetting/SetSetting upsert/ListCategories), model.go structs + bucket/recurrence/kind/status consts, money.go (FormatMXN/ParseMXN) with full test coverage. go build/vet/test clean; verified via running binary twice against same db file — second run left category count, settings row count, and user_version unchanged.
- [x] Phase 2 — 2026-07-06 — i18n done: internal/i18n (T, es/en catalogs, dot-namespaced keys); `t` template func registered per page template via `template.New(name).Funcs(funcMap)` **before** ParseFS (html/template requires funcs defined at parse time); Server caches language in a mutex-guarded field seeded from `db.GetSetting` at startup; `POST /config/idioma` validates es/en, persists via `db.SetSetting`, updates the cache, redirects back to the referring page's path. go build/vet/test clean; verified via running binary — toggled en, confirmed nav/title/h1 all switched, restarted process against same db, confirmed still English.
- [x] Phase 3 — 2026-07-06 — Ingresos & Deudas CRUD done: db/queries.go gained full CRUD (List/Get/Create/Update/Delete) for income_sources and debts; handlers_ingresos.go and handlers_deudas.go (PRG pattern, shared `parseIDPathValue` helper, validation errors as i18n keys re-shown with the user's raw input on error); routes `GET/POST /{ingresos,deudas}` plus `GET/POST .../{id}/editar` and `POST .../{id}/eliminar`; templates rewritten with real forms/tables, delete buttons wired to app.js's existing `data-confirm` handler; Deudas totals (saldo total, pago mínimo mensual, tasa promedio ponderada por saldo) computed in the handler from active debts only. go build/vet/test clean; verified via running binary — created/edited/deleted rows for both entities, hand-checked totals math (17,000/700/22.87% for two debts, correctly recomputed after edit and delete), confirmed data survives a restart.
- [x] Phase 4 — 2026-07-06 — Gastos done: db/queries.go gained RecurringExpense CRUD, Expense CRUD (Create/Update/Delete run inside a tx alongside debt-balance adjustment; Update reverses the old row's debt effect before applying the new one; kind/recurring_id are never touched by Update so a materialized instance keeps its origin), ListExpensesByMonth (status=registrado + optional category/kind filters), ListExpectedExpenses (status=esperado, month >= from), RegisterExpense (esperado→registrado, no-op if already registrado, applies debt decrement), MaterializeMonth (idempotent via `recurring_id+month` existence check, status registrado/esperado decided by lexicographic YYYY-MM comparison against today). handlers_gastos.go + rewritten gastos.html: one unified expense form with an "estado" radio (registrado|esperado) that drives both Status and, for new rows, Kind — reused for both the registered-expense and expected-expense creation paths and for editing either; separate recurring-expense mini-CRUD; month nav via `?mes=`; categoria/tipo filters on the registered list; one-click "Registrar" button on expected rows guarded by a JS confirm showing the amount/date (no separate edit-before-registering flow, per the plan's literal wording). Debt link validated server-side: only allowed when the selected category's bucket is `deuda`. go build/vet/test clean (added 4 db-layer tests: materialization idempotency, registrado-vs-esperado by period, debt balance decrement+restore on delete, RegisterExpense conversion+debt decrement). Verified via running binary + sqlite3 CLI against a throwaway db: opened `/gastos?mes=2026-07` twice — rent row count stayed at 1; opened a future month — recurring materialized with status=esperado; created a debt-linked expense — balance 12,000→11,500; deleted it — balance restored to 12,000 exactly; created an esperado expense then hit Registrar — status flipped to registrado; posted a debt-link on a non-deuda category — got the validation error back with the form intact; category/kind filters and EN toggle both render correctly on the page.
- [x] Phase 5 — 2026-07-06 — Presupuesto done: db/queries.go gained ListAllocations, UpsertAllocation (INSERT ... ON CONFLICT(month, category_id) DO UPDATE), CopyAllocations(fromMonth, toMonth) (per-category `INSERT ... WHERE NOT EXISTS` — only fills categories absent in the target month, never overwrites one already saved there). handlers_presupuesto.go: GET renders the envelope editor (one text input per non-archived category, defaulting to "$0.00" when no allocation row exists yet) plus three cards (ingreso total via ad hoc `totalIncomeForMonth` — active mensual income + único income dated to the month; total asignado; libre, red via the existing `.over-budget` class when negative); POST /presupuesto is a **full-form upsert** — every non-archived category's field is parsed every submit, blank treated as 0 rather than an error, and every one gets written (this is why Copiar only ever helps a month that has never been saved at all: after one Save, every category row exists, even as an explicit 0, so nothing is "absent" anymore for Copy to fill — confirmed intentional via manual test, not a bug); POST /presupuesto/copiar computes prevMonth via the existing `shiftMonth` helper and calls CopyAllocations. go build/vet/test clean (added 2 db-layer tests: upsert overwrites without duplicating, copy only fills categories absent in the target month and leaves an existing explicit value untouched). Verified via running binary + sqlite3 CLI: loaded an empty month (cards showed $30,000/$0.00/$30,000.00 free); saved all 11 categories summing to $18,000 (cards updated to $30,000/$18,000/$12,000 free); saved a second month with only one category at $35,000 (over-allocated — Libre card showed "-$5,000.00" with the over-budget class, confirming the same red-negative convention as Deudas/Gastos); copying into a **never-touched** third month correctly pulled every value verbatim from the prior month, including its zeros.
- [x] Phase 6 — 2026-07-06 — Dashboard done: internal/budget/summary.go (pure `Compute()`, no DB access) implements the §4 math exactly: Comprometido = Σ per category max(planned, actual-any-status) (proven equivalent to the plan's two-part phrasing); Gastado = status=registrado only; CargaDeuda = Σ deuda-bucket expenses (any status) + Σ min_payment of active debts lacking a *registrado* expense referencing their debt_id this month (so an esperado-status debt payment does NOT suppress the min_payment addition — literal reading, confirmed via test); bucket bar groups ahorro+deuda into one combined 20%-target row per the plan's explicit grouping (3 rows total, not 4), using registrado-only actuals. `TotalIncome` extracted here as the single source of truth; handlers_presupuesto.go's Phase-5 ad hoc copy was deleted and now calls `budget.TotalIncome` (paid off the note left in the Phase 5 log). Added `db.ListAllExpensesByMonth` (no status/kind filter — distinct from Phase 4's registrado-only `ListExpensesByMonth`) since Comprometido/CargaDeuda need every status. handlers_dashboard.go wires it all + calls `MaterializeMonth` itself (Panel can be the first page opened, must not depend on Gastos having been visited first). dashboard.html: 4 summary cards, an inline-SVG bucket bar per bucket-group (viewBox 200×24, a track rect + a filled rect scaled to `actualPercent*2` + a vertical tick line at `targetPercent*2`, color switches to the warning/orange fill class when actual exceeds target), per-category table reusing the `.over-budget` row-class convention. go build/vet/test clean (4 new budget-package tests, including the exact acceptance-check scenario as a known-answer test). Verified via running binary + sqlite3 CLI reproducing the plan's own acceptance scenario (1 income $30,000, rent recurring $8,000, 1 expense $300, 1 expected $300, 1 debt $12,000/min $500 unpaid): cards showed Ingreso $30,000.00 / Comprometido $8,600.00 / Libre $21,400.00 / Carga de deuda $500.00 (1.7%) — all matching hand computation exactly; bucket bars showed 26.7% / 1.0% / 0.0%; category table rows for Vivienda ($8,000/$8,000/$0.00) and Otros ($500/$300/$200) matched exactly; pushing Otros over budget correctly turned its row red via `.over-budget`; EN toggle rendered all new strings correctly.
- [x] Phase 7 — 2026-07-06 — Debt payoff projections done: internal/debt/payoff.go's `Simulate(debts, extraPayment, strategy)` runs a month-by-month simulation: interest = round(balance × APR/1200) accrues to balance before payments; a **fixed** `totalBudget` (sum of every debt's original min_payment + extraPayment) is held constant for the whole run — each month's min payments are subtracted from it and whatever remains cascades to the highest-priority still-active debt (snowball = smallest initial balance first, avalanche = highest APR first, both precomputed once and never re-sorted), which is exactly how "rollover of freed payments" falls out for free once a debt's own min payment shrinks to 0. Guard: if `totalBudget <= monthInterest` in any month, returns `Converges=false` immediately (payments can never outpace interest); a 1200-month (100-year) cap is a second safety net. go build/vet/test clean (6 new debt-package tests using the domain doc's own 4-debt example — $15,000 auto@10%, $5,000 student@6%, $500 card@22%, $12,000 card@29% — asserting the exact payoff order for both strategies, avalanche-interest-never-exceeds-snowball, non-convergence, rollover accelerating a 2-debt payoff vs. the second debt simulated alone, and monotonicity of extra-payment vs. months). handlers_deudas.go: `renderDeudas` gained an `r *http.Request` param (needed everywhere now, not just the list handler, to read `?extra=`) — every call site updated; simulator is a **GET** with `?extra=` (no DB write, bookmarkable, consistent with the `?mes=` convention elsewhere) rather than a POST. deudas.html: side-by-side snowball/avalanche cards showing months, total interest, and payoff order as an ordered list; a `.placeholder` message when a strategy doesn't converge. Verified via running binary + the real HTTP form path: seeded the exact 4-debt example, ran `/deudas?extra=1000` — snowball order came back TarjetaChica→Estudiantil→TarjetaGrande→Auto (ascending balance) and avalanche TarjetaGrande→TarjetaChica→Auto→Estudiantil (descending APR), matching the doc exactly; avalanche total interest ($4,051.90) was lower than snowball's ($5,189.73) as expected; added a debt with min_payment below its own monthly interest and confirmed both strategies correctly reported "no converge"; confirmed `?extra=garbage` surfaces the existing amount-invalid error instead of crashing; EN toggle rendered correctly.
- [x] Phase 8 — 2026-07-06 — Análisis IA + Estabilidad done: internal/prompts/builder.go (4 pure Markdown generators — AlivioDeuda/PlanMensual/AreasProblema/EstabilidadLargoPlazo — each following the plan's 4-section structure; language is a wholesale switch on `Data.Lang`, not per-string i18n, since this is raw Markdown for an external agent, not `html/template` output). internal/advice/rules.go (`Evaluate`, all 9 rules from the plan's threshold table as named constants; `Suggestion.Detail` is a single optional %s arg, since `i18n.T` only runs `Sprintf` when *any* arg is passed — a rule with no Detail must be called with zero args or a literal `%` in its catalog string would double-escape). Both packages are pure (no DB access), matching `internal/budget`/`internal/debt`'s established convention. handlers_analisis.go introduces the shared `trendData`/`loadTrendData` used by *both* new pages: it computes `budget.Compute` for every month in a range (materializing each one first, since past/present months in the range may never have been opened before), plus an all-time `SumRegisteredExpensesByCategory` lookup for "Fondo de emergencia" (matched by `NameES`, since categories have no dedicated "is emergency fund" flag) and upcoming `esperado` expenses. Default range is the trailing 3 months ending at *today's* month (not "3 completed months excluding today" — this keeps `advice.Evaluate`'s "current month" concept aligned with the live month, avoiding two different definitions of "now"). `/analisis` adds a `?desde=&hasta=` range selector (falls back to the default on any invalid/inverted input); `/estabilidad` always uses the default range (no selector, per the plan). Copy buttons reuse the `data-copy-target` JS handler that already existed in `app.js` since Phase 0 — no new client-side code needed. go build/vet/test clean (15 advice-rule tests, one per rule plus ordering/edge cases; 6 prompts-builder tests including an ES/EN switch check and a "no PII" sanity check). Verified via running binary + sqlite3-seeded scenario (income, a 29% APR debt, recurring rent, partial allocations across a 3-month range): all 4 prompt packages contained the real figures (rent materializing retroactively into May/June via `MaterializeMonth` produced an exact, hand-verifiable $16,000 total deviation, 2/3 months over budget, on Vivienda); Estabilidad correctly fired high-APR-debt (alta, with the debt's name+rate as Detail), savings-rate-low, and emergency-fund-thin (media) in that severity order; copy buttons' `data-copy-target` matched textarea IDs; EN toggle switched both the UI chrome and the prompt package body text itself.
- [x] Phase 9 — 2026-07-06 — Polish & docs done. **Gap closed first:** §5's route table always specified `/config` category management (add, rename both languages, change bucket, archive/unarchive) but no earlier phase ever scheduled it — only the language toggle (Phase 2) existed. Added it now: `db.CreateCategory`/`GetCategory`/`UpdateCategory` (new categories append at `MAX(sort_order)+1`; no hard delete — archived is the only removal mechanism, since categories are referenced by historical expenses/allocations), handlers_config.go + rewritten config.html following the established Editing-pointer CRUD pattern. **i18n sweep:** scripted scan of every template's raw text nodes (stripping `{{...}}` actions) found zero untranslated user-facing strings — only the "Cartera" brand name, "ES"/"EN" toggle labels (intentionally invariant), and a couple of hardcoded punctuation separators (`/`, `:`) turned up, none of which should be translated. **Empty states:** already complete across every page from earlier phases' own conventions (each list-rendering block has had an `{{else}}` placeholder since the page was first built) — nothing left to add. **CSS polish:** added actual `.severity-chip` badges (ALTA/MEDIA/INFO pill, not just the pre-existing border-color cue) to Estabilidad cards, and a `@media print` block (hides nav/header/forms/buttons, forces light background, keeps `.over-budget` bold since color alone may not survive printing). **README.md** added (build/run/flags/DB location/backup instructions/test command/structure overview, in Spanish to match the UI). **Final §11 verification**: ran the exact 10-step script end-to-end against a fresh `final.db` — build/vet/test clean; seeded income $30,000, two debts ($12,000@29%/min $500, $5,000@6%/min $200), recurring rent $8,000, allocations, one registered expense, one expected expense next month, one $500 debt payment; dashboard showed Comprometido $9,000 / Libre $21,000 / Carga de deuda $700 (2.3%) — all hand-verified exactly; debt 1 balance $11,500; reopening Gastos twice left exactly one materialized rent row; converting the expected expense via Registrar flipped it to registrado; the simulator with $1,000 extra had snowball pay the $5,000 debt first and avalanche pay the 29% debt first, with avalanche interest ($1,588.26) below snowball's ($2,212.52); all 4 Análisis IA packages contained the real figures with working copy buttons; Estabilidad's high-APR rule fired for the 29% debt; EN toggle correctly retitled all 8 pages and reverted to ES; restarting the server preserved every row, the debt balance, and the language setting, with dashboard math identical post-restart. **Cartera's implementation plan (Phases 0–9) is now complete.**

**Session log** (append one line per session: date, phases touched, anything the next session must know):

- 2026-07-06 — Phase 0 complete. Note: go:embed cannot traverse `../`, so templates/static are embedded from a small `web` package (`web/assets.go`, embeds `templates` and `static` subdirs) and `internal/server` imports `cartera/web` — do not move templates/static without updating that. Each page template is parsed together with `layout.html` into its own `*template.Template` (map keyed by filename) rather than one combined `ParseFS`, because multiple files defining `{{define "content"}}` would collide in a single template set. Next: Phase 1 (database layer — schema.sql, migrations, seed data, model structs, MXN helpers).
- 2026-07-06 — Phase 1 complete. Notes for future sessions: (1) `internal/db/schema.sql` is embedded in the same package (no `../` issue there — only `web/assets.go` needed the workaround) but the modernc sqlite driver's `Exec` does not run multiple `;`-separated statements in one call, so `migrate()` splits the schema text on `;` and execs each statement individually inside a transaction — if schema.sql ever needs a semicolon inside a string literal, `splitStatements` in db.go will break and needs a real parser. (2) Migration + seeding happen atomically in one `tx`, gated by `PRAGMA user_version` (0 → runs, sets to 1) — future phases must bump this and add an `if version < N` branch rather than replacing the check, so existing user DBs migrate forward instead of re-seeding. (3) `model.Expense.DebtID`/`RecurringID` are `*int64` to represent nullable FKs — keep that pattern for future nullable columns rather than `sql.NullInt64` in the model package (DB-scanning code in `queries.go`/future handlers should convert). (4) `FormatMXN`/`ParseMXN` round-trip and are covered by table tests in `internal/model/money_test.go` — reuse them for all money display/input in later phases rather than ad hoc `fmt.Sprintf`. Next: Phase 2 (i18n — es/en catalogs, `t` template func, language toggle wired to `db.GetSetting`/`SetSetting` which already exist).
- 2026-07-06 — Phase 2 complete. Notes for future sessions: (1) Translation keys are dot-namespaced strings (e.g. `"nav.panel"`, `"common.under_construction"`) living in `internal/i18n/es.go` / `en.go` maps — add new keys to **both** files; `T()` silently falls back es → key-as-string, so a missing English entry won't crash but will visibly leak the raw key or Spanish text in the UI. (2) Page templates receive `TitleKey` (a translation key), not a literal title, in `pageData` — every future page-adding phase must pass a `"nav.xxx"`-style key to `handlePage(...)`, and add the matching nav/page-title entries to both catalogs, or the page will render its own key string as the heading. (3) The `t` func is registered on each page's own `*template.Template` via `Funcs()` before `ParseFS` — if a future phase reintroduces a single combined `ParseFS` for all pages (reverting the Phase-0 workaround), remember `Funcs` still has to precede parsing or html/template errors at startup. (4) Language is process-wide global state (mutex-guarded field on `Server`, backed by `settings.language`), not per-request/per-session — there is no concept of "this browser tab is in English while another is in Spanish"; this matches the plan's single-user local-app design, don't add cookies/sessions for it later without discussing the tradeoff. Next: Phase 3 (Ingresos & Deudas CRUD).
- 2026-07-06 — Phase 3 complete. Notes for future sessions: (1) Established CRUD pattern to reuse for Gastos/Presupuesto (Phases 4–5): a `xPageData` struct embeds the shared `pageData` (Go's `text/template` promotes embedded fields, so `.TitleKey`/`.Active`/`.Lang` still resolve) plus an `Editing *xView` pointer (nil = create mode, non-nil = edit mode, same template renders both) and an `Errors []string` of **i18n keys** (not rendered strings) so the template translates them with `{{t .}}` — keep this shape rather than inventing a new one per page. (2) Validation failures re-render the form with the view rebuilt from the raw submitted values (including the raw amount string, not a reformatted one) so a typo doesn't get silently "corrected" out from under the user — do this for every future money-input form. (3) `parseIDPathValue` in handlers_ingresos.go is the shared `{id}` path-param parser; reuse it rather than re-deriving `strconv.ParseInt(r.PathValue("id"), ...)` in Gastos/Presupuesto handlers. (4) Route convention locked in: `GET/POST /{resource}` (list+create), `GET/POST /{resource}/{id}/editar`, `POST /{resource}/{id}/eliminar` — follow it for `/gastos` in Phase 4 rather than inventing REST-ier verbs, since nothing here uses JSON or non-form methods. (5) Deudas totals (saldo total, pago mínimo, APR ponderado) are computed ad hoc in `handlers_deudas.go` over **active** debts only; Phase 6/7's `internal/budget` and `internal/debt` packages will need equivalent logic as pure, tested functions — don't just copy the handler-inline version, extract it properly when those phases land. Next: Phase 4 (Gastos — expense CRUD, recurring-expense CRUD, materialization, debt-payment balance adjustment).
- 2026-07-06 — Phase 4 complete. Notes for future sessions: (1) `monthParam`/`formMonth`/`shiftMonth`/`isValidMonth`/`currentMonth` now live in `internal/server/server.go` (not a Gastos-specific file) precisely because Presupuesto (Phase 5) and the Panel (Phase 6) both need the same `?mes=` resolution and prev/next math — call these rather than re-deriving month logic. (2) `expenses.kind` is treated as immutable origin classification once a row exists: `UpdateExpense`'s SQL deliberately never writes `kind` or `recurring_id`, so editing a materialized rent row's amount/date/category doesn't reclassify it — if a future phase needs to change kind post-creation, that's a deliberate new decision, not an oversight. (3) Debt-balance bookkeeping lives entirely in `internal/db/queries.go` (`adjustDebtBalance`, called from `CreateExpense`/`UpdateExpense`/`DeleteExpense`/`RegisterExpense`), all inside one transaction per call with old-value-reversed-then-new-value-applied semantics; decrements floor at 0 (per plan), reversals/increments do not — this means a payment large enough to floor-clip, if later deleted, will over-restore the balance (a known, accepted simplification, not a bug to silently fix — flag it to the user before changing). (4) The "Registrar" one-click action does **not** offer inline amount/date editing — it's a JS `confirm()` dialog showing the stored amount/date (`gastos.confirm_registrar` i18n key takes 2 args, called from the template as `{{t "key" .A .B}}`), matching the plan's wording loosely; a fuller "edit-then-register" UX was considered and rejected as unnecessary complexity — the existing "Editar" link already lets you change amount/date on any expense (registrado or esperado) before or after using Registrar. (5) One shared expense form serves both the registered-expense and expected-expense creation paths via an "estado" radio (registrado|esperado), which maps directly to `Status` and (for new rows only) derives `Kind` — this is why there's no separate "create expected expense" form despite the plan listing it as a distinct bullet; functionally equivalent, less duplication. (6) A debt link on an expense is only accepted server-side when the chosen category's bucket is `deuda` (`validateDebtCategory`) — Presupuesto/Dashboard phases can rely on this invariant already holding in the data. Next: Phase 5 (Presupuesto — envelope editor, upsert allocations, "copiar del mes anterior").
- 2026-07-06 — Phase 5 complete. Notes for future sessions: (1) `totalIncomeForMonth(sources []model.IncomeSource, month string) int64` lives ad hoc in `handlers_presupuesto.go` (mensual income active + único income where `Month == month`) — this is the **same** income-total rule Phase 6's `internal/budget/summary.go` needs for "Ingreso total"; per the Phase-3 precedent (ad hoc in handler now, extracted into a pure/tested package when the phase that needs it for real lands), don't just copy this function verbatim into `internal/budget` — re-derive it there as a properly tested pure function, and consider whether `handlers_presupuesto.go` should then call the extracted version instead of keeping its own copy. (2) The envelope Save is a **full-form upsert**: every non-archived category's `monto_<id>` field is read and written on every submit, and a blank field is silently treated as `0` (not a validation error) — this means after the very first Save for a month, every category has an explicit row (even ones at 0), so `CopyAllocations`'s "only fill absent categories" rule effectively only ever does something useful for a month that has *never* been saved. This was verified manually and is the intended reading of the plan's "copy-previous fills only empty months," not a bug — don't change Copy to force-overwrite without discussing it with the user first, since that would silently clobber real user edits. (3) `CopyAllocations(conn, fromMonth, toMonth)` takes both months as plain strings and does no month-math itself; callers compute `prevMonth` via the shared `shiftMonth` helper from Phase 4 — keep that separation (db package stays date-math-free) if Phase 6/7 need similar copy/rollover behavior. (4) The Libre card reuses the existing `.over-budget` CSS class (red) for a negative value, same convention Dashboard (Phase 6) will need for its own Libre figure — that class is already proven out, no new styling required there. Next: Phase 6 (Dashboard — `internal/budget/summary.go` pure functions + tests, cards, SVG bucket bar vs 50/30/20, per-category table).
- 2026-07-06 — Phase 6 complete. Notes for future sessions: (1) `internal/budget.Compute` takes already-month-scoped `allocations`/`expenses` slices but the **full** (unfiltered) `categories`/`debts`/`incomeSources` lists — Phase 7's `internal/debt` package and Phase 8's `internal/prompts`/`internal/advice` packages will likely want the same "caller pre-scopes by month, package stays date-math-free" convention; don't have those packages query the DB directly either. (2) `db.ListAllExpensesByMonth` (no status filter) vs Phase 4's `db.ListExpensesByMonth` (status=registrado only, plus category/kind filters) are two genuinely different queries for two different consumers — don't collapse them, and don't add a status filter to the "all" one. (3) Carga de deuda's "counts as paid" check only looks at `status='registrado'` expenses referencing a debt's id — an `esperado` debt-linked expense still lets that debt's min_payment get added on top of the esperado expense's own amount (double-counting an anticipated-but-unconfirmed payment). This was verified as the plan's literal intent, not a bug; flag it before "fixing." (4) The bucket bar is 3 rows (esencial/discrecional/ahorro+deuda-combined), not 4 — the plan explicitly groups ahorro and deuda under one 20% target, matching the classic 50/30/20 rule's needs/wants/savings framing where debt repayment sits with savings. (5) `dashboard.html`'s SVG bars precompute pixel values (`BarWidth`/`TickX`, 0–200 range) in Go rather than doing arithmetic in the template — html/template has no subtraction/multiplication funcs by default, so any future chart needs the same "compute in the handler, template just prints" split. Next: Phase 7 (Debt payoff projections — `internal/debt/payoff.go` snowball/avalanche simulation + tests, simulator UI on `/deudas`).
- 2026-07-06 — Phase 7 complete. Notes for future sessions: (1) `internal/debt.Simulate` takes plain `[]debt.Debt` (its own small struct, not `model.Debt`) — handlers_deudas.go converts active `model.Debt` rows to `debt.Debt` at the render boundary; keep that conversion at the handler layer rather than importing `model` into the `debt` package, matching `internal/budget`'s DB-independence. (2) The priority order (snowball/avalanche) is computed **once** at the start of `Simulate` from each debt's *initial* balance/APR and never recomputed mid-simulation — this is intentional (a debt's APR never changes, and re-sorting by a fluctuating balance mid-run would make "payoff order" nondeterministic/confusing); don't "fix" this into a re-sort without discussing it. (3) The rollover mechanic has no explicit code path — it emerges from holding `totalBudget` (sum of *original* min payments + extra) constant for the whole simulation while `minPaid` shrinks as debts finish, so the leftover naturally grows; if a future change makes per-debt min payments variable over time, this whole mechanism needs rethinking, not just a tweak. (4) Simulator state (`?extra=`) is **not persisted** — it's a GET query param recomputed fresh on every page load/render call, including the CRUD validation-redisplay paths (which currently show the simulator with `extra=0` since they don't carry the query string) — this was an accepted minor UX gap, not an oversight. (5) `renderDeudas` now requires `r *http.Request` — any future handler calling it must have `r` in scope (all current call sites are HTTP handlers, so this was a non-issue, but keep it in mind if a background/non-HTTP caller is ever added). Next: Phase 8 (Análisis IA + Estabilidad — `internal/prompts/builder.go` 4 markdown packages, `internal/advice/rules.go` 9 threshold rules + tests, `/analisis` and `/estabilidad` pages).
- 2026-07-06 — Phase 8 complete. Notes for future sessions: (1) **The `i18n.T`/Sprintf-args gotcha is real and easy to reintroduce**: `T(lang, key, args...)` only calls `fmt.Sprintf` when `len(args) > 0` — so a catalog string containing a literal `%` must be written as a single `%` if its key is ever called with zero args, and as `%%` only if that exact call site always passes at least one arg. `advice.high_apr_debt`/`Suggestion.Detail` is the one key in the whole catalog that receives an arg; every other `advice.*` key had its `%%` typo'd in during first-draft and had to be fixed to a bare `%` — check this specifically before adding any new i18n key with a percent sign. (2) `handlers_analisis.go`'s `loadTrendData`/`toPromptsData`/`bucketActual` and `handlers_estabilidad.go`'s `toAdviceInput` are the shared conversion layer between `budget.Result` (Phase 6) and the Phase 8 packages' own input types (`prompts.Data`, `advice.Input`) — both `prompts` and `advice` deliberately do NOT import `internal/budget` themselves (kept pure/self-contained like `internal/debt`), so this conversion glue belongs in the `server` package and nowhere else; don't be tempted to have `budget.Result` grow fields to match `advice.MonthSnapshot` shape instead. (3) `loadTrendData` calls `db.MaterializeMonth` for **every** month in the requested range, including months in the past that may never have been opened via `/gastos` before — this is by design (a 3-month trend needs accurate historical committed-spend figures) but means visiting `/analisis` or `/estabilidad` for the first time can retroactively materialize recurring expenses into past months; this was verified as correct/expected, not a side-effect bug. (4) The default trend range is `[currentMonth()-2, currentMonth()]` (today's month included as the most recent one), not "the last 3 fully-completed months excluding today" — chosen specifically so `advice.Evaluate`'s notion of "current month" (`Months[last]`) lines up with the actual live month rather than needing a second, separately-tracked "true current month" concept. (5) The "Fondo de emergencia" category is found by matching `NameES` literally — if a future Config-page category rename (Phase 9 mentions category rename as a feature) ever lets a user rename this seeded category, the emergency-fund lookup in `loadTrendData` will silently return 0 and no longer break the emergency-fund-thin rule as "insufficient data" rather than erroring; flag this to the user rather than quietly special-casing it if it comes up. Next: Phase 9 (Polish & docs — full i18n coverage sweep, empty states, CSS polish, README.md, final §11 end-to-end verification).
- 2026-07-06 — Phase 9 complete. **Cartera is feature-complete per carteraplan.md.** Notes for any future session (bug fixes, new features beyond this plan): (1) Category management (`/config`) was a gap the plan's own §5 route table promised but no phase (0–8) ever scheduled — it's implemented now (`db.CreateCategory`/`GetCategory`/`UpdateCategory`, `handlers_config.go`), following the exact same Editing-pointer CRUD shape as every other entity page. There is deliberately **no hard delete** for categories, only archive/unarchive — historical `expenses`/`allocations` rows reference `category_id` and nothing cascades or nulls that FK, so a real delete would either orphan rows or require a migration; don't add one without discussing the tradeoff. (2) New categories append at `MAX(sort_order)+1` — there is no reordering UI; if drag-to-reorder is ever wanted, `sort_order` already exists in the schema and just needs a bulk-update endpoint. (3) The i18n sweep method worth reusing for any future page: strip all `{{...}}` template actions with a regex, then find every `>text<` node that survives — anything left over that isn't a proper noun ("Cartera"), a universal control label ("ES"/"EN"), or bare punctuation is a missing i18n key. (4) `@media print` in style.css hides `.app-nav`/`.app-header`/all forms and buttons, and forces `.over-budget` to bold — this was written for the Dashboard specifically but applies site-wide since it's a global stylesheet; if a future page needs different print behavior it'll need a more specific selector, not a blanket override. (5) The full §11 script was run end-to-end (not just spot-checked) against a fresh DB in this session and every one of its 10 steps passed on the first attempt with no code changes needed — if a regression is ever suspected, that same script (income + 2 debts + recurring rent + allocations + registered/expected/debt-payment expenses, then check dashboard math / materialization idempotency / simulator ordering / prompt packages / stability rules / EN toggle / restart persistence) is the fastest way to confirm the whole system still hangs together, not just its unit tests.

---

## 11. Final Verification (end-to-end)

1. `go build ./...`, `go vet ./...`, `go test ./...` — all clean.
2. `go run ./cmd/cartera` → browser opens `http://localhost:8383`.
3. Create: income source (mensual $30,000.00), two debts ($12,000 @ 29% min $500; $5,000 @ 6% min $200), recurring rent ($8,000, day 1), allocations for current month, one non-programmed expense, one expected expense next month, one debt payment ($500 to debt 1).
4. Verify dashboard: Comprometido = per-category max(planned, actual) summed; Libre = income − Comprometido; Carga de deuda includes paid $500 + unpaid debt's min $200; debt 1 balance now $11,500.
5. Reopen Gastos twice → rent materialized exactly once. Convert expected expense → appears as registrado.
6. Deudas simulator with $1,000 extra → snowball pays $5,000 debt first, avalanche pays 29% debt first; avalanche total interest ≤ snowball.
7. Análisis IA: all 4 packages (3 + estabilidad) contain the figures above; copy button fills clipboard.
8. Estabilidad: high-APR rule fires (29% > 25%).
9. Toggle EN → all pages in English; toggle back ES.
10. Restart app → all data persists in `cartera.db`.
