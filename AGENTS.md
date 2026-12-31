# kipitchat

Design doc: `docs/design.md` — read before architectural changes. Roadmap in "Build order".

## Rules
- ONE process with one SQLite file, and the pictures and files people send beside it or in an optional S3 bucket (`domain.PictureStore`): no Postgres/Redis/worker containers for its own state. No Node at runtime.
- Small is the point: RAM budgets are in `docs/design.md` (Memory budgets). No dependency for a few lines, Go or web.
- Clean architecture, dependencies point inward: `internal/domain` (entities, ports, coded errors, rules several use
  cases share) has no framework imports; `internal/usecase/<area>` holds the logic, one `Service` per area; the
  accounts (sign-in, sessions, passkeys, second factors, invites, members, audit) come from
  `github.com/kipit-labs/kipitid/accounts`, with their password, passkey and mail adapters, mounted with
  `accountshttp`, and `usecase/users` holds only kipitchat's own profile rules; `internal/infrastructure` the adapters
  (SQLite, kipitid's people sync, Web Push, the SFU); `internal/delivery/http` the handlers. Wiring only in
  `cmd/kipitchat/main.go` (`wire()`). Handlers never touch SQL. depguard in `.golangci.yml` enforces it: never
  `//nolint` it, fix the dependency.
- Interfaces only where the code meets the outside (database, password hashing, mail), declared as ports in
  `domain`. A use case that needs another takes its `*Service`: no interface for code with one implementation inside
  the app.
- Files stay under 500 lines (revive, oxlint); split by concern, not by size.
- Persistence only through the `domain` repositories, all implemented by `sqlite.Store`, which maps its own bun models
  (`models.go`) to the entities; keep SQL portable. STRICT tables, TEXT ULID ids (`internal/ids`), times as UTC TEXT,
  goose migrations in `internal/infrastructure/sqlite/migrations` (never edit a released one, add the next).
- User-facing errors are `domain.Error` values with a stable `code` (`domain.Coded(...)`, declared by the use case that
  returns them, or in `domain` when several do); the API adds its own in `apiCodes`
  (`internal/delivery/http/api.go`). Every code of kipitchat's needs `errors.<code>` in both
  `web/src/locales/en.json` and `fr.json` — a Go test fails otherwise; the accounts module's codes are translated by
  `@kipit-labs/accounts`.
- Every UI string goes through i18next, in both catalogs. French plurals need `_one`, `_many` and `_other`; the vitest
  catalog test fails on a missing key or a variable mismatch.
- UI primitives come from `@kipit-labs/kipitidy`, imported per file (`@kipit-labs/kipitidy/button`). Kit first: a
  component any app could use goes into the kipitidy repo (change, release, bump here), not into `web/src`.
- Web pages and the logic only they use live in `web/src/features/<area>/`; `web/src/lib` holds what several features
  share (API client, auth, errors).
- PWA for phones and desktops alike: every screen is designed for both (phone 390×844, desktop from 1024 px: the
  columns of `docs/design.md` Screens). Theme via kipitidy's `theme.css`; the only overrides are the orange
  `--primary` and `--sidebar-primary` (kipitchat's kipit-labs colour, slot 7) in `web/src/index.css`. Connected, kipitid's theme may
  replace them (`features/layout/Theme.tsx`): a colour comes from a token, never written in a component.
- Account pages (sign-in, sign-up, account, sessions, passkeys, second factors, members, invites, audit log) come from
  `@kipit-labs/accounts`. Don't rebuild one in `web/src`: change the package in the kipitid repo.
- Connected to kipitid, its sync is the only writer of what kipitid owns: a linked account's name and language, bans,
  sign-outs, deletions. Its tests run on clienttest's fake kipitid (`cmd/kipitchat/journey_kipitid_test.go`).
- The website's demo is this server built for WebAssembly (`cmd/kipitchat/demo_js.go`, `web/src/demo`): everything `wire()`
  reaches must build with `GOOS=js GOARCH=wasm` (`make demo`). Never fake a route for it: its community goes in through
  the API (`web/src/demo/seed.ts`), and so do its members' answers (`script.ts`).
- Sign-up is invite-only unless the hoster sets `KIPITCHAT_REGISTRATION_ENABLED`: an admin creates an invite, the
  link is the credential. The first account always needs the setup token.

## Testing
The tests are the safety net that lets agents change code: a change is done when `make cover`, `make e2e` and
`make lint` pass, run, not assumed. Five layers, each one required for what it covers:

| Layer | Where | Covers |
|---|---|---|
| Unit | `internal/usecase/*/*_test.go`; `internal/domain` | business rules, edge cases |
| Adapter integration | `internal/infrastructure/sqlite/*_test.go` (real SQLite, `accountstest.Run`), `webpush`, `sfu`, `klipy` | SQL, pushes, voice, GIFs |
| HTTP contract | `internal/delivery/http/*_test.go` (on the real SQLite store), `cmd/kipitchat/routes_test.go` (`routeAccess`) | status and error codes, cookies, who may call each route |
| API end to end | `cmd/kipitchat/journey*_test.go`: the real `wire()` over HTTP on SQLite | user journeys across every layer |
| UI end to end | `web/e2e/*.e2e.ts` (Playwright): the real binary on a fresh database, WebKit at iPhone size and desktop Chromium | user journeys in a browser, both layouts, uncaught page errors |

- A new route goes into `routeAccess`; a new user-facing flow adds or extends a journey in both end-to-end suites
  (API, and UI for what users tap).
- UI tests find elements by role and label, as users and screen readers do, never by CSS class or test id: an element
  a test cannot find by name is an accessibility bug. They wait on state or responses, never on timeouts. Any
  uncaught page error fails the test (`e2e/fixtures.ts`). Each test joins with its own account through an invite;
  each run starts on a fresh database. `e2e/setup.e2e.ts` makes the admin once, with an authenticator app.
- Write the test first and watch it fail for the right reason: a test that never failed proves nothing. For a bug,
  the failing test is the reproduction.
- Never weaken, skip or delete a test, add `//nolint`, or lower `COVERAGE_FLOOR` to get green. If a test is wrong,
  fix it in its own commit and say why in the PR.
- A refactor keeps the end-to-end, route and handler tests unchanged: editing one means behavior changed, and the
  PR says so.
- Tests are deterministic: no sleeps, no real network.
- `COVERAGE_FLOOR` only goes up: raise it when coverage does.
- Frontend logic gets vitest tests next to it.
- A new test runs repeated before it is trusted: `make e2e ARGS="--repeat-each 5"`. A flaky test is a bug, never
  retried away (`retries: 0`).

## Commands
`make dev-api` / `make dev-web` / `make demo` / `make test` / `make cover` / `make e2e` / `make e2e-demo` / `make lint` / `make build` / `make docker`.
`make e2e` runs Playwright in its Docker image (no browser to install) on port 8097, the fake kipitid on 2697 and a second
kipitchat that sends email on 2698;
`ARGS=` passes options, e.g. `ARGS="--project=iphone shell"`.
`go:embed` needs `web/dist`; make targets stub it via `ui-stub`. Run oxlint with `--threads 1` if it runs out of
memory.
