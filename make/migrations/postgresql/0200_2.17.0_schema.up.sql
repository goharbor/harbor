/*
Serve the paginated tag listing of the registry API (GET /v2/<name>/tags/list?n=&last=) from an index.
The listing sorts and compares tag names with COLLATE "C", which the unique_tag index on
(repository_id, name) in the database collation can't serve.
*/
CREATE INDEX IF NOT EXISTS idx_tag_repository_id_name_c ON tag (repository_id, name COLLATE "C");
