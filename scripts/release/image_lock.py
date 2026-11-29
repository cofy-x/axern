"""Read the digest lock for the coordinated images in the embedded Compose bundle."""

from pathlib import Path
import re
import sys


INVENTORY = Path(__file__).resolve().parents[2] / "apps/cli/internal/localbundle/assets/images.list"


def image_names() -> dict[str, str]:
    return dict(row.split("=", 1) for row in INVENTORY.read_text().splitlines())


def read_image_lock(path: Path, names: dict[str, str], *, registry: str | None = None) -> dict[str, str]:
    with path.open() as lock:
        raw = lock.read(65_537)
    if len(raw) > 65_536:
        raise ValueError("Oversized release image lock")
    references = {}
    for row in raw.splitlines():
        key, separator, ref = row.partition("=")
        if not separator or key not in names or key in references:
            raise ValueError("Invalid or duplicate image lock key")
        if not re.fullmatch(r"[^\s@;=]+@sha256:[0-9a-f]{64}", ref):
            raise ValueError(f"Expected immutable image reference for {key}")
        if registry is not None and ref.partition("@")[0] != registry + names[key]:
            raise ValueError(f"Unexpected image repository for {key}")
        references[key] = ref
    if references.keys() != names.keys():
        raise ValueError("Incomplete delivery image lock")
    return references


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("usage: image_lock.py IMAGES_LOCK")
    try:
        names = image_names()
        references = read_image_lock(Path(sys.argv[1]), names)
        for key, name in names.items():
            print(key, name, references[key])
    except (ValueError, OSError) as error:
        raise SystemExit(str(error)) from error
