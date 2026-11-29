-- Restore the previous IDX filing labels.
ALTER TABLE filings DROP CONSTRAINT IF EXISTS filings_report_type_check;

UPDATE filings SET report_type = 'H1' WHERE report_type = 'Q2';
UPDATE filings SET report_type = '9M' WHERE report_type = 'Q3';
UPDATE filings SET report_type = 'FY' WHERE report_type = 'Q4';

ALTER TABLE filings
    ADD CONSTRAINT filings_report_type_check
    CHECK (report_type IN ('Q1', 'H1', '9M', 'FY'));
