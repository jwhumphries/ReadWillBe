# Helm chart

`chart/` follows the app-base template. Installing, upgrading, GitOps and
how releases stamp the chart are covered in app-base
[docs/deploy-helm.md](https://github.com/jwhumphries/app-base/blob/main/docs/deploy-helm.md).
Each `vX.Y.Z` tag publishes chart version `X.Y.Z` to
`oci://ghcr.io/jwhumphries/charts/readwillbe`, pinned to the image digest
that release built. Leave `image.digest` and `image.tag` empty in git.

```bash
task deploy:helm CHART_VERSION=0.2.0 VALUES=values-prod.yaml
```

This page lists what ReadWillBe adds to the template's values.

## Environment (`env`)

Plain `READWILLBE_*` variables, documented in [docker.md](docker.md). The
chart sets `READWILLBE_DB_PATH` to `<persistence.path>/readwillbe.db`.

| Key                             | Default                 |
| ------------------------------- | ----------------------- |
| `env.READWILLBE_PORT`           | `":8080"`               |
| `env.READWILLBE_LOG_LEVEL`      | `info`                  |
| `env.READWILLBE_ALLOW_SIGNUP`   | `"true"`                |
| `env.READWILLBE_SEED_DB`        | `"false"`               |
| `env.READWILLBE_HOSTNAME`       | `http://localhost:8080` |
| `env.READWILLBE_SECURE_COOKIES` | `"true"`                |
| `env.TZ`                        | `America/New_York`      |

Set `env.READWILLBE_HOSTNAME` to the public base URL, scheme included: it
builds the links inside each digest email. `TZ` is the zone the notification
worker compares each user's notification time against.

## Secrets

The VAPID and email credentials are read by key, each optional:
`vapid-public-key`, `vapid-private-key`, `smtp-password`, `resend-api-key`.

- `secrets.existingSecret`: a Secret holding those keys. Recommended.
- Otherwise the chart renders a Secret from `secrets.vapidPublicKey`,
  `secrets.vapidPrivateKey`, `secrets.smtpPassword` and
  `secrets.resendApiKey`.
- `existingSecret` (the template's key) also works: every key of that Secret
  becomes an environment variable, so its keys are `READWILLBE_*` names.

## Email

`email.provider` is `smtp`, `resend` or empty (off).

- SMTP: `email.smtp.host`, `port`, `username`, `from`, `tls`
  (`none`, `starttls` or `tls`).
- Resend: `email.resend.from`.

## Persistence

`persistence.path` (default `/data`) is where the volume is mounted and the
database lives. `persistence.existingClaim` mounts a PVC you manage.

## Example `values-prod.yaml`

```yaml
ingress:
  enabled: true
  hosts:
    - host: read.example.com
      paths:
        - path: /
          pathType: Prefix

env:
  READWILLBE_HOSTNAME: https://read.example.com

secrets:
  existingSecret: readwillbe-app-secret

email:
  provider: resend
  resend:
    from: ReadWillBe <noreply@example.com>
```
