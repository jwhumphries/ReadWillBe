# Docker Configuration

This guide explains how to configure and run the ReadWillBe container using Docker.

## Prerequisites

- Docker installed

## Configuration Methods

You can configure the application using environment variables or a configuration file.

### Method 1: Environment Variables (Recommended)

Environment variables must be prefixed with `READWILLBE_`.

| Variable                       | Description                                       | Default               | Required |
| ------------------------------ | ------------------------------------------------- | --------------------- | :------: |
| `READWILLBE_PORT`              | Port to listen on                                 | `:8080`               |    No    |
| `READWILLBE_DB_PATH`           | Path to SQLite database                           | `./tmp/readwillbe.db` |    No    |
| `READWILLBE_LOG_LEVEL`         | Logging level (`debug`, `info`, `warn`, `error`)  | `info`                |    No    |
| `READWILLBE_ALLOW_SIGNUP`      | Allow new user registration                       | `true`                |    No    |
| `READWILLBE_SEED_DB`           | Seed sample data (dev builds only)                | `false`               |    No    |
| `READWILLBE_HOSTNAME`          | Public base URL (e.g. `https://read.example.com`) | -                     |    No    |
| `READWILLBE_SECURE_COOKIES`    | Mark cookies Secure; set when served over https   | `false`               |    No    |
| `READWILLBE_VAPID_PUBLIC_KEY`  | Web push public key (see README)                  | -                     |    No    |
| `READWILLBE_VAPID_PRIVATE_KEY` | Web push private key                              | -                     |    No    |
| `TZ`                           | Timezone (e.g., `America/New_York`)               | -                     |    No    |

The `readwillbe.yaml` at the repo root (port 3000, signup off) applies only
when the binary runs from the repo root.

#### Email Configuration (Optional)

Set `READWILLBE_EMAIL_PROVIDER` to `smtp` or `resend`. Also set
`READWILLBE_HOSTNAME` to your public base URL, scheme included, or the links
inside each digest email will not resolve.

**SMTP:**

- `READWILLBE_SMTP_HOST`
- `READWILLBE_SMTP_PORT` (Default: 587)
- `READWILLBE_SMTP_USERNAME`
- `READWILLBE_SMTP_PASSWORD`
- `READWILLBE_SMTP_FROM`
- `READWILLBE_SMTP_TLS` (`starttls`, `tls`, `none`)

**Resend:**

- `READWILLBE_RESEND_API_KEY`
- `READWILLBE_RESEND_FROM`

#### Example `docker run`

```bash
docker run -d \
  -p 8080:8080 \
  -v $(pwd)/data:/data \
  -e READWILLBE_DB_PATH="/data/readwillbe.db" \
  ghcr.io/jwhumphries/readwillbe:vX.Y.Z
```

### Method 2: Configuration File

Mount a `readwillbe.yaml` file into the container and pass it with `--config`.

1.  **Create `readwillbe.yaml`**:

    ```yaml
    port: ':8080'
    log_level: 'info'
    db_path: '/data/readwillbe.db'
    allow_signup: true
    ```

2.  **Run with volume mount**:

    ```bash
    docker run -d \
      -p 8080:8080 \
      -v $(pwd)/readwillbe.yaml:/config/readwillbe.yaml:ro \
      -v $(pwd)/data:/data \
      ghcr.io/jwhumphries/readwillbe:vX.Y.Z --config /config/readwillbe.yaml
    ```
