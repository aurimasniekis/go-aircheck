-- Providers, channels, what radio stations played and what television
-- channels schedule. Times are INTEGER Unix milliseconds in UTC.

-- A configured connection to a source of broadcasts or of metadata.
CREATE TABLE providers (
    id          TEXT PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    family      TEXT NOT NULL CHECK (family IN ('broadcast', 'metadata')),
    type        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    enabled     INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    endpoint    TEXT NOT NULL DEFAULT '',
    regions     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(regions)),
    -- How often to collect, in seconds. 0: the provider's default.
    interval_s  INTEGER NOT NULL DEFAULT 0,
    secret      BLOB, -- sealed API key or token
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    version     INTEGER NOT NULL DEFAULT 1
) STRICT;

-- What the server learns about a provider while using it. Apart from the
-- configuration, so a request does not make an edited form stale.
CREATE TABLE provider_health (
    provider_id     TEXT PRIMARY KEY REFERENCES providers (id) ON DELETE CASCADE,
    state           TEXT NOT NULL,
    last_attempt_at INTEGER NOT NULL DEFAULT 0,
    last_success_at INTEGER NOT NULL DEFAULT 0,
    last_error_at   INTEGER NOT NULL DEFAULT 0,
    last_error      TEXT NOT NULL DEFAULT '',
    failures        INTEGER NOT NULL DEFAULT 0, -- in a row
    requests        INTEGER NOT NULL DEFAULT 0,
    errors          INTEGER NOT NULL DEFAULT 0,
    latency_ms      INTEGER NOT NULL DEFAULT 0,
    retry_at        INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE channels (
    id            TEXT PRIMARY KEY,
    slug          TEXT NOT NULL UNIQUE,
    -- RESTRICT: history never disappears with a provider.
    provider_id   TEXT NOT NULL REFERENCES providers (id) ON DELETE RESTRICT,
    external_id   TEXT NOT NULL,
    name          TEXT NOT NULL,
    original_name TEXT NOT NULL,
    type          TEXT NOT NULL CHECK (type IN ('radio', 'television')),
    description   TEXT NOT NULL DEFAULT '',
    logo_url      TEXT NOT NULL DEFAULT '',
    country       TEXT NOT NULL DEFAULT '',
    region        TEXT NOT NULL DEFAULT '',
    language      TEXT NOT NULL DEFAULT '',
    category      TEXT NOT NULL DEFAULT '',
    timezone      TEXT NOT NULL,
    website       TEXT NOT NULL DEFAULT '',
    -- 0: discovered, but nothing is collected for it.
    enabled       INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    favorite      INTEGER NOT NULL DEFAULT 0 CHECK (favorite IN (0, 1)),
    position      INTEGER NOT NULL DEFAULT 0,
    tags          TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(tags)),
    enrich        INTEGER NOT NULL DEFAULT 1 CHECK (enrich IN (0, 1)),
    publish       INTEGER NOT NULL DEFAULT 1 CHECK (publish IN (0, 1)),
    -- 0: the provider no longer lists it.
    available     INTEGER NOT NULL DEFAULT 1 CHECK (available IN (0, 1)),
    discovered_at INTEGER NOT NULL,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    version       INTEGER NOT NULL DEFAULT 1,
    UNIQUE (provider_id, external_id)
) STRICT;

-- Former slugs, and other names clients may use.
CREATE TABLE channel_aliases (
    alias      TEXT PRIMARY KEY,
    channel_id TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE
) STRICT;
CREATE INDEX channel_aliases_channel ON channel_aliases (channel_id);

CREATE TABLE channel_state (
    channel_id          TEXT PRIMARY KEY REFERENCES channels (id) ON DELETE CASCADE,
    first_success_at    INTEGER NOT NULL DEFAULT 0,
    last_attempt_at     INTEGER NOT NULL DEFAULT 0,
    last_success_at     INTEGER NOT NULL DEFAULT 0,
    last_error_at       INTEGER NOT NULL DEFAULT 0,
    last_error          TEXT NOT NULL DEFAULT '',
    failures            INTEGER NOT NULL DEFAULT 0,
    next_at             INTEGER NOT NULL DEFAULT 0,
    current_playback_id INTEGER REFERENCES playbacks (id) ON DELETE SET NULL
) STRICT;

-- Times without a successful observation. Kept when the observations that
-- showed them are gone.
CREATE TABLE collection_gaps (
    id         INTEGER PRIMARY KEY,
    channel_id TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    from_at    INTEGER NOT NULL,
    to_at      INTEGER NOT NULL,
    reason     TEXT NOT NULL CHECK (reason IN ('provider_outage', 'collector_down', 'imported')),
    UNIQUE (channel_id, from_at)
) STRICT;

-- ---- Radio ----

CREATE TABLE artists (
    id         INTEGER PRIMARY KEY,
    name_key   TEXT NOT NULL UNIQUE,
    search_key TEXT NOT NULL,
    name       TEXT NOT NULL, -- as first observed
    created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE tracks (
    id                INTEGER PRIMARY KEY,
    identity_key      TEXT NOT NULL UNIQUE,
    artist_id         INTEGER REFERENCES artists (id), -- NULL: not music
    title             TEXT NOT NULL,
    title_key         TEXT NOT NULL,
    search_key        TEXT NOT NULL,
    kind              TEXT NOT NULL CHECK (kind IN ('music', 'segment')),
    first_observed_at INTEGER NOT NULL,
    last_observed_at  INTEGER NOT NULL
) STRICT;
CREATE INDEX tracks_artist ON tracks (artist_id);

CREATE TABLE radio_programs (
    id          INTEGER PRIMARY KEY,
    channel_id  TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    name_key    TEXT NOT NULL,
    name        TEXT NOT NULL,
    presenter   TEXT NOT NULL DEFAULT '',
    external_id TEXT NOT NULL DEFAULT '',
    url         TEXT NOT NULL DEFAULT '',
    -- What the station announces: weekdays 1 (Monday) to 7, local HH:MM.
    weekdays    TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(weekdays)),
    starts      TEXT NOT NULL DEFAULT '',
    ends        TEXT NOT NULL DEFAULT '',
    first_at    INTEGER NOT NULL,
    last_at     INTEGER NOT NULL,
    UNIQUE (channel_id, name_key)
) STRICT;

CREATE TABLE playbacks (
    id                  INTEGER PRIMARY KEY,
    channel_id          TEXT NOT NULL REFERENCES channels (id) ON DELETE RESTRICT,
    track_id            INTEGER NOT NULL REFERENCES tracks (id),
    program_id          INTEGER REFERENCES radio_programs (id) ON DELETE SET NULL,
    upstream_uid        TEXT,
    provider_start_at   INTEGER, -- as the station reported it
    start_at            INTEGER NOT NULL, -- provider_start_at, or else first_observed_at
    start_authoritative INTEGER NOT NULL CHECK (start_authoritative IN (0, 1)),
    first_observed_at   INTEGER NOT NULL,
    last_observed_at    INTEGER NOT NULL,
    observation_count   INTEGER NOT NULL DEFAULT 1,
    reason              TEXT NOT NULL CHECK (reason IN ('upstream_event', 'observed_transition', 'initial_observation', 'continuity_gap')),
    uncertain           INTEGER NOT NULL CHECK (uncertain IN (0, 1))
) STRICT;
CREATE UNIQUE INDEX playbacks_uid ON playbacks (channel_id, upstream_uid) WHERE upstream_uid IS NOT NULL;
CREATE INDEX playbacks_channel_start ON playbacks (channel_id, start_at, id);
CREATE INDEX playbacks_start ON playbacks (start_at, id);
CREATE INDEX playbacks_track_start ON playbacks (track_id, start_at);
CREATE INDEX playbacks_program ON playbacks (program_id, start_at);

CREATE TABLE observations (
    id            INTEGER PRIMARY KEY,
    channel_id    TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    observed_at   INTEGER NOT NULL,
    track_id      INTEGER NOT NULL REFERENCES tracks (id),
    playback_id   INTEGER REFERENCES playbacks (id) ON DELETE SET NULL,
    upstream_uid  TEXT,
    upstream_date TEXT,
    program       TEXT,
    fetch_mode    TEXT NOT NULL
) STRICT;
CREATE INDEX observations_channel_at ON observations (channel_id, observed_at);
CREATE INDEX observations_at ON observations (observed_at);
CREATE INDEX observations_playback ON observations (playback_id);

-- ---- Television ----

-- What airings have in common: the same film or programme as a provider lists
-- it. Its identity is found once and holds for every airing.
CREATE TABLE listings (
    id              INTEGER PRIMARY KEY,
    provider_id     TEXT NOT NULL REFERENCES providers (id) ON DELETE RESTRICT,
    key             TEXT NOT NULL,
    title           TEXT NOT NULL, -- cleaned; the airing has the original
    search_key      TEXT NOT NULL,
    category        TEXT NOT NULL, -- movie, series, news, ...
    year            INTEGER NOT NULL DEFAULT 0,
    -- The provider's own entry for it.
    external_id     TEXT NOT NULL DEFAULT '',
    external_kind   TEXT NOT NULL DEFAULT '',
    -- What that entry says, once it was asked for.
    original_title  TEXT NOT NULL DEFAULT '',
    detail_year     INTEGER NOT NULL DEFAULT 0,
    detail_genres   TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(detail_genres)),
    detail_overview TEXT NOT NULL DEFAULT '',
    detailed_at     INTEGER NOT NULL DEFAULT 0,
    media_id        INTEGER REFERENCES media (id) ON DELETE SET NULL,
    match_status    TEXT NOT NULL DEFAULT 'pending' CHECK (match_status IN
                      ('unmatched', 'pending', 'automatic', 'ambiguous', 'manual', 'rejected', 'ignored', 'failed')),
    match_provider  TEXT NOT NULL DEFAULT '',
    confidence      REAL NOT NULL DEFAULT 0,
    evidence        TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(evidence)),
    matched_at      INTEGER NOT NULL DEFAULT 0,
    first_seen_at   INTEGER NOT NULL,
    last_seen_at    INTEGER NOT NULL,
    version         INTEGER NOT NULL DEFAULT 1,
    UNIQUE (provider_id, key)
) STRICT;
CREATE INDEX listings_status ON listings (match_status, category);
CREATE INDEX listings_media ON listings (media_id);

CREATE TABLE airings (
    id             INTEGER PRIMARY KEY,
    channel_id     TEXT NOT NULL REFERENCES channels (id) ON DELETE RESTRICT,
    listing_id     INTEGER NOT NULL REFERENCES listings (id),
    start_at       INTEGER NOT NULL,
    end_at         INTEGER NOT NULL,
    title          TEXT NOT NULL, -- exactly as the provider wrote it
    description    TEXT NOT NULL DEFAULT '',
    category       TEXT NOT NULL,
    genre          TEXT NOT NULL DEFAULT '',
    year           INTEGER NOT NULL DEFAULT 0,
    countries      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(countries)),
    season         INTEGER, -- the broadcaster's numbering
    episode        INTEGER,
    directors      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(directors)),
    actors         TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(actors)),
    age_rating     TEXT NOT NULL DEFAULT '',
    live           INTEGER NOT NULL DEFAULT 0 CHECK (live IN (0, 1)),
    repeat         INTEGER NOT NULL DEFAULT 0 CHECK (repeat IN (0, 1)),
    premiere       INTEGER NOT NULL DEFAULT 0 CHECK (premiere IN (0, 1)),
    url            TEXT NOT NULL DEFAULT '',
    -- removed: a complete later schedule no longer has it.
    status         TEXT NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'removed')),
    -- The listing's identity, or one of its own: media_pinned 1 is for this
    -- airing alone, 2 for every airing of the listing on this channel.
    media_id       INTEGER REFERENCES media (id) ON DELETE SET NULL,
    media_pinned   INTEGER NOT NULL DEFAULT 0 CHECK (media_pinned IN (0, 1, 2)),
    episode_id     INTEGER REFERENCES episodes (id) ON DELETE SET NULL,
    episode_status TEXT NOT NULL DEFAULT '' CHECK (episode_status IN ('', 'automatic', 'ambiguous', 'manual')),
    revision       INTEGER NOT NULL DEFAULT 1,
    missing        INTEGER NOT NULL DEFAULT 0, -- schedules in a row without it
    first_seen_at  INTEGER NOT NULL,
    last_seen_at   INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX airings_slot ON airings (channel_id, start_at) WHERE status = 'scheduled';
CREATE INDEX airings_channel_time ON airings (channel_id, start_at, end_at);
CREATE INDEX airings_time ON airings (start_at, id);
CREATE INDEX airings_media ON airings (media_id, start_at);
CREATE INDEX airings_listing ON airings (listing_id, start_at);
CREATE INDEX airings_episode ON airings (episode_id, start_at);

CREATE TABLE schedule_revisions (
    id          INTEGER PRIMARY KEY,
    airing_id   INTEGER NOT NULL REFERENCES airings (id) ON DELETE CASCADE,
    channel_id  TEXT NOT NULL,
    detected_at INTEGER NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('rescheduled', 'updated', 'removed', 'restored')),
    changes     TEXT NOT NULL CHECK (json_valid(changes)) -- [{field, before, after}]
) STRICT;
CREATE INDEX schedule_revisions_airing ON schedule_revisions (airing_id, detected_at);
CREATE INDEX schedule_revisions_at ON schedule_revisions (detected_at, id);

-- One day of one channel, as collected.
CREATE TABLE schedule_days (
    channel_id   TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    day          TEXT NOT NULL, -- YYYY-MM-DD in the provider's zone
    collected_at INTEGER NOT NULL DEFAULT 0,
    attempted_at INTEGER NOT NULL DEFAULT 0,
    airings      INTEGER NOT NULL DEFAULT 0,
    error        TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (channel_id, day)
) STRICT;

-- How far recurring work has come, so that a restart repeats nothing.
CREATE TABLE cursors (
    name TEXT PRIMARY KEY,
    at   INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

-- ---- Import of the former tracker ----

CREATE TABLE legacy_mappings (
    source      TEXT NOT NULL,
    entity      TEXT NOT NULL,
    legacy_id   INTEGER NOT NULL,
    id          INTEGER NOT NULL,
    imported_at INTEGER NOT NULL,
    PRIMARY KEY (source, entity, legacy_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE imports (
    id          INTEGER PRIMARY KEY,
    source      TEXT NOT NULL,
    file        TEXT NOT NULL,
    sha256      TEXT NOT NULL,
    started_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL DEFAULT 0,
    report      TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(report))
) STRICT;
