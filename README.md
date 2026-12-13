<p align="center">
  <img src="docs/images/dredge-logo.svg" alt="dredge — See what's beneath." width="360">
</p>

[![license](https://img.shields.io/badge/license-PolyForm_Noncommercial-blue)](LICENSE)
![docker](https://img.shields.io/badge/runs_in-Docker-green)
![language](https://img.shields.io/badge/language-Go_1.27.5-blue)

A self-hosted vulnerability watch for Docker hosts, written in Go.

**dredge scans the images of your running containers every day and tells you when new vulnerabilities worth acting on show up.**

It does not update anything, you decide what to do. A vulnerability is urgent when it is actively exploited, or when it is severe and has a fix.

<p align="center">
  <img src="docs/images/overview.png" alt="Overview page with sample data">
</p>

## Documentation

- [Installation](docs/installation.md)
- [Configuration](docs/configuration.md)

## Features

- Daily scan of every running image, and a scan on demand
- Packages and compiled-in binaries, found with Syft and matched with Grype
- Actively exploited vulnerabilities marked, based on CISA KEV
- Logs to Grafana Loki, with one line per scan about new urgent findings
- Web page with findings grouped by app and package, search and filters
- Read marks, and ignoring with a reason, an end date or until a fix appears
- Images that could not be checked are never shown as clean
- Login with a block after failed attempts
- Read-only MCP server for assistants, behind a token
- One YAML file and one SQLite database

## Technologies

- Go 1.27.5
- Syft and Grype
- SQLite
- Lit, without a build step
