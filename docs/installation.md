# Installation

dredge runs as a container next to the ones it watches. It needs about 4 GB of disk, mostly for the vulnerability database.

Create `dredge.yaml`, see [configuration](configuration.md):

```yaml
web:
  username: admin
  password: change-me
```

Then start it with this Compose file:

```yaml
services:
  dredge:
    image: ghcr.io/miklakapi/dredge:latest
    hostname: my-server          # the host label in Loki
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      TZ: Europe/Warsaw          # the time zone of the schedule, UTC without it
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - /path/to/dredge.yaml:/etc/dredge.yaml:ro
      - data:/data

volumes:
  data:
```

```bash
docker compose up -d
```

On TrueNAS paste it into **Apps → Discover Apps → ⋮ → Install via YAML**.

The page is on port 8080. The first scan starts right away and takes longer, because it downloads the database.

## Update

```bash
docker compose pull && docker compose up -d
```

Syft and Grype are part of the image, so this updates them too.
