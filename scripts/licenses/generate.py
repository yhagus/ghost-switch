"""Regenerate the embedded notices from the Go toolchain and pinned modules."""

import json
from pathlib import Path
import subprocess


def go(*args):
    return subprocess.check_output(["go", *args], text=True).strip()


def notices(directory):
    names = ("LICENSE", "COPYING", "NOTICE")
    files = sorted(p for p in directory.iterdir() if p.is_file() and p.name.upper().startswith(names))
    if not files:
        raise ValueError(f"Missing notices in {directory}")
    for path in files:
        text = path.read_text(encoding="utf-8")
        yield path.name + "\n\n" + "\n".join(line.rstrip() for line in text.strip().splitlines())


root = Path(__file__).resolve().parents[2]
modules = json.loads(go("mod", "edit", "-json"))["Require"]
dirs = go("list", "-m", "-f", "{{.Dir}}", *(m["Path"] for m in modules)).splitlines()
parts = ["Ghost Switch third-party licenses", "Go toolchain and standard library"]
goroot = Path(go("env", "GOROOT"))
parts.extend(notices(goroot if (goroot / "LICENSE").exists() else goroot.parent))
if len(dirs) != len(modules) or not all(dirs):
    raise ValueError("Run go mod download before generating notices")
for mod, directory in sorted(zip(modules, dirs), key=lambda item: item[0]["Path"]):
    parts.append(mod["Path"] + " " + mod["Version"])
    parts.extend(notices(Path(directory)))
(root / "internal/licenses/THIRD_PARTY_LICENSES.txt").write_text("\n\n".join(parts) + "\n", encoding="utf-8")
