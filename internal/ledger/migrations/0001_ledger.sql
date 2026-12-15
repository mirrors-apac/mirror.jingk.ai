CREATE TABLE days (
    day        date PRIMARY KEY,
    source     text NOT NULL CHECK (source IN ('metrics', 'estimate')),
    closed_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE daily_traffic (
    day       date   NOT NULL REFERENCES days (day) ON DELETE CASCADE,
    repo      text   NOT NULL,
    country   text   NOT NULL,
    protocol  text   NOT NULL,
    bytes     bigint NOT NULL CHECK (bytes >= 0),
    requests  bigint NOT NULL CHECK (requests >= 0),
    PRIMARY KEY (day, repo, country, protocol)
);

CREATE TABLE daily_machines (
    day       date   PRIMARY KEY REFERENCES days (day) ON DELETE CASCADE,
    machines  bigint NOT NULL CHECK (machines >= 0)
);

CREATE TABLE daily_country_machines (
    day       date   NOT NULL REFERENCES days (day) ON DELETE CASCADE,
    country   text   NOT NULL,
    machines  bigint NOT NULL CHECK (machines >= 0),
    PRIMARY KEY (day, country)
);

CREATE TABLE daily_releases (
    day       date   NOT NULL REFERENCES days (day) ON DELETE CASCADE,
    distro    text   NOT NULL,
    release   text   NOT NULL,
    machines  bigint NOT NULL CHECK (machines >= 0),
    PRIMARY KEY (day, distro, release)
);
