"""Check directed production imports between the modules in go.work."""

import json
import os
import subprocess
import sys
from graphlib import CycleError, TopologicalSorter
from pathlib import Path


def check_modules(go: str, patterns: list[str], system: str, arch: str) -> None:
    # Resolve packages with Go's build constraints. A go.mod require can be
    # transitive or test-only and does not establish a production import.
    fields = '{{.Module.Path}}{{"\\t"}}{{.ImportPath}}{{"\\t"}}{{join .Imports " "}}'
    output = subprocess.check_output(
        [go, "list", "-buildvcs=false", "-tags=axern_contract", "-f", fields, *patterns],
        env={**os.environ, "GOOS": system, "GOARCH": arch},
        text=True,
    )
    packages = {}
    for line in output.splitlines():
        module, package, imports = line.split("\t")
        packages[package] = (module, imports.split())

    dependencies = TopologicalSorter()
    examples = {}
    for package, (module, imports) in packages.items():
        dependencies.add(module)
        for target in imports:
            if target in packages and (other := packages[target][0]) != module:
                dependencies.add(module, other)
                examples[module, other] = (package, target)

    try:
        dependencies.prepare()
    except CycleError as err:
        # graphlib reports predecessor order. Show the actual imports on each edge.
        cycle = list(reversed(err.args[1]))
        witnesses = [examples[a, b] for a, b in zip(cycle, cycle[1:])]
        details = "\n".join(f"  {source} imports {target}" for source, target in witnesses)
        raise SystemExit(f"{system}/{arch} Go workspace module cycle:\n{details}") from err
    print(f"{system}/{arch} Go workspace imports: {len(packages)} packages, {len(examples)} module edges")


def main() -> None:
    go = sys.argv[1] if len(sys.argv) > 1 else "go"
    workspace = json.loads(subprocess.check_output([go, "work", "edit", "-json"]))
    patterns = [str(Path(member["DiskPath"]).resolve() / "...") for member in workspace["Use"]]
    for system in ("linux", "darwin"):
        for arch in ("amd64", "arm64"):
            check_modules(go, patterns, system, arch)


if __name__ == "__main__":
    main()
