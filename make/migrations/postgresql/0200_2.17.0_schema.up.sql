/*
The Security Hub vulnerability list filters vulnerability_record by registration_uuid and
pages it with "order by cvss_score_v3 desc nulls last". With only single-column indexes,
Postgres sorts every record of the scanner before it can apply the limit, which takes over
a minute once the table holds millions of rows. Issue #24514.
*/
CREATE INDEX IF NOT EXISTS idx_vulnerability_record_reg_uuid_cvss_v3
  ON vulnerability_record (registration_uuid, cvss_score_v3 DESC NULLS LAST, id);
