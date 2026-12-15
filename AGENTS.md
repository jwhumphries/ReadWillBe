# AGENTS.md

This file is the canonical guide for AI agents working in this repository. Human contributors should start with [README.md](README.md).

## Build & Development Commands

**All builds, tests, lints, and formatters run through Dagger.** The `justfile` in the repo root is a thin wrapper that invokes the Dagger module at `.dagger/`. Do not run `bun`, `go test`, `go build`, `golangci-lint`, `goimports`, `eslint`, `prettier`, or `tsc` directly on the host — always use `just` (or `dagger -m .dagger call ...`) so the toolchain is pinned and reproducible. The one exception is `templ fmt`, which `just templ-fmt` invokes directly because the templ CLI is part of the dev environment, not the Dagger image.

```bash
# Development
just dev              # Start dev environment with hot-reload at http://localhost:7331

# Quality gates (Dagger)
just check            # lint + typecheck + test + prettier-check + eslint-check in parallel (one Dagger session)
just lint             # golangci-lint + ESLint, sequentially (two Dagger calls); subset of `just check`
just lint-go          # golangci-lint only
just lint-js          # ESLint only (frontend/)
just typecheck        # TypeScript type checking
just test             # Go tests
just format-check     # Prettier in check-only mode

# Build
just build-assets     # Compile Tailwind CSS + React/TypeScript bundles
just build            # Build production Docker image (gated on `just check`)

# Formatters
just fmt              # goimports on Go files
just templ-fmt        # templ fmt across internal/views
just format           # Prettier --write on JS/TS/JSON/CSS
```

`just --list` prints the full set of recipes.

### Running a single test

Tests run inside Dagger containers. `just test` is a wrapper for:

```bash
dagger -m .dagger call test --source=.
```

To run a single test or test package, edit `.dagger/main.go` temporarily to scope the `go test` invocation (the module currently runs `go test ./...`). There is no `--run`-style passthrough today.

## Architecture Overview

### Tech Stack

- **Backend**: Go 1.26, Echo, SQLite via `go-sqlite3` and GORM
- **Frontend**: Templ (Go HTML templates) + React 19 islands + Tailwind CSS v4 + DaisyUI 5
- **Build/CI**: Dagger module at `.dagger/`, Docker, Bun for JS/CSS tooling
- **Task runner**: `just`
- **Deploy**: Kubernetes via the Helm chart in `charts/readwillbe/`

### Request Flow

1. Echo router in `cmd/readwillbe/server.go` handles HTTP requests.
2. Handlers in `internal/handlers` render Templ templates from `internal/views/*.templ`.
3. Templates compose DaisyUI component wrappers from `internal/views/components/`.
4. React components mount as "islands" inside Templ output for interactive features.

### React Islands Pattern

React components mount into Templ-rendered HTML via a name-keyed registry.

```go
// In a .templ file - mount a React component with props
@React("ComponentName", map[string]interface{}{"prop": value})
```

The registry at `frontend/src/index.tsx` maps component names to React components. At runtime, an effect on `DOMContentLoaded` finds every `[data-react-component]` element and mounts the matching component, passing the props as parsed JSON.

To add a new React component:

1. Create it in `frontend/src/components/`.
2. Add its props to `IslandProps` and the component to `islands` in `frontend/src/index.tsx`.
3. Add a typed `XProps` struct and constructor `X(props)` with a no-JS fallback in `internal/views/island.go`, and render `@X(XProps{...})` from a `.templ` file.

### DaisyUI Components

`internal/views/components/` holds the few hand-written DaisyUI wrappers the app repeats (`Alert`, `ConfirmModal`). It imports only templ and the standard library; elsewhere, write DaisyUI 5 classes directly in the markup. `internal/views/views_conventions_test.go` (from the app-base templ flavor) enforces the views rules: Go only in `.go` files, no `<script>` or templ `script` blocks, no `templ.Raw`, DaisyUI 5 class names, typed islands, `XPage` names with a render test, and `templ fmt`.

### Data Models

Domain types live in `internal/model/`:

- `User` — authentication and user settings
- `Plan` — a collection of readings (e.g., "Bible Reading Plan 2025")
- `Reading` — an individual reading entry with date, content, and completion status
- `PushSubscription` — browser push notification subscriptions

`Reading` supports three date types — `day`, `week`, `month` — which determine when an entry is due and how overdue status is calculated.

### Environment Configuration

All runtime config is read from `READWILLBE_*` environment variables via Viper.

- `READWILLBE_DB_PATH` — SQLite database path
- `READWILLBE_PORT` — server port (default `:8080`)
- `READWILLBE_SECURE_COOKIES` — marks session and CSRF cookies Secure (default `false`; the Helm chart sets `true`)

### Key Directories

```
cmd/readwillbe/             # Main application: cobra commands, server wiring, route table
internal/handlers/          # HTTP handlers, methods on handlers.API
cmd/dev/                    # Local dev tooling
internal/views/             # Templ page templates
internal/views/components/  # Hand-written DaisyUI wrappers
internal/model/             # Domain types (User, Plan, Reading, ...)
internal/repository/        # Persistence layer
internal/middleware/        # Echo middleware
frontend/src/               # React 19 + TypeScript sources
.dagger/                    # Dagger module (CI/build pipeline)
charts/                     # Helm chart for Kubernetes
static/                     # Compiled assets (generated by `just build-assets`) - do not edit
```

## Style Guides & Documented Deviations

This repo follows the conventions from a separate `style-guides` repo (Anthropic internal style guides), with a few intentional deviations recorded here. The local copy of those guides lives at `/Users/john/code/git/style-guides/` on the primary developer machine — that path is the canonical reference when running locally but will not resolve on other hosts or in CI.

- **Parallel `Check` Dagger function instead of split GitHub Actions jobs.** `just check` runs lint, typecheck, test, prettier-check, and eslint-check concurrently inside a single Dagger session (see `Readwillbe.Check` in `.dagger/main.go`). This is faster locally and in CI because the Dagger engine and module cache are shared across stages. The trade-off is coarser-grained status reporting in the GitHub UI (one job either passes or fails) compared to the style-guides `ci/` pattern that uses one job per task. `Release` gates on `Check`, so `just build` runs all quality checks before producing the Docker image.
