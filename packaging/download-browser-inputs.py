"""Assemble the Linux AMD64 bundle inputs from pinned vendor releases."""
import gzip
import hashlib
import io
from pathlib import Path
import sys
import tarfile
from urllib.request import urlopen
import zipfile

target = Path(sys.argv[1])
target.mkdir(parents=True, exist_ok=False)

def download(url):
    with urlopen(url, timeout=90) as response:
        return response.read()

def verify(data, digest):
    if hashlib.sha256(data).hexdigest() != digest:
        raise RuntimeError("Browser input checksum mismatch")
    return data

def deb(base, index, name, version):
    entries = download(f"{base}/{index}")
    if index.endswith(".gz"):
        entries = gzip.decompress(entries)
    for entry in entries.decode().split("\n\n"):
        fields = dict(line.split(": ", 1) for line in entry.splitlines() if ": " in line and not line.startswith(" "))
        if fields.get("Package") == name and fields.get("Version") == version and fields.get("Architecture") == "amd64":
            return verify(download(f"{base}/{fields['Filename']}"), fields["SHA256"])
    raise RuntimeError(f"Vendor archive no longer lists {name} {version}")

def zip_binary(data, suffix):
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        matches = [name for name in archive.namelist() if name.rsplit("/", 1)[-1] == suffix]
        if len(matches) != 1:
            raise RuntimeError(f"Expected one {suffix} binary")
        return archive.read(matches[0])

packages = (
    ("firefox.deb", "https://packages.mozilla.org/apt", "dists/mozilla/main/binary-amd64/Packages", "firefox", "162.0~build1"),
    ("edge.deb", "https://packages.microsoft.com/repos/edge", "dists/stable/main/binary-amd64/Packages.gz", "microsoft-edge-stable", "159.0.4402.55-1"),
    ("opera.deb", "https://deb.opera.com/opera-stable", "dists/stable/non-free/binary-amd64/Packages.gz", "opera-stable", "142.0.6098.32"),
)
for filename, base, index, name, version in packages:
    print(f"Fetching {name} {version}", flush=True)
    (target / filename).write_bytes(deb(base, index, name, version))

gecko = verify(download("https://github.com/mozilla/geckodriver/releases/download/v0.37.1/geckodriver-v0.37.1-linux64.tar.gz"),
               "e815130ea95983e162ae91843b48d3a3ce991735635fce83a647afde21e09f7e")
with tarfile.open(fileobj=io.BytesIO(gecko), mode="r:gz") as archive:
    (target / "geckodriver").write_bytes(archive.extractfile("geckodriver").read())
edge = download("https://msedgedriver.microsoft.com/159.0.4402.55/edgedriver_linux64.zip")
(target / "msedgedriver").write_bytes(zip_binary(edge, "msedgedriver"))
opera = verify(download("https://github.com/operasoftware/operachromiumdriver/releases/download/v.159.0.8154.34/operadriver_linux64.zip"),
               "73b878b85f9a67bf21bcb914b8bce3aceb50157d195ed1607ec4770365bf1001")
(target / "operadriver").write_bytes(zip_binary(opera, "operadriver"))
(target / "SHA256SUMS").write_text("".join(
    f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n" for path in sorted(target.iterdir())
))
