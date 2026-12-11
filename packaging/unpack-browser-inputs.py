"""Copy exact regular files from a browser release input bundle."""
from pathlib import Path
import re
import shutil
import sys
import tarfile

required = {"firefox.deb", "edge.deb", "opera.deb", "geckodriver", "msedgedriver", "operadriver", "SHA256SUMS"}
target = Path(sys.argv[2])
target.mkdir(parents=True, exist_ok=False)
with tarfile.open(sys.argv[1], "r:gz") as archive:
    entries = archive.getmembers()
    if len(entries) != len(required) or {part.name for part in entries} != required or not all(part.isfile() for part in entries):
        raise SystemExit("Browser inputs must be seven named regular files at the archive root")
    with archive.extractfile("SHA256SUMS") as manifest:
        lines = manifest.read(4097).decode("ascii").splitlines()
    matches = [re.fullmatch(r"[0-9a-fA-F]{64} [ *]([a-z.]+)", line) for line in lines]
    if len(lines) != 6 or not all(matches) or {entry[1] for entry in matches} != required - {"SHA256SUMS"}:
        raise SystemExit("SHA256SUMS must list all six browser inputs exactly once")
    for part in entries:
        with archive.extractfile(part) as source, (target / part.name).open("xb") as destination:
            shutil.copyfileobj(source, destination)
