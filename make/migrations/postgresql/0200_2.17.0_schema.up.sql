/*
Add the scan_policy table for system-level scan policies, which scan the artifacts
selected by their filters on a cron schedule or on demand.

filters and trigger hold JSON documents; their schema is defined by the Go model
in src/pkg/scan/policy/model.
*/
CREATE TABLE IF NOT EXISTS scan_policy (
    id SERIAL PRIMARY KEY NOT NULL,
    name varchar(255) NOT NULL,
    description text,
    enabled boolean NOT NULL DEFAULT true,
    filters varchar(4096),
    trigger varchar(1024),
    creator varchar(255),
    creation_time timestamp DEFAULT CURRENT_TIMESTAMP,
    update_time timestamp DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT unique_scan_policy_name UNIQUE (name)
);
