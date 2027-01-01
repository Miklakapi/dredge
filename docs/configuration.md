# Configuration

dredge works without a config file. To change the defaults, give it a YAML file at `/etc/dredge.yaml`, or another one with `--config`. Unknown fields are errors. Restart dredge after a change.

```yaml
schedule: "12:00"

docker_socket: /var/run/docker.sock
database: /data/dredge.db

web:
  listen: ":8080"
  login_attempts: 5
  block_for: 1h
  trusted_proxies:
    - 192.168.1.10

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
| `schedule` | `HH:MM` of the daily run, default `12:00`, in the time zone of `TZ`. It scans for vulnerabilities and looks for newer versions. A missed run happens at start. |
| `docker_socket` | Default `/var/run/docker.sock`. Whoever can use this socket has root access to the host. |
| `database` | SQLite file, default `/data/dredge.db`. App icons and copies of the [repositories](repositories.md) are kept next to it. |

## web

The page with the findings.

| Option | Description |
|---|---|
| `listen` | Address and port, default `:8080`. |
| `login_attempts` | Wrong passwords before an address is blocked, default `5`. `-1` means no limit. |
| `block_for` | How long the block lasts, default `1h`. A restart ends all blocks. |
| `trusted_proxies` | Addresses or networks of reverse proxies. |

The page works over HTTP and HTTPS. Behind a reverse proxy set `trusted_proxies`, otherwise every visitor has the address of the proxy and one block stops them all. The `failed login` line in the log shows the address dredge sees.

## Login

The first visit sets the password. Until then anybody who reaches the page can set it, so do it right after the installation.

A password has 8 to 72 characters. If you forget it, run `dredge --reset-password` and set a new one. With Compose it is `docker compose exec dredge dredge --reset-password`. It logs out every device, but keeps the MCP tokens.

A login ends after 30 days without use, and after 180 days at the latest. The settings page lists the logged in devices and logs them out.

Wrong passwords are forgotten `block_for` after the last one, a good login does not reset them. IPv6 addresses are blocked by their `/64` network.

## Two-step login

Turn it on in Settings, and every login also asks for a code from an authenticator app. Turning it on logs out the other devices. A reset of the password leaves it on. MCP tokens work without a code.

A code works once. After 5 wrong codes they are blocked for an hour, this cannot be configured. The codes depend on the time, so the clock of the server has to be right. The database keeps their secret unencrypted, so keep its backups private.

To turn it off, enter the password in Settings. There are no recovery codes: if you lose the phone and are not logged in anywhere, run `dredge --disable-totp`, with Compose `docker compose exec dredge dredge --disable-totp`.

## MCP

An assistant can read the findings at `/mcp`, but cannot change anything. It gets the counts per app, searches the findings, also the ignored ones with their reasons, and lists the newer versions of the images, of the packages of the servers and of the dependencies of the repositories.

Add a token on the settings page and the server to your assistant, for example to Claude Code:

```bash
claude mcp add --transport http --scope user dredge https://dredge.example/mcp \
  --header "Authorization: Bearer <token>"
```

The token goes with every request, so use HTTPS. Wrong tokens block an address like wrong passwords.

## Newer versions

Every day, and with the button on the page, dredge asks the registry of each running image for its tags. It compares the running tag only with tags of the same form: `14.2.1` with other `x.y.z` tags, `17.12-bookworm` with other `-bookworm` tags, `v2.38.4` with other `v` tags. Pre-releases like `-rc1` and other variants are never offered.

The page lists, for each image, the newest patch (same major and minor version), the newest minor (same major version) and the newest major one. A new major version is marked, as it may need more than a restart. A number inside the variant, like `pg18` in `1.0.0-pg18-trixie`, counts as a major change.

- A tag like `latest` or `stable` holds no version, so it cannot be followed. The page marks it as a problem, pin a version.
- An image pinned by a digest is listed as not checked. So is one whose registry does not answer, but it keeps the last result it had.
- Registries list the tags a page of 1000 at a time, and dredge reads all the pages, up to 60,000 tags. A bigger repository is not checked. `ghcr.io` lists the tags in the order they were pushed, so when a repository there has more than a page, only the tags after the running one are read. A patch of an older line that was pushed before it may be missed.
- A registry that asks to wait is asked again a few times, after the pause it names.
- The link to the changes comes from the label `org.opencontainers.image.source` of the image. Images without it have none.

The lines go to the log at the level `info`, so Grafana decides what reaches you: `newer image version` with the apps, the image and the versions, once for each new version, and `image versions not checked` with the reason, once for each change of it. The [servers](servers.md#newer-packages) log `newer package versions` with the number of packages and of security updates, and `server updates not checked` with the reason, on the same terms.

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

After every scan, also of one server or repository, each app, server and repository gets a point in the measurement `vulnerabilities`, with the tag `app`. A CVE counts once per app, however many packages it is in.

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
| `level` | `debug`, `info`, `warn` or `error`, default `info`. `warn` drops the line about a finished scan and the ones about newer versions, `error` also the one about new findings. |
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
- The registries of the running images, such as Docker Hub or ghcr.io, are asked for the tags of each image. They see the names of the images, and nothing else.
- Logs go to your Loki, and the counts to your InfluxDB.
- dredge logs in to your [servers](servers.md) over SSH and gets the list of their packages and of those with a newer version.
- Your [repositories](repositories.md) are downloaded from their git servers, and the names of their direct dependencies are sent to [public registries](repositories.md#newer-versions).

Images, package lists and code are matched locally and are not sent anywhere.
