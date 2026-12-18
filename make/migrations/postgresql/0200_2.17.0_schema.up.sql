/*
Index the artifact digest recorded in execution.extra_attrs.

Listing artifacts with with_sbom_overview=true looks up the latest SBOM execution
of every image index by extra_attrs.artifact.digest. Without an index each lookup
is a sequential scan of the whole execution table, which keeps growing with scan
history. The filter is issued as a standalone sub-query without a vendor_type
condition, so the index must not be partial.

See: https://github.com/goharbor/harbor/issues/21281
*/
CREATE INDEX IF NOT EXISTS idx_execution_extra_attrs_artifact_digest
  ON execution ((extra_attrs -> 'artifact' ->> 'digest'));
