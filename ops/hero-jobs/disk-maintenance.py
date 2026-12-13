#!/usr/bin/env python3
"""Bound this deployment's rollback images and unused build cache."""
import argparse
import datetime as dt
import fcntl
import json
from pathlib import Path
import shutil
import subprocess

REPOSITORIES = {"hero-jobs-app", "hero-jobs-web", "hero-jobs-tools"}


def created_at(image):
    return dt.datetime.fromisoformat(image["Created"].replace("Z", "+00:00"))


def rollback_tag(tag):
    repository, _, version = tag.partition(":")
    return repository in REPOSITORIES and version.startswith("before-")


def candidates(images, container_images, now):
    """Keep two recent rollback images per service and every container reference."""
    protected = set(container_images)
    for repository in REPOSITORIES:
        rollbacks = [image for image in images if any(
            tag.startswith(repository + ":before-")
            for tag in image.get("RepoTags") or []
        )]
        protected.update(image["Id"] for image in sorted(
            rollbacks, key=created_at, reverse=True
        )[:2])
    cutoff = now - dt.timedelta(days=14)
    return [image for image in images
            if image["Id"] not in protected
            and created_at(image) < cutoff
            and image.get("RepoTags")
            and all(rollback_tag(tag) for tag in image["RepoTags"])]


def docker_json(*args):
    return json.loads(subprocess.check_output(["docker", *args], text=True))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--apply", action="store_true", help="perform cleanup; default only previews")
    args = parser.parse_args()
    runtime = Path("/opt/hero-jobs")
    with (runtime / "state/deploy.lock").open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            print("Skipped disk maintenance: deployment or maintenance is active", flush=True)
            return
        if (runtime / "state/deploying").exists():
            print("Skipped disk maintenance: deployment marker exists", flush=True)
            return
        ids = sorted(set(subprocess.check_output(["docker", "image", "ls", "-q"], text=True).split()))
        images = docker_json("image", "inspect", *ids) if ids else []
        containers = subprocess.check_output(["docker", "ps", "-aq"], text=True).split()
        used = {c["Image"] for c in docker_json("inspect", *containers)} if containers else set()
        plan = candidates(images, used, dt.datetime.now(dt.timezone.utc))
        print(json.dumps({"apply": args.apply, "remove_tags": [
            tag for image in plan for tag in image["RepoTags"]
        ]}), flush=True)
        if args.apply:
            for image in plan:
                # No force: Docker refuses removal if a container claimed it meanwhile.
                subprocess.run(["docker", "image", "rm", *image["RepoTags"]], check=True)
            subprocess.run(["docker", "builder", "prune", "--force", "--filter",
                            "until=168h", "--max-used-space", "8GB"], check=True)
        disk = shutil.disk_usage(runtime)
        print(json.dumps({"disk_free_bytes": disk.free, "disk_total_bytes": disk.total}), flush=True)
        if disk.free < disk.total * 0.15:
            raise SystemExit("Disk space below 15%; inspect storage before building another release")


if __name__ == "__main__":
    main()
