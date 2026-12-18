-- The first version of the database. Change it in migrations.go, not here.

-- A finding is the same one after an update, so neither the image nor the version identify it.
CREATE TABLE IF NOT EXISTS findings (
    app        TEXT    NOT NULL,
    cve        TEXT    NOT NULL,
    package    TEXT    NOT NULL,
    version    TEXT    NOT NULL,
    image      TEXT    NOT NULL,
    severity   TEXT    NOT NULL,
    fixed_in   TEXT    NOT NULL,
    exploited  INTEGER NOT NULL,
    url        TEXT    NOT NULL,
    first_seen INTEGER NOT NULL,
    last_seen  INTEGER NOT NULL,
    alerted    INTEGER NOT NULL,
    seen       INTEGER NOT NULL, -- Marked as read on the page.
    PRIMARY KEY (app, cve, package)
);

-- Every app has a row here, also one without findings.
CREATE TABLE IF NOT EXISTS images (
    app       TEXT    NOT NULL,
    name      TEXT    NOT NULL,
    packages  INTEGER NOT NULL,
    failed    INTEGER NOT NULL,
    last_seen INTEGER NOT NULL,
    PRIMARY KEY (app, name)
);

CREATE TABLE IF NOT EXISTS ignores (
    app       TEXT    NOT NULL,
    cve       TEXT    NOT NULL,
    reason    TEXT    NOT NULL,
    until     INTEGER NOT NULL, -- 0 means no end date.
    until_fix INTEGER NOT NULL,
    PRIMARY KEY (app, cve)
);

CREATE TABLE IF NOT EXISTS last_scan (
    id       INTEGER PRIMARY KEY CHECK (id = 1),
    finished INTEGER NOT NULL,
    images   INTEGER NOT NULL,
    failed   INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS secret (
    id    INTEGER PRIMARY KEY CHECK (id = 1),
    value BLOB    NOT NULL
);

-- Refresh tokens that still work.
CREATE TABLE IF NOT EXISTS tokens (
    id      TEXT    PRIMARY KEY,
    expires INTEGER NOT NULL
);

-- Machines that are scanned over SSH.
CREATE TABLE IF NOT EXISTS servers (
    name        TEXT    PRIMARY KEY,
    address     TEXT    NOT NULL,
    host_key    TEXT    NOT NULL, -- Empty until the first connection.
    unreachable INTEGER NOT NULL -- It did not answer the last time.
);

-- The private key that dredge logs in to the servers with.
CREATE TABLE IF NOT EXISTS ssh_key (
    id      INTEGER PRIMARY KEY CHECK (id = 1),
    private BLOB    NOT NULL
);

-- What every server sent at its last scan, compressed, to be checked while it is off.
CREATE TABLE IF NOT EXISTS server_lists (
    server TEXT PRIMARY KEY,
    list   BLOB NOT NULL
);
