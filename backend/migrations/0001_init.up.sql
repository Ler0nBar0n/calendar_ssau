CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,
    full_name     TEXT        NOT NULL,
    role          TEXT        NOT NULL DEFAULT 'student',
    group_name    TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_role_check CHECK (role IN ('student', 'organizer', 'admin'))
);

CREATE TABLE categories (
    id   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL,
    CONSTRAINT categories_name_key UNIQUE (name)
);

CREATE TABLE events (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title       TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    location    TEXT        NOT NULL DEFAULT '',
    category_id BIGINT      NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    starts_at   TIMESTAMPTZ NOT NULL,
    ends_at     TIMESTAMPTZ NOT NULL,
    capacity    INTEGER,
    status      TEXT        NOT NULL DEFAULT 'draft',
    created_by  BIGINT      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT events_time_order_check CHECK (ends_at > starts_at),
    CONSTRAINT events_capacity_check CHECK (capacity IS NULL OR capacity > 0),
    CONSTRAINT events_status_check CHECK (status IN ('draft', 'published', 'cancelled'))
);
CREATE INDEX idx_events_starts_at ON events (starts_at);
CREATE INDEX idx_events_category_id ON events (category_id);
CREATE INDEX idx_events_status ON events (status);
CREATE INDEX idx_events_title_trgm ON events USING GIN (title gin_trgm_ops);

CREATE TABLE registrations (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id   BIGINT      NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status     TEXT        NOT NULL DEFAULT 'registered',
    attended   BOOLEAN,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT registrations_event_user_key UNIQUE (event_id, user_id),
    CONSTRAINT registrations_status_check CHECK (status IN ('registered', 'cancelled'))
);
CREATE INDEX idx_registrations_user_id ON registrations (user_id);

CREATE TABLE personal_plans (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id   BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title     TEXT        NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at   TIMESTAMPTZ NOT NULL,
    note      TEXT        NOT NULL DEFAULT '',
    CONSTRAINT personal_plans_time_order_check CHECK (ends_at > starts_at)
);
CREATE INDEX idx_personal_plans_user_starts ON personal_plans (user_id, starts_at);

CREATE TABLE document_templates (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind      TEXT    NOT NULL,
    file_path TEXT    NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    CONSTRAINT document_templates_kind_check CHECK (kind IN ('exemption', 'thanks', 'memo'))
);

CREATE TABLE documents (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind       TEXT        NOT NULL,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    event_id   BIGINT      REFERENCES events (id) ON DELETE SET NULL,
    docx_path  TEXT        NOT NULL,
    pdf_path   TEXT        NOT NULL,
    created_by BIGINT      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT documents_kind_check CHECK (kind IN ('exemption', 'thanks', 'memo'))
);
CREATE INDEX idx_documents_user_id ON documents (user_id);
CREATE INDEX idx_documents_event_id ON documents (event_id);
