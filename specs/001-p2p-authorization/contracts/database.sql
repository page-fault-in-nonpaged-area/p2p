-- 0001.sql: all tables of p2p-m. Postgres 15 or newer, encoding UTF8, no extension.
-- p2p-m runs this file at its first start, as its own database user. That user then owns everything here.

-- ===== 1. What the API shows. People can repair these tables with SQL. =====

CREATE TABLE apps (
    id                  text COLLATE "C" PRIMARY KEY CHECK (id ~ '^app_[a-z0-9]+$'),
    name                text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    metadata            jsonb NOT NULL DEFAULT '{}'
        CHECK (jsonb_typeof(metadata) = 'object'
            AND NOT jsonb_path_exists(metadata, 'strict $.* ? (@.type() != "string")', silent => true)),
    -- SHA-256 of the secret, and of the three passes made from it. The secret itself is never stored.
    secret_digest       bytea NOT NULL UNIQUE CHECK (octet_length(secret_digest) = 32),
    app_pass_digest     bytea NOT NULL UNIQUE CHECK (octet_length(app_pass_digest) = 32),
    data_pass_digest    bytea NOT NULL UNIQUE CHECK (octet_length(data_pass_digest) = 32),
    publish_pass_digest bytea NOT NULL UNIQUE CHECK (octet_length(publish_pass_digest) = 32),
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE locks (
    id              text COLLATE "C" PRIMARY KEY CHECK (id ~ '^lock_[a-z0-9]+$'),
    name            text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    description     text NOT NULL CHECK (char_length(description) BETWEEN 1 AND 4000),
    metadata        jsonb NOT NULL DEFAULT '{}'
        CHECK (jsonb_typeof(metadata) = 'object'
            AND NOT jsonb_path_exists(metadata, 'strict $.* ? (@.type() != "string")', silent => true)),
    current_version bigint,                       -- NULL: no version is current
    highest_version bigint NOT NULL DEFAULT 0,    -- highest number that this lock ever had
    next_version    bigint NOT NULL DEFAULT 1,    -- a deleted number never comes back
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- No bundle can hold a higher number.
    CHECK (highest_version >= 0 AND next_version > highest_version AND next_version <= 9007199254740991)
);

-- Which app may do what with which lock.
CREATE TABLE associations (
    lock_id text COLLATE "C" NOT NULL REFERENCES locks ON DELETE CASCADE,
    app_id  text COLLATE "C" NOT NULL REFERENCES apps ON DELETE CASCADE,
    access  text NOT NULL CHECK (access IN ('use', 'read', 'read_write', 'owner')),
    since   bigint NOT NULL DEFAULT 0,            -- number of the change that gave it, or that last lowered it
    PRIMARY KEY (lock_id, app_id)
);
CREATE INDEX associations_app ON associations (app_id);

-- Requests that wait for an owner. A table of its own, so that a request never counts as access by mistake.
CREATE TABLE association_requests (
    lock_id  text COLLATE "C" NOT NULL REFERENCES locks ON DELETE CASCADE,
    app_id   text COLLATE "C" NOT NULL REFERENCES apps ON DELETE CASCADE,
    asks_for text NOT NULL CHECK (asks_for IN ('use', 'read', 'read_write', 'owner')),
    reason   text CHECK (char_length(reason) BETWEEN 1 AND 1000),
    asked_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (lock_id, app_id)
);
CREATE INDEX association_requests_app ON association_requests (app_id);

-- Each different policy file one time. The last CHECK refuses every change of a stored file.
CREATE TABLE policy_files (
    sha256  bytea PRIMARY KEY,
    content text NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 262144),
    facts   json NOT NULL,                        -- FACTS of the file, so that p2p-m need not run it to show them
    CHECK (sha256 = sha256(convert_to(content, 'UTF8')))
);

CREATE TABLE policy_versions (
    lock_id          text COLLATE "C" NOT NULL REFERENCES locks ON DELETE CASCADE,
    version          bigint NOT NULL CHECK (version BETWEEN 1 AND 9007199254740990),
    policy_sha256    bytea NOT NULL REFERENCES policy_files,
    contract         json NOT NULL,
    description      text NOT NULL CHECK (char_length(description) BETWEEN 1 AND 4000),
    -- Where the policy came from. All three are NULL if the team sent its own file.
    built_in         text,                        -- such as caller_listed/1
    shared_policy_id text,                        -- no reference, because it stays after a deletion
    shared_by        text,                        -- the app that shared it. NULL: the master key
    published_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (lock_id, version),
    CHECK (built_in IS NULL OR shared_policy_id IS NULL),
    CHECK (shared_by IS NULL OR shared_policy_id IS NOT NULL)
);
CREATE INDEX policy_versions_file ON policy_versions (policy_sha256);
ALTER TABLE locks ADD FOREIGN KEY (id, current_version) REFERENCES policy_versions (lock_id, version);

CREATE TABLE shared_policies (
    id            text COLLATE "C" PRIMARY KEY CHECK (id ~ '^policy_[a-z0-9]+$'),
    app_id        text COLLATE "C" REFERENCES apps ON DELETE CASCADE,    -- NULL: shared with the master key
    name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    description   text NOT NULL CHECK (char_length(description) BETWEEN 1 AND 4000),
    policy_sha256 bytea NOT NULL REFERENCES policy_files,
    contract      json NOT NULL,
    shared_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX shared_policies_app ON shared_policies (app_id);
CREATE INDEX shared_policies_file ON shared_policies (policy_sha256);

-- The data of each policy version: one row for each data set that its contract names.
CREATE TABLE policy_data (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    lock_id     text COLLATE "C" NOT NULL,
    version     bigint NOT NULL,
    name        text COLLATE "C" NOT NULL CHECK (name ~ '^[a-z][a-z0-9_]{0,63}$'),
    filled      boolean NOT NULL DEFAULT false,   -- true also with no entries. The API lists the others in missing_data
    -- p2p-m counts the rest itself. The first four are numbers of changes.
    changed     bigint NOT NULL DEFAULT 0,        -- last change of an entry in this version
    all_changed bigint NOT NULL DEFAULT 0,        -- last change of all entries in this version
    revision    bigint NOT NULL DEFAULT 0,        -- last change of this data set in any version of the lock
    forgotten   bigint NOT NULL DEFAULT 0,        -- highest number that is gone from removed_entries
    entry_count bigint NOT NULL DEFAULT 0,
    entry_bytes bigint NOT NULL DEFAULT 0,
    UNIQUE (lock_id, version, name),
    -- p2p-m stores a large upload under a temporary name first. DEFERRABLE, so that nobody else waits for it.
    FOREIGN KEY (lock_id, version) REFERENCES policy_versions ON DELETE CASCADE DEFERRABLE
);

-- The data that decides, one row for each key. Example: key {acme,42}, value ["billing-admin"].
CREATE TABLE policy_data_entries (
    policy_data_id bigint NOT NULL REFERENCES policy_data ON DELETE CASCADE,
    key            text[] COLLATE "C" NOT NULL CHECK (array_ndims(key) = 1 AND array_lower(key, 1) = 1
        AND cardinality(key) > 0 AND array_position(key, NULL) IS NULL AND '' <> ALL (key)
        -- An index of Postgres takes no more: 2,600 bytes, and each part of the key counts 8 more.
        AND octet_length(array_to_string(key, '')) + 8 * cardinality(key) <= 2600),
    value          json NOT NULL,                 -- json, because jsonb turns 2.5e+06 into a whole number
    changed        bigint NOT NULL DEFAULT 0,     -- number of the last change of this entry
    PRIMARY KEY (policy_data_id, key)
);

-- ===== 2. What p2p-m needs for itself. Nobody edits these tables. =====

CREATE TABLE schema_migrations (
    version    int PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

-- One row. Every change locks it first and takes the next number.
CREATE TABLE installation (
    one               boolean PRIMARY KEY DEFAULT true CHECK (one),
    id                text NOT NULL CHECK (id ~ '^installation_[a-z0-9]+$'),
    series            bigint NOT NULL,            -- a bundle has the number <series>-<count>
    count             bigint NOT NULL,            -- number of the newest change
    changed_by_hand   bigint NOT NULL DEFAULT 0,  -- number of the newest change by hand of a version, a data set, or an entry
    counted_in        xid8,                       -- transaction of that person, so that it takes one number only
    recounted         bigint NOT NULL DEFAULT 0,  -- p2p-m counts all sums again if this is lower than changed_by_hand
    bundle_bytes      bigint NOT NULL DEFAULT 0,  -- for the limit on the whole bundle
    master_key_digest bytea NOT NULL CHECK (octet_length(master_key_digest) = 32),
    revision_key      bytea NOT NULL CHECK (octet_length(revision_key) = 32)     -- makes the revisions. It opens nothing
);

-- One row. Whoever makes a bundle release locks it.
CREATE TABLE bundle_release (
    one            boolean PRIMARY KEY DEFAULT true CHECK (one),
    root           bytea,                         -- signed root of the last bundle. NULL: none yet
    built          bigint NOT NULL DEFAULT 0,     -- root has every change up to this number
    released       bigint NOT NULL DEFAULT 0,     -- the storage has every change up to this number
    done_at        timestamptz NOT NULL DEFAULT '-infinity',
    cleaned_at     timestamptz NOT NULL DEFAULT '-infinity',
    problem        text CHECK (problem IN ('no_answer', 'key_refused', 'other_bundle', 'root_gone', 'wrong_content')),
    problem_detail text                           -- for wrong_content: which lock, version, data set, and key
);

-- How the last release cut each data set into files. p2p-m can make it again at any time.
CREATE TABLE bundle_parts (
    policy_data_id bigint NOT NULL,               -- no foreign key, because a deletion would then wait for a running release
    first_key      text[] COLLATE "C" NOT NULL,
    entry_count    int NOT NULL,
    size           bigint NOT NULL,
    sha256         bytea NOT NULL,
    PRIMARY KEY (policy_data_id, first_key)
);

-- Keys of removed entries, for 30 days, so that an old upload cannot bring them back.
CREATE TABLE removed_entries (
    policy_data_id bigint NOT NULL REFERENCES policy_data ON DELETE CASCADE,
    key            text[] COLLATE "C" NOT NULL,
    changed        bigint NOT NULL,
    removed_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (policy_data_id, key)
);
CREATE INDEX removed_entries_age ON removed_entries (removed_at);

-- Lines of the log of changes that p2p-m has not sent yet.
CREATE TABLE change_log (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    line text NOT NULL
);

-- ===== 3. Triggers =====

-- A change by hand takes a number like every other change, so it goes out with the next bundle.
-- It also leaves a line in the log: time, database user, table, and operation, but no values.
-- p2p-m logs in as the owner of the tables, and says in each transaction: SET LOCAL p2p.program = 'p2p-m'.
CREATE FUNCTION count_change_by_hand() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
    IF session_user = current_user AND coalesce(current_setting('p2p.program', true), '') = 'p2p-m' THEN
        RETURN NULL;
    END IF;
    UPDATE installation
        SET count = count + 1, counted_in = pg_current_xact_id()
        WHERE counted_in IS DISTINCT FROM pg_current_xact_id();
    IF TG_TABLE_NAME IN ('policy_versions', 'policy_data', 'policy_data_entries') THEN
        UPDATE installation SET changed_by_hand = count;
    END IF;
    -- A forgotten COMMIT must not stop everybody else.
    PERFORM set_config('idle_in_transaction_session_timeout', '15s', true);
    INSERT INTO change_log (line)
        SELECT row_to_json(r) FROM (
            SELECT 'changed_by_hand' AS kind,
                'chg_' || left(replace(gen_random_uuid()::text, '-', ''), 26) AS id,
                to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"') AS time,
                'database' AS credential, session_user AS database_user,
                series || '-' || count AS bundle, TG_TABLE_NAME AS "table", lower(TG_OP) AS operation
            FROM installation) r;
    RETURN NULL;
END $$;

CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON apps
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();
CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON locks
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();
CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON associations
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();
CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON association_requests
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();
CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON policy_files
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();
CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON policy_versions
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();
CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON shared_policies
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();
CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON policy_data
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();
CREATE TRIGGER by_hand BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON policy_data_entries
    FOR EACH STATEMENT EXECUTE FUNCTION count_change_by_hand();

-- A policy file goes when nothing uses it any more.
CREATE FUNCTION delete_unused_policy_file() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
    IF NOT EXISTS (SELECT FROM policy_versions WHERE policy_sha256 = OLD.policy_sha256)
        AND NOT EXISTS (SELECT FROM shared_policies WHERE policy_sha256 = OLD.policy_sha256) THEN
        DELETE FROM policy_files WHERE sha256 = OLD.policy_sha256;
    END IF;
    RETURN NULL;
END $$;
CREATE TRIGGER delete_unused_policy_file AFTER DELETE OR UPDATE OF policy_sha256 ON policy_versions
    FOR EACH ROW EXECUTE FUNCTION delete_unused_policy_file();
CREATE TRIGGER delete_unused_policy_file AFTER DELETE OR UPDATE OF policy_sha256 ON shared_policies
    FOR EACH ROW EXECUTE FUNCTION delete_unused_policy_file();

-- These functions run with the rights of p2p-m. Nobody else may tie them to a table of their own.
REVOKE EXECUTE ON FUNCTION count_change_by_hand(), delete_unused_policy_file() FROM PUBLIC;

INSERT INTO schema_migrations (version) VALUES (1);
