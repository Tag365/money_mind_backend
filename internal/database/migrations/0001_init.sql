-- Initial schema, modelled on the Drift tables in Tag365/money_mind
-- (lib/database/models). Differences from the app, on purpose:
--   * IDs are UUIDs the client generates, so a retried POST can't create a
--     duplicate (issue #1).
--   * Money is integer cents (bigint), never a floating point type (#1).
--   * A statement's tags are rows in statement_tags instead of a JSON list.

CREATE TABLE accounts (
    id            uuid PRIMARY KEY,
    name          text        NOT NULL CHECK (name <> ''),
    type          text        NOT NULL CHECK (type IN ('debit', 'credit_card')),
    -- Sum of amount_cents of all the account's statements, kept up to date in
    -- the same transaction as every statement write.
    balance_cents bigint      NOT NULL DEFAULT 0,
    -- Closed accounts keep their statements but take no new ones.
    closed        boolean     NOT NULL DEFAULT false,
    -- Day of the month a credit card's billing period closes on; NULL means
    -- the last day of the month.
    closing_day   smallint    CHECK (closing_day BETWEEN 1 AND 31),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tags (
    id        uuid PRIMARY KEY,
    name      text   NOT NULL UNIQUE CHECK (name <> ''),
    -- ARGB as in Flutter's Color.toARGB32(); default is grey 0xFF9E9E9E.
    color     bigint NOT NULL DEFAULT 4288585374,
    parent_id uuid   REFERENCES tags (id)
);

CREATE TABLE recurrences (
    id        uuid PRIMARY KEY,
    -- Payment date of occurrence 0. Occurrence n is computed from start_at,
    -- not from the previous one, so clamped month ends don't drift.
    start_at  timestamptz NOT NULL,
    unit      text        NOT NULL CHECK (unit IN ('day', 'week', 'month', 'year')),
    every     integer     NOT NULL CHECK (every > 0),
    -- Occurrences already created, i.e. the index of the next one.
    generated integer     NOT NULL DEFAULT 0,
    stopped   boolean     NOT NULL DEFAULT false
);

CREATE TABLE statements (
    id            uuid PRIMARY KEY,
    account_id    uuid        NOT NULL REFERENCES accounts (id),
    title         text        NOT NULL,
    amount_cents  bigint      NOT NULL,
    payment_date  timestamptz NOT NULL,
    use_date      timestamptz NOT NULL,
    note          text        NOT NULL DEFAULT '',
    recurrence_id uuid        REFERENCES recurrences (id),
    -- The other side of a transfer; both statements point at each other.
    -- DEFERRABLE lets one transaction insert both before the check runs.
    transfer_id   uuid        REFERENCES statements (id) DEFERRABLE INITIALLY DEFERRED,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX statements_account_payment_date ON statements (account_id, payment_date DESC);
CREATE INDEX statements_recurrence ON statements (recurrence_id) WHERE recurrence_id IS NOT NULL;

CREATE TABLE statement_tags (
    statement_id uuid NOT NULL REFERENCES statements (id) ON DELETE CASCADE,
    tag_id       uuid NOT NULL REFERENCES tags (id),
    PRIMARY KEY (statement_id, tag_id)
);

-- App settings as key/value pairs.
CREATE TABLE settings (
    key   text PRIMARY KEY,
    value text NOT NULL
);
