# Installation

dredge runs as a container next to the ones it watches. It needs about 4 GB of disk, mostly for the vulnerability database.

Start it with this Compose file, with `X.Y.Z` replaced by the newest version from the [releases](https://github.com/Miklakapi/dredge/releases):

```yaml
services:
  dredge:
    image: ghcr.io/miklakapi/dredge:X.Y.Z
    hostname: my-server          # the host label in Loki
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      TZ: Europe/Warsaw          # the time zone of the schedule, UTC without it
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - data:/data
      # - /path/to/dredge.yaml:/etc/dredge.yaml:ro    # only to change the defaults

volumes:
  data:
```

```bash
docker compose up -d
```

On TrueNAS paste it into **Apps → Discover Apps → ⋮ → Install via YAML**.

Open port 8080 and set the password right away, see [login](configuration.md#login). To change other settings, mount a [config file](configuration.md).

The first scan starts right away and takes longer, because it downloads the database.

## Update

Put the newest version in the Compose file, then:

```bash
docker compose pull && docker compose up -d
```

Syft and Grype are part of the image, so this updates them too. dredge itself shows when a newer version of its own image is out, on the Updates page.
