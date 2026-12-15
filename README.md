# ReadWillBe

📖 An application for tracking progress through daily reading plans.
🙏 Heavily inspired by [fanks](https://github.com/oliverisaac/fanks).

## Features

- 🔐 User registration and authentication
- ⬆️ Upload reading plans via CSV files
- 📊 Dashboard view showing today's readings and overdue items
- 🕰️ History view of completed readings
- 🔔 Browser push notifications & Email reminders
- 📆 Support for day, week, and month-based reading schedules

### CSV Format Example

```csv
date,reading
2025-10-15,Read Genesis 1-3
January 2025,Read Mary Had A Little Lamb
2025-W42,Read Oliver Isaac's Blog
```

## Setup & Configuration

ReadWillBe is designed to be run via Docker or Kubernetes.

- **[Docker Configuration](docs/docker.md)**
- **[Helm Chart Configuration](docs/helm.md)**

### Setting a Password

Passwords are hashed with argon2id and sessions live in the database. A
session lasts 30 days and renews on use. To set
(or reset) a user's password, pipe it to the `user set-password` command on
the machine that holds the database:

```bash
printf '%s\n' "$NEW_PASSWORD" | readwillbe user set-password me@example.com
```

This also signs that user out of every session.

**Upgrading from bcrypt:** existing users' passwords were stored as bcrypt
hashes, which this version does not accept. After deploying it, those users
cannot sign in until an operator runs `readwillbe user set-password` for each
of them.

### Optional: Push Notifications

To enable browser push notifications, generate VAPID keys:

```bash
go run github.com/SherClockHolmes/webpush-go/cmd/vapid-keygen@latest
```

Set `READWILLBE_VAPID_PUBLIC_KEY`, `READWILLBE_VAPID_PRIVATE_KEY` and `READWILLBE_HOSTNAME`.

## Development

This project uses [just](https://just.systems/) for development workflows. The pipeline is managed by [Dagger](https://dagger.io/) 🗡️.

### Quick Start

```bash
# Start development environment (Docker + Hot Reload) at http://localhost:7331
just dev
```

To stop the dev environment, press `Ctrl+C` in the terminal running `just dev`.

### Available Recipes

Run `just --list` to see the full set. Highlights:

| Command             | Description                                                                       |
| ------------------- | --------------------------------------------------------------------------------- |
| `just dev`          | Starts the dev environment with hot-reload at http://localhost:7331               |
| `just check`        | Runs lint + typecheck + test + prettier-check + eslint-check in parallel (Dagger) |
| `just lint`         | Runs Go and JS linters (`just lint-go` + `just lint-js`)                          |
| `just test`         | Runs Go tests using Dagger                                                        |
| `just typecheck`    | Runs TypeScript type checking using Dagger                                        |
| `just build`        | Builds the production Docker image (gated on `just check`)                        |
| `just build-assets` | Compiles CSS (Tailwind) and React/TypeScript                                      |
| `just clean`        | Removes generated files and `node_modules`                                        |
| `just fmt`          | Formats Go files (goimports)                                                      |
| `just templ-fmt`    | Formats Templ files                                                               |
| `just format`       | Formats JS/TS/JSON/CSS with Prettier                                              |
| `just format-check` | Verifies Prettier formatting (read-only)                                          |

For architecture details and conventions, see [AGENTS.md](AGENTS.md).

### Verifying the Build

As shown above, the development environment features hot-reloading. To build a copy of the release image locally (minimized for production with no reloading), run `just build`.

Then run:

```bash
docker run -p 8080:8080 \
-e READWILLBE_DB_PATH="/tmp/readwillbe.db" \
-e READWILLBE_LOG_LEVEL=debug \
readwillbe:latest
```
