# Servers

dredge checks other machines over SSH: Debian, Ubuntu and Raspberry Pi OS, AMD64 or ARM64. Each of them needs the `dredge-probe` package, which brings Syft along and installs the security updates of the system at night.

## Add a server

1. Install the package. This adds the APT repository of dredge and installs from it:

   ```bash
   curl -fsSL https://miklakapi.github.io/dredge/install.sh | sudo bash
   ```

   Or install a package downloaded from the [releases](https://github.com/Miklakapi/dredge/releases) with `sudo apt install ./dredge-probe_<version>_<arch>.deb`.

2. Let dredge in: copy the command from its settings page, under **Key of dredge**, and run it on the server:

   ```bash
   sudo dredge-probe set-key "ssh-ed25519 AAAA…"
   ```

3. On the settings page add the server with its name and address.

## How dredge gets in

It logs in as the user `dredge`, which the package creates. Its key is tied to `dredge-probe scan`, without root. What dredge asks for is passed on to it, and only `scan` and `updates` are accepted. A scan takes a few minutes on a small machine like a Raspberry Pi.

The private key is kept unencrypted in the database, so protect the data volume of dredge. The key of a server is remembered at the first connection, and another one is refused until the address is changed. Add a server only from a network you trust: whoever sits between dredge and the server at the first connection could be remembered instead, and then send a list of packages that hides the vulnerabilities.

A server that does not answer is not an error. The packages it had at its last scan are checked against the newest vulnerabilities, so it can get new findings while it is off.

## Newer packages

Checking for updates also asks each server which of its packages have a newer version, as `apt` would install them, and lists them on the Updates page. Scanning for CVEs does not ask, so a server has a button for each of the two. The security updates install themselves at night, so the list holds mostly the rest. `dredge-probe` is on it too, as the nightly updates leave it out.

The list is as fresh as the last `apt update` of the server, which the nightly updates run. A server that is off keeps its last list, marked as not up to date.

A `dredge-probe` older than 1.2.0 cannot answer this. The server is shown as not checked, update the package. Scanning for CVEs works with it as before.

## Automatic updates

The package sets up `unattended-upgrades`:

- **What:** the security updates of Debian or Ubuntu, on Debian also its point releases, and everything from the Raspberry Pi repository, which does not separate security updates.
- **When:** at midnight. A machine which was off catches up after it starts.
- **Restart:** at 01:00, only when an update needs it, also when somebody is logged in.

A package whose new version would ask about a config file you have changed is skipped, update it by hand. What was installed is in `/var/log/unattended-upgrades/`.

To change the settings, add your own file, for example `/etc/apt/apt.conf.d/99local`:

```
Unattended-Upgrade::Automatic-Reboot "false";
```

The hour is changed with `sudo systemctl edit apt-daily-upgrade.timer`:

```ini
[Timer]
OnCalendar=
OnCalendar=03:00
```

## Update

dredge and `dredge-probe` are released together, under one version. The nightly updates leave `dredge-probe` out, so update it after dredge:

```bash
sudo apt update && sudo apt install --only-upgrade dredge-probe
```

## Uninstall

Remove the server on the settings page, then on the machine:

```bash
sudo apt purge dredge-probe
```

This also deletes the user `dredge`. With `apt remove` the automatic updates and restarts stay on.
