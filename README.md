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

This project uses [Task](https://taskfile.dev/) for development workflows. Every check, build and release runs through the shared [app-base](https://github.com/jwhumphries/app-base) [Dagger](https://dagger.io/) module, pinned in `dagger.json`.

### Quick Start

```bash
# Start the dev stack (Vite HMR + air) at http://localhost:8080
task dev
```

`task dev:logs` follows the logs and `task dev:stop` stops the stack.

### Available Tasks

Run `task --list` to see the full set. Highlights:

| Command                       | Description                                                            |
| ----------------------------- | ---------------------------------------------------------------------- |
| `task dev`                    | Starts the dev stack with hot reload at http://localhost:8080          |
| `task check`                  | Go lint and tests, frontend lint, typecheck, format check and tests    |
| `task lint`                   | golangci-lint and ESLint                                               |
| `task test`                   | Go and frontend tests                                                  |
| `task fmt`                    | Formats Go, templ and frontend code in place                           |
| `task generate`               | Generates templ code and builds the frontend into internal/static/dist |
| `task build`                  | Builds `bin/readwillbe` with the frontend embedded                     |
| `task release`                | Builds the release image and loads it into Docker                      |
| `task setup`                  | Installs the pre-push hook that attests `task check`                   |
| `task release:tag TAG=vX.Y.Z` | Tags `origin/main` and pushes the tag, which publishes a release       |

For architecture details and conventions, see [AGENTS.md](AGENTS.md).

### Verifying the Build

As shown above, the development environment features hot-reloading. To build a copy of the release image locally (minimized for production with no reloading), run `task release`, which loads it into Docker as `readwillbe:<version>`.

Then run:

```bash
docker run -p 8080:8080 \
-e READWILLBE_DB_PATH="/tmp/readwillbe.db" \
-e READWILLBE_LOG_LEVEL=debug \
readwillbe:<version>
```

### Releasing

Releases are git tags; there is no version file. From `main` at `origin/main`:

```bash
task release:tag TAG=v0.2.0
```

The tag runs `.github/workflows/release.yml`, which calls the app-base release
workflow: it publishes `ghcr.io/jwhumphries/readwillbe:v0.2.0` once, then pushes
chart `0.2.0` to `oci://ghcr.io/jwhumphries/charts/readwillbe` pinned to that
image's digest. Deploy by bumping the chart version wherever it is pinned (see
[docs/helm.md](docs/helm.md)). fly.io deploys are off.
