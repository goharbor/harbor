import os
from pathlib import Path

import yaml

from utils.migration import read_conf, search

REPO_ROOT = Path(__file__).resolve().parents[5]
HARBOR_TMPL = REPO_ROOT / "make" / "harbor.yml.tmpl"
TARGET_VERSION = "2.16.0"


def _write_config(path, version, external_redis):
    text = HARBOR_TMPL.read_text().replace("_version: 2.16.0", "_version: {}".format(version), 1)
    lines = [text.rstrip(), "", "external_redis:"]
    for key, value in external_redis.items():
        lines.append("  {}: {}".format(key, value))
    path.write_text("\n".join(lines) + "\n")


def _migrate(input_path, output_path, target=TARGET_VERSION):
    configs = read_conf(str(input_path))
    current_input = str(input_path)
    tmp_files = []
    try:
        for migration in search(configs.get("_version"), target):
            current_output = "{}.{}.tmp".format(output_path, migration.revision)
            migration.migrate(current_input, current_output)
            tmp_files.append(current_output)
            current_input = current_output
        Path(output_path).write_text(Path(current_input).read_text())
    finally:
        for tmp_file in tmp_files:
            if os.path.exists(tmp_file):
                os.remove(tmp_file)


def _load_external_redis(path):
    with open(path) as f:
        return yaml.safe_load(f)["external_redis"]


def test_migrate_preserves_external_redis_sentinel_settings(tmp_path):
    input_cfg = tmp_path / "harbor.yml"
    output_cfg = tmp_path / "harbor.migrated.yml"
    _write_config(
        input_cfg,
        "2.15.0",
        {
            "host": "sentinel1:26379,sentinel2:26379",
            "password": "secret",
            "sentinel_master_set": "mymaster",
            "registry_db_index": 1,
            "jobservice_db_index": 2,
            "trivy_db_index": 9,
            "idle_timeout_seconds": 60,
        },
    )

    _migrate(input_cfg, output_cfg)

    migrated = yaml.safe_load(output_cfg.read_text())
    redis_cfg = migrated["external_redis"]
    assert migrated["_version"] == TARGET_VERSION
    assert redis_cfg["sentinel_master_set"] == "mymaster"
    assert redis_cfg["trivy_db_index"] == 9
    assert redis_cfg["idle_timeout_seconds"] == 60
    assert redis_cfg["registry_db_index"] == 1
    assert redis_cfg["jobservice_db_index"] == 2


def test_migrate_from_older_version_preserves_external_redis_settings(tmp_path):
    input_cfg = tmp_path / "harbor.yml"
    output_cfg = tmp_path / "harbor.migrated.yml"
    _write_config(
        input_cfg,
        "2.8.0",
        {
            "host": "sentinel1:26379,sentinel2:26379",
            "password": "secret",
            "sentinel_master_set": "mymaster",
            "registry_db_index": 1,
            "jobservice_db_index": 2,
            "trivy_db_index": 9,
            "idle_timeout_seconds": 60,
        },
    )

    _migrate(input_cfg, output_cfg)

    redis_cfg = _load_external_redis(output_cfg)
    assert redis_cfg["sentinel_master_set"] == "mymaster"
    assert redis_cfg["trivy_db_index"] == 9
    assert redis_cfg["idle_timeout_seconds"] == 60


def test_migrate_keeps_external_redis_defaults_when_unset(tmp_path):
    input_cfg = tmp_path / "harbor.yml"
    output_cfg = tmp_path / "harbor.migrated.yml"
    _write_config(
        input_cfg,
        "2.15.0",
        {
            "host": "redis:6379",
            "password": "secret",
            "registry_db_index": 1,
            "jobservice_db_index": 2,
        },
    )

    _migrate(input_cfg, output_cfg)

    redis_cfg = _load_external_redis(output_cfg)
    assert "sentinel_master_set" not in redis_cfg
    assert redis_cfg["trivy_db_index"] == 5
    assert redis_cfg["idle_timeout_seconds"] == 30
    assert "#sentinel_master_set:" in output_cfg.read_text()
