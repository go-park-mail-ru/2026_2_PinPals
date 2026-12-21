"""Generate a local override for the existing PostgreSQL 16 data volume.
Does not start, stop, remove or write to containers or volumes.
"""
import json
from pathlib import Path
import re
import subprocess

TARGET = "/var/lib/postgresql/data"


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True).strip()


def override(mounts):
    hits = [m for m in mounts if m["Destination"] == TARGET]
    if len(hits) != 1 or hits[0]["Type"] != "volume":
        raise SystemExit("No unique Docker volume mounted at PGDATA. No changes.")
    name = hits[0]["Name"]
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]*", name):
        raise SystemExit("Unrecognized volume name. No changes.")
    return f"""# Keep this file with the local .env for every subsequent Compose run.
services:
  postgres:
    volumes:
      - existing_pg16:{TARGET}
volumes:
  existing_pg16:
    external: true
    name: "{name}"
"""


def main():
    if not Path("docker-compose.yaml").is_file():
        raise SystemExit("Run in the backend directory.")
    if any(Path(f"{base}.override.{ext}").exists()
           for base in ("compose", "docker-compose") for ext in ("yaml", "yml")):
        raise SystemExit("Existing Compose override found. Merge manually.")
    cid = docker("compose", "ps", "-q", "postgres")
    if not cid or len(cid.splitlines()) != 1:
        raise SystemExit("Expected one running postgres service in this Compose project.")
    version = docker("exec", cid, "cat", TARGET+"/PG_VERSION")
    if version != "16":
        raise SystemExit("Expected PostgreSQL 16. No changes.")
    data = override(json.loads(docker("inspect", "--format", "{{json .Mounts}}", cid)))
    path = Path("docker-compose.override.yaml")
    with path.open("x", encoding="utf-8") as file:
        file.write(data)
    print(path, "created. Verify docker compose config before starting services.")


if __name__ == "__main__":
    main()
