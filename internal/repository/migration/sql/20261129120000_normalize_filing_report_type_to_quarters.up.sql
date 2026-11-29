-- Normalize IDX filing labels to quarter labels: H1 -> Q2, 9M -> Q3, FY -> Q4.
DO $$
DECLARE
    con_name text;
BEGIN
    FOR con_name IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_attribute a
          ON a.attrelid = c.conrelid
         AND a.attnum = ANY (c.conkey)
        WHERE c.conrelid = 'filings'::regclass
          AND c.contype = 'c'
          AND a.attname = 'report_type'
    LOOP
        EXECUTE format('ALTER TABLE filings DROP CONSTRAINT %I', con_name);
    END LOOP;
END $$;

UPDATE filings SET report_type = 'Q2' WHERE report_type = 'H1';
UPDATE filings SET report_type = 'Q3' WHERE report_type = '9M';
UPDATE filings SET report_type = 'Q4' WHERE report_type = 'FY';

ALTER TABLE filings
    ADD CONSTRAINT filings_report_type_check
    CHECK (report_type IN ('Q1', 'Q2', 'Q3', 'Q4'));
