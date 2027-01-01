<p align="center">
  <img src="docs/images/dredge-logo.svg" alt="dredge — See what's beneath." width="360">
</p>

[![license](https://img.shields.io/badge/license-PolyForm_Noncommercial-blue)](LICENSE)
![docker](https://img.shields.io/badge/runs_in-Docker-green)
![language](https://img.shields.io/badge/language-Go_1.27.5-blue)

A self-hosted vulnerability watch for Docker hosts, Linux servers and git repositories, written in Go.

**dredge scans the images of your running containers, the packages of your servers and the dependencies of your repositories every day, and tells you when new vulnerabilities worth acting on show up.**

Run it on your Docker host, for example TrueNAS: it scans the apps there by itself, other machines once you add them as [servers](docs/servers.md), and your code once you add its [repositories](docs/repositories.md).

dredge also looks for newer versions of all of these, and warns about tags like `latest`. It does not update anything, you decide what to do. A vulnerability is urgent when it is actively exploited, or when it is severe and has a fix.

<p align="center">
  <img src="docs/images/overview.png" alt="Overview page with sample data">
</p>

## Documentation

- [Installation](docs/installation.md)
- [Configuration](docs/configuration.md)
- [Servers](docs/servers.md)
- [Repositories](docs/repositories.md)

## Features

- Daily scan of every running image, and a scan on demand
- Newer patch, minor and major versions of the images, found in their registries, and a warning for tags that hold no version
- Debian-based servers scanned over SSH, added on the settings page, one by one on demand, with the packages that have a newer version listed
- Git repositories with Go, Node, Python and PHP projects, public and private, added on the settings page, with newer versions of their direct dependencies, base images and CI actions
- Packages and compiled-in binaries, found with Syft and matched with Grype
- Actively exploited vulnerabilities marked, based on CISA KEV
- Logs to Grafana Loki, with one line per scan about new urgent findings
- History of the counts in InfluxDB, to chart them in Grafana
- Web page with findings grouped by app and package, search and filters
- Made for phones too, with an icon for the home screen
- Export to CSV, of everything or of one app, server or repository
- Your own icons for apps, added on the settings page
- Read marks, and ignoring with a reason, an end date or until a fix appears
- Images, servers and repositories that could not be checked are not shown as clean
- One password, set on the first visit, with a block after failed attempts
- Optional two-step login with codes from an authenticator app (TOTP)
- List of the logged in devices, to log them out
- Read-only MCP server for assistants, behind tokens made on the settings page
- One SQLite database, and a YAML file only if you need one

## Technologies

- Go 1.27.5
- Syft and Grype
- SQLite
- Lit, without a build step
