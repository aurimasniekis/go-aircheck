-- The catalogue of films, series, people and recordings met on the tracked
-- channels, how they were identified, and what people watch for.

CREATE TABLE media (
    id                INTEGER PRIMARY KEY,
    kind              TEXT NOT NULL CHECK (kind IN ('movie', 'series')),
    title             TEXT NOT NULL,
    original_title    TEXT NOT NULL DEFAULT '',
    original_language TEXT NOT NULL DEFAULT '',
    year              INTEGER NOT NULL DEFAULT 0,
    released_on       TEXT NOT NULL DEFAULT '',
    overview          TEXT NOT NULL DEFAULT '',
    tagline           TEXT NOT NULL DEFAULT '',
    runtime_min       INTEGER NOT NULL DEFAULT 0,
    status            TEXT NOT NULL DEFAULT '',
    certification     TEXT NOT NULL DEFAULT '',
    anime             INTEGER NOT NULL DEFAULT 0 CHECK (anime IN (0, 1)),
    genres            TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(genres)),
    keywords          TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(keywords)),
    countries         TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(countries)),
    companies         TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(companies)),
    poster_url        TEXT NOT NULL DEFAULT '',
    backdrop_url      TEXT NOT NULL DEFAULT '',
    provider          TEXT NOT NULL, -- slug of where this came from
    -- Fields a person set, which a refresh leaves alone: {"title": "..."}.
    overrides         TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(overrides)),
    refreshed_at      INTEGER NOT NULL DEFAULT 0,
    created_at        INTEGER NOT NULL,
    version           INTEGER NOT NULL DEFAULT 1
) STRICT;
CREATE INDEX media_kind_year ON media (kind, year);

CREATE TABLE media_titles (
    media_id   INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    language   TEXT NOT NULL, -- '' when unknown
    title      TEXT NOT NULL,
    search_key TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('original', 'translation', 'alternative', 'broadcast')),
    PRIMARY KEY (media_id, search_key, language)
) STRICT, WITHOUT ROWID;
CREATE INDEX media_titles_key ON media_titles (search_key);

-- entity keeps a film and a series with the same number apart.
CREATE TABLE external_ids (
    namespace   TEXT NOT NULL,
    entity      TEXT NOT NULL, -- movie, series, season, episode, person, artist, recording, release
    external_id TEXT NOT NULL,
    owner_kind  TEXT NOT NULL CHECK (owner_kind IN ('media', 'episode', 'person', 'artist', 'track')),
    owner_id    INTEGER NOT NULL,
    PRIMARY KEY (namespace, entity, external_id, owner_kind, owner_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX external_ids_owner ON external_ids (owner_kind, owner_id);
-- Several local names can be the same artist or recording; the rest are one.
CREATE UNIQUE INDEX external_ids_unique ON external_ids (namespace, entity, external_id) WHERE owner_kind IN ('media', 'episode', 'person');

CREATE TABLE media_ratings (
    media_id     INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    source       TEXT NOT NULL,
    value        REAL NOT NULL,
    scale        REAL NOT NULL,
    votes        INTEGER, -- NULL: the source does not say
    retrieved_at INTEGER NOT NULL,
    PRIMARY KEY (media_id, source)
) STRICT, WITHOUT ROWID;

CREATE TABLE people (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    search_key TEXT NOT NULL,
    image_url  TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX people_key ON people (search_key);

CREATE TABLE credits (
    media_id  INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    role      TEXT NOT NULL CHECK (role IN ('actor', 'director', 'writer', 'creator', 'producer')),
    character TEXT NOT NULL DEFAULT '',
    position  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (media_id, role, person_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX credits_person ON credits (person_id);

CREATE TABLE seasons (
    media_id   INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    provider   TEXT NOT NULL,
    ordering   TEXT NOT NULL DEFAULT 'aired',
    number     INTEGER NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    overview   TEXT NOT NULL DEFAULT '',
    poster_url TEXT NOT NULL DEFAULT '',
    air_date   TEXT NOT NULL DEFAULT '',
    episodes   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (media_id, provider, ordering, number)
) STRICT, WITHOUT ROWID;

CREATE TABLE episodes (
    id          INTEGER PRIMARY KEY,
    media_id    INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    provider    TEXT NOT NULL,
    ordering    TEXT NOT NULL DEFAULT 'aired',
    season      INTEGER NOT NULL,
    number      INTEGER NOT NULL,
    absolute    INTEGER,
    title       TEXT NOT NULL DEFAULT '',
    overview    TEXT NOT NULL DEFAULT '',
    air_date    TEXT NOT NULL DEFAULT '',
    runtime_min INTEGER NOT NULL DEFAULT 0,
    image_url   TEXT NOT NULL DEFAULT '',
    UNIQUE (media_id, provider, ordering, season, number)
) STRICT;

CREATE TABLE match_candidates (
    listing_id     INTEGER NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    provider       TEXT NOT NULL,
    kind           TEXT NOT NULL,
    external_id    TEXT NOT NULL,
    title          TEXT NOT NULL,
    original_title TEXT NOT NULL DEFAULT '',
    year           INTEGER NOT NULL DEFAULT 0,
    overview       TEXT NOT NULL DEFAULT '',
    poster_url     TEXT NOT NULL DEFAULT '',
    confidence     REAL NOT NULL,
    evidence       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(evidence)),
    conflicts      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(conflicts)),
    rejected       INTEGER NOT NULL DEFAULT 0 CHECK (rejected IN (0, 1)),
    PRIMARY KEY (listing_id, provider, kind, external_id)
) STRICT, WITHOUT ROWID;

-- What MusicBrainz knows about local artists and tracks. The local names and
-- plays never change because of it.
CREATE TABLE music_matches (
    owner_kind   TEXT NOT NULL CHECK (owner_kind IN ('artist', 'track')),
    owner_id     INTEGER NOT NULL,
    status       TEXT NOT NULL CHECK (status IN ('unmatched', 'automatic', 'ambiguous', 'manual', 'rejected', 'ignored', 'failed')),
    confidence   REAL NOT NULL DEFAULT 0,
    evidence     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(evidence)),
    external_id  TEXT NOT NULL DEFAULT '',
    name         TEXT NOT NULL DEFAULT '',
    album        TEXT NOT NULL DEFAULT '',
    album_id     TEXT NOT NULL DEFAULT '',
    released_on  TEXT NOT NULL DEFAULT '',
    length_ms    INTEGER NOT NULL DEFAULT 0,
    isrc         TEXT NOT NULL DEFAULT '',
    country      TEXT NOT NULL DEFAULT '',
    artwork_url  TEXT NOT NULL DEFAULT '',
    matched_at   INTEGER NOT NULL,
    PRIMARY KEY (owner_kind, owner_id)
) STRICT, WITHOUT ROWID;

-- Work for the metadata providers. One row per subject, so nothing is
-- queued twice.
CREATE TABLE enrich_jobs (
    id         INTEGER PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('listing', 'media', 'season', 'artist', 'track')),
    subject    TEXT NOT NULL,
    priority   INTEGER NOT NULL DEFAULT 5, -- 1 first
    state      TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'failed')),
    attempts   INTEGER NOT NULL DEFAULT 0,
    next_at    INTEGER NOT NULL,
    last_error TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    UNIQUE (kind, subject)
) STRICT;
CREATE INDEX enrich_jobs_due ON enrich_jobs (state, priority, next_at);

-- Answers of metadata providers, also that there is nothing.
CREATE TABLE metadata_cache (
    key        TEXT PRIMARY KEY,
    provider   TEXT NOT NULL,
    body       BLOB NOT NULL,
    fetched_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX metadata_cache_expiry ON metadata_cache (expires_at);

-- ---- Watchlists ----

CREATE TABLE watchlists (
    id         TEXT PRIMARY KEY,
    slug       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    enabled    INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    rule       TEXT NOT NULL CHECK (json_valid(rule)),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    version    INTEGER NOT NULL DEFAULT 1
) STRICT;

-- subject is what matched once: airing:12 or playback:34.
CREATE TABLE watch_matches (
    id           INTEGER PRIMARY KEY,
    watchlist_id TEXT NOT NULL REFERENCES watchlists (id) ON DELETE CASCADE,
    subject      TEXT NOT NULL,
    airing_id    INTEGER REFERENCES airings (id) ON DELETE CASCADE,
    playback_id  INTEGER REFERENCES playbacks (id) ON DELETE CASCADE,
    state        TEXT NOT NULL CHECK (state IN ('matched', 'pending_metadata', 'withdrawn')),
    announced    INTEGER NOT NULL DEFAULT 0 CHECK (announced IN (0, 1)),
    matched_at   INTEGER NOT NULL,
    UNIQUE (watchlist_id, subject)
) STRICT;
CREATE INDEX watch_matches_at ON watch_matches (matched_at, id);
CREATE INDEX watch_matches_airing ON watch_matches (airing_id);

CREATE TABLE reminders (
    match_id INTEGER NOT NULL REFERENCES watch_matches (id) ON DELETE CASCADE,
    lead_min INTEGER NOT NULL,
    due_at   INTEGER NOT NULL,
    state    TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'sent', 'missed', 'obsolete')),
    done_at  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (match_id, lead_min)
) STRICT, WITHOUT ROWID;
CREATE INDEX reminders_due ON reminders (state, due_at);

-- ---- Limits of API tokens ----

-- A token without a row reads every channel its permissions allow.
CREATE TABLE token_limits (
    token_id     TEXT PRIMARY KEY,
    channels     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(channels)), -- channel ids
    history_days INTEGER NOT NULL DEFAULT 0, -- 0: all of it
    updated_at   INTEGER NOT NULL
) STRICT;
