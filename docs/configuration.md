# Configuration

dredge reads one YAML file, `/etc/dredge.yaml`. Another file can be used with `--config`.

Unknown fields are errors. Restart dredge after a change.

```yaml
schedule: "12:00"

docker_socket: /var/run/docker.sock
database: /data/dredge.db

web:
  listen: ":8080"
  username: admin
  password: change-me
  login_attempts: 5
  block_for: 1h
  trusted_proxies:
    - 192.168.1.10
  mcp_token: 64-characters-from-openssl-rand

alert:
  min_severity: high

influxdb:
  url: https://influxdb.example:8086
  org: home
  bucket: dredge
  token: write-token

log:
  level: info
  loki:
    url: https://loki.example:3100/loki/api/v1/push
    basic_auth:
      username: loki
      password: secret
```

## General

| Option | Description |
|---|---|
| `schedule` | `HH:MM` of the daily scan, default `12:00`, in the time zone of `TZ`. A missed scan runs at start. |
| `docker_socket` | Default `/var/run/docker.sock`. Whoever can use this socket has root access to the host. |
| `database` | SQLite file, default `/data/dredge.db`. App icons are kept next to it. |

## web

The page with the findings. Without this section there is no page.

| Option | Description |
|---|---|
| `listen` | Address and port, default `:8080`. |
| `username`, `password` | Required. Changing them logs everybody out. |
| `login_attempts` | Wrong passwords before an address is blocked, default `5`. `-1` means no limit. |
| `block_for` | How long the block lasts, default `1h`. A restart ends all blocks. |
| `trusted_proxies` | Addresses or networks of reverse proxies. |
| `mcp_token` | At least 32 characters, turns on [MCP](#mcp). |

The page works over HTTP and HTTPS. Behind a reverse proxy set `trusted_proxies`, otherwise every visitor has the address of the proxy and one block stops them all. The `failed login` line in the log shows the address dredge sees.

### MCP

An assistant can read the findings at `/mcp`, but cannot change anything. It gets the counts per app and searches the findings, also the ignored ones with their reasons.

Make a token with `openssl rand -hex 32`, set it as `mcp_token` and add the server to your assistant, for example to Claude Code:

```bash
claude mcp add --transport http --scope user dredge https://dredge.example/mcp \
  --header "Authorization: Bearer <token>"
```

The token goes with every request, so use HTTPS. Wrong tokens block an address like wrong passwords.

## alert

| Option | Description |
|---|---|
| `min_severity` | `low`, `medium`, `high` or `critical`, default `high`. From it up a finding with a fix is urgent. Actively exploited ones (CISA KEV) always are. |

## influxdb

Keeps the history of the counts in InfluxDB 2, to see in Grafana whether there are more or fewer vulnerabilities. Without this section nothing is kept.

| Option | Description |
|---|---|
| `url` | Address of InfluxDB, `http` or `https`. |
| `org`, `bucket` | Both have to exist. |
| `token` | Needs only to write to the bucket. |
| `ca_file` | Certificate of a local CA. |
| `insecure_skip_verify` | `true` accepts any TLS certificate. |

After every scan, also of one server, each app and server gets a point in the measurement `vulnerabilities`, with the tag `app`. A CVE counts once per app, however many packages it is in.

| Field | CVEs |
|---|---|
| `total` | All. |
| `fixable` | With a fix. |
| `urgent` | Urgent, see [alert](#alert). |
| `exploited` | Actively exploited. |
| `ignored` | Ignored ones. The fields above leave them out. |
| `failed_images` | Not CVEs: images that were not scanned. |

When InfluxDB cannot be reached, the log says so and that point is missing.

## log

The container log always gets everything. This section also sends it to Grafana Loki.

| Option | Description |
|---|---|
| `level` | `debug`, `info`, `warn` or `error`, default `info`. `warn` drops the line about a finished scan, `error` also the one about new findings. |
| `loki.url` | Push endpoint, `http` or `https`. Redirects are not followed. |
| `loki.timeout` | Time to wait for Loki, default `3s`. |
| `loki.basic_auth` | `username` and `password`. |
| `loki.ca_file` | Certificate of a local CA. |
| `loki.insecure_skip_verify` | `true` accepts any TLS certificate. |
| `loki.labels` | Labels added to `job` and `host`. |

Each line has the labels `job=dredge`, `host` (the hostname of the container) and those of `loki.labels`.

## What leaves the host

- Grype looks for a newer vulnerability database before a scan. When it cannot, there is no scan.
- App icons come from [dashboard-icons](https://github.com/homarr-labs/dashboard-icons) through jsDelivr, which therefore sees the names of apps and images. Apps with an icon added on the settings page are not looked up.
- Logs go to your Loki, and the counts to your InfluxDB.
- dredge logs in to your [servers](servers.md) over SSH and gets the list of their packages.

Images and package lists are matched locally and are not sent anywhere.
