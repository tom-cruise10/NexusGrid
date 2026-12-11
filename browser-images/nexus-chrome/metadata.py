"""Print the version and official Linux AMD64 URLs from a Chrome for Testing feed."""
import json
import re
import sys

channel, requested = sys.argv[1:]
metadata = json.load(sys.stdin)
entry = metadata if requested else metadata["channels"][channel]
version = entry["version"]
if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+", version) or (requested and requested != version):
    raise SystemExit("Invalid Chrome version in feed")
print(version)
for artifact in ("chrome", "chromedriver"):
    expected = f"https://storage.googleapis.com/chrome-for-testing-public/{version}/linux64/{artifact}-linux64.zip"
    candidates = [item["url"] for item in entry["downloads"][artifact] if item["platform"] == "linux64"]
    if candidates != [expected]:
        raise SystemExit(f"Unexpected download URL for {artifact}")
    print(expected)
