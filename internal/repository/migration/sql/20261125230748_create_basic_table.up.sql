-- Who filed
CREATE TABLE entities (
    id            SERIAL PRIMARY KEY,
    code          VARCHAR(10)  NOT NULL UNIQUE,   -- AADI
    name          VARCHAR(255) NOT NULL           -- PT Adaro Andalan Indonesia Tbk
);

-- Which filing (one row per entity + fiscal year + report type)
CREATE TABLE filings (
    id            BIGSERIAL PRIMARY KEY,
    entity_id     INT         NOT NULL REFERENCES entities(id),
    fiscal_year   SMALLINT    NOT NULL,
    report_type   VARCHAR(5)  NOT NULL CHECK (report_type IN ('Q1','H1','9M','FY')),
    period_end    DATE        NOT NULL,           -- e.g. 2026-03-31
    UNIQUE (entity_id, fiscal_year, report_type)
);

-- Taxonomy lookups
CREATE TABLE namespaces (
    id   SERIAL PRIMARY KEY,
    uri  VARCHAR(255) NOT NULL UNIQUE
);

CREATE TABLE concepts (
    id            SERIAL PRIMARY KEY,
    namespace_id  INT          NOT NULL REFERENCES namespaces(id),
    name          VARCHAR(255) NOT NULL,          -- EntityName, Revenue, ...
    UNIQUE (namespace_id, name)
);

CREATE TABLE units (
    id    SERIAL PRIMARY KEY,
    code  VARCHAR(50) NOT NULL UNIQUE             -- IDR, USD, shares, ...
);

-- Time spans, shared by many facts
CREATE TABLE periods (
    id            SERIAL PRIMARY KEY,
    period_type   VARCHAR(10) NOT NULL CHECK (period_type IN ('instant','duration')),
    start_date    DATE,                           -- NULL for instant
    end_date      DATE NOT NULL,
    UNIQUE NULLS NOT DISTINCT (period_type, start_date, end_date),
    CHECK ((period_type = 'instant'  AND start_date IS NULL)
        OR (period_type = 'duration' AND start_date IS NOT NULL))
);

-- Dimension combinations (only for facts that have one)
CREATE TABLE dimension_sets (
    id    SERIAL PRIMARY KEY,
    raw   TEXT NOT NULL UNIQUE
);

-- The actual numbers
CREATE TABLE facts (
    id               BIGSERIAL PRIMARY KEY,
    filing_id        BIGINT NOT NULL REFERENCES filings(id),
    concept_id       INT    NOT NULL REFERENCES concepts(id),
    period_id        INT    NOT NULL REFERENCES periods(id),
    dimension_set_id INT    REFERENCES dimension_sets(id),   -- NULL = no dimension
    unit_id          INT    REFERENCES units(id),
    value_numeric    NUMERIC(28,4),
    value_text       TEXT,
    UNIQUE NULLS NOT DISTINCT (filing_id, concept_id, period_id, dimension_set_id),
    category      VARCHAR(50)  NOT NULL          -- other_or_dei, balance_sheet, ...
);

CREATE INDEX idx_facts_filing  ON facts (filing_id);
CREATE INDEX idx_facts_concept ON facts (concept_id, period_id);