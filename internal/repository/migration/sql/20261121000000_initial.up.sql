CREATE TABLE IF NOT EXISTS emiten (
  code text PRIMARY KEY,
  name text
);

CREATE TABLE IF NOT EXISTS filing (
  id bigserial PRIMARY KEY,
  emiten_code text NOT NULL REFERENCES emiten(code),
  fiscal_year integer NOT NULL,
  quarter text NOT NULL CHECK (quarter IN ('Q1', 'Q2', 'Q3', 'FY')),
  period_end date NOT NULL,
  template text NOT NULL DEFAULT 'unknown',
  roles text[],
  source_url text,
  source_sha256 text,
  loaded_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (emiten_code, fiscal_year, quarter)
);

CREATE TABLE IF NOT EXISTS concept (
  name text PRIMARY KEY
);

CREATE TABLE IF NOT EXISTS concept_label (
  concept text NOT NULL REFERENCES concept(name),
  lang text NOT NULL,
  label text,
  PRIMARY KEY (concept, lang)
);

CREATE TABLE IF NOT EXISTS fact (
  id bigserial PRIMARY KEY,
  filing_id bigint NOT NULL REFERENCES filing(id) ON DELETE CASCADE,
  concept text NOT NULL,
  period_start date,
  period_end date NOT NULL,
  unit text,
  value numeric NOT NULL,
  decimals integer,
  dimensions jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS fact_filing_concept_idx ON fact (filing_id, concept);
CREATE INDEX IF NOT EXISTS fact_concept_period_idx ON fact (concept, period_end);
CREATE INDEX IF NOT EXISTS fact_dims_gin ON fact USING gin (dimensions);

CREATE TABLE IF NOT EXISTS role_template (
  role_code text PRIMARY KEY,
  template text NOT NULL
);

CREATE TABLE IF NOT EXISTS metric (
  code text PRIMARY KEY,
  name_id text,
  name_en text,
  kind text NOT NULL CHECK (kind IN ('flow', 'stock'))
);

CREATE TABLE IF NOT EXISTS metric_component (
  metric_code text NOT NULL REFERENCES metric(code),
  concept text NOT NULL,
  PRIMARY KEY (metric_code, concept)
);

CREATE TABLE IF NOT EXISTS financials (
  emiten_code text NOT NULL REFERENCES emiten(code),
  fiscal_year integer NOT NULL,
  quarter text NOT NULL,
  period_end date NOT NULL,
  metric_code text NOT NULL REFERENCES metric(code),
  value numeric,
  unit text,
  filing_id bigint REFERENCES filing(id),
  PRIMARY KEY (emiten_code, fiscal_year, quarter, metric_code)
);
