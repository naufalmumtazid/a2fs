-- DOWN migration

DROP VIEW  IF EXISTS v_facts;

-- Indexes on facts are dropped automatically with the table,
-- but listed here for clarity if you ever need to drop them alone:
-- DROP INDEX IF EXISTS idx_facts_concept;
-- DROP INDEX IF EXISTS idx_facts_filing;

DROP TABLE IF EXISTS facts;
DROP TABLE IF EXISTS dimension_sets;
DROP TABLE IF EXISTS periods;
DROP TABLE IF EXISTS units;
DROP TABLE IF EXISTS concepts;
DROP TABLE IF EXISTS namespaces;
DROP TABLE IF EXISTS filings;
DROP TABLE IF EXISTS entities;