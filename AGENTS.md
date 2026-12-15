# ReadWillBe

Tracks progress through daily reading plans. Go (Echo v5, cobra, viper,
slog, GORM + SQLite) rendering templ pages with htmx, plus React 19 islands
(Vite, Tailwind 4, DaisyUI 5). Built from the app-base `templ/` template.

## Commands

- `task dev` / `task dev:logs` / `task dev:stop`: the dev stack on :8080.
- `task check`: every check through Dagger. Run it before pushing.
- `task lint`, `task test`, `task fmt`, `task generate`, `task build`, `task release`.
- `task release:tag TAG=vX.Y.Z` cuts a release; `task deploy:helm` deploys a published chart. Never put secrets in `chart/values.yaml` or the Taskfile.
- `go generate ./...` before `go build` on a fresh clone (templ output is not committed).
- Do not run bun or node on the host; use the containers or Dagger.

## Conventions

This app follows the app-base stack docs; read them before changing
structure, tooling or CI:

- [stack.md](https://github.com/jwhumphries/app-base/blob/main/docs/stack.md): versions, where each is pinned, how the pieces fit
- [conventions.md](https://github.com/jwhumphries/app-base/blob/main/docs/conventions.md): Go, React/TS and templ rules, and which lint rule enforces each
- [ci.md](https://github.com/jwhumphries/app-base/blob/main/docs/ci.md): the pre-push attestation and the reusable workflows
- [deploy-helm.md](https://github.com/jwhumphries/app-base/blob/main/docs/deploy-helm.md): releases and deploys

The lint configs (`.golangci.yml`, `frontend/eslint.config.js`) and
`internal/views/views_conventions_test.go` enforce most of them.

## Deviations from app-base

- **Tests use testify.** `.golangci.yml` exempts `github.com/stretchr/testify`
  from depguard in `_test.go` files until the tests are converted to stdlib
  `testing`. Write new tests with stdlib `testing`.
- **Service worker outside Vite.** `internal/static/serviceWorker.js` is
  embedded by `sw.go` and served at `/serviceWorker.js` (root scope for push
  notifications). The Dagger Go source filter drops non-Go files, so
  `dagger.json` lists it in `goInclude`.
- **`chownData` is off.** There is no fly volume; the release image runs the
  binary as the non-root user and the chart's `fsGroup` makes `/data`
  writable.
- **Toasts via `HX-Trigger`.** The central error handler
  (`internal/handlers/errors.go`) answers htmx requests with an `HX-Trigger`
  `toast` event that the React Toaster shows, not the template's
  `HX-Retarget: #toasts`. htmx swaps 422 (a form re-rendered with errors) but
  no other 4xx/5xx; `frontend/src/htmx.ts` toasts any error response that
  lacks a `toast` trigger.
- **No fly app.** No `fly.toml`, and `release.yml` keeps `fly: false`. The
  chart is deployed to the homelab cluster by ArgoCD, which pins the chart
  version.
- **CSRF tokens.** Forms post a hidden `_csrf` field (or the
  `X-CSRF-Token` header) instead of relying on Echo's `Sec-Fetch-Site`
  check.
- **Users and passwords.** Passwords are argon2id and sessions live in the
  database (30 days, sliding). `readwillbe user set-password <email>` reads
  the password from stdin and signs that user out everywhere. Users created
  before the argon2id switch have bcrypt hashes that no longer verify; an
  operator must run `set-password` for each.
- **Background work in the app process.** Expired sessions are purged at
  startup and daily; the push worker (`internal/service/push`) sends
  reminders at each user's notification time in the `TZ` zone
  (`time/tzdata` is embedded).
- **Dev seed data.** With `-tags dev` and `READWILLBE_SEED_DB=true`,
  `seed_dev.go` creates a test user and sample plans.

## Configuration

`READWILLBE_*` env vars (or `readwillbe.yaml` / `--config`), validated in
`internal/config`; the full list is in `docs/docker.md`. Differences from
the template's keys:

- The listen address key is `port` (`READWILLBE_PORT`, default `:8080`), not
  `addr`.
- `READWILLBE_SECURE_COOKIES` marks the session and CSRF cookies Secure.
  Default `false`; the chart sets `"true"`.
- `READWILLBE_HOSTNAME` (public base URL) is required when
  `READWILLBE_EMAIL_PROVIDER` is `smtp` or `resend`, because digest emails
  link back to the app.

## Domain model

Users own `Plan`s, each a list of `Reading`s uploaded as CSV
(`internal/service/csv`). A reading's date is a day, an ISO week or a month,
which sets when it is due and when it becomes overdue. `PushSubscription`
rows hold browser push endpoints; email digests go through
`internal/service/email`.
