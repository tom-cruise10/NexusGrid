# Nexus Grid release packaging

The GitHub repository contains the grid server, UI, browser image sources, configuration manager, and browser MCP gateway. Keep their source directories as ordinary directories in the GitHub repository so GitHub Actions can use them as build contexts. Preserve upstream license and attribution files. Keep local database files, credentials, and checked-out browser packages out of Git.

The release workflow publishes two Linux images. Each tested release receives its versioned tag and a `latest` alias. Use the `components` input to publish one image independently:

| Image | Contents |
| --- | --- |
| `ghcr.io/<owner>/<repo>/grid:<release>` | Nexus Grid core and UI. The core listens on loopback inside the container, and only the UI gateway is exposed. |
| `ghcr.io/<owner>/<repo>/browsers:<release>` | Chrome, Firefox, Microsoft Edge, and Opera with their drivers. The grid selects one browser per container using its server-side `NEXUS_BROWSER` setting. |

**Publish Nexus Chrome image** checks Google Chrome for Testing for new versions and updates `chrome:latest` on Stable runs without an exact version override. Use a tested AMD64 Chrome image digest from that workflow as `chrome_image` when running **Build Nexus Grid release images**. By default the workflow downloads pinned Firefox, Edge, Opera, and their drivers from vendor sources. To override those inputs, supply a release asset named `browser-inputs-linux-amd64.tar.gz` containing the exact AMD64 files below at the archive root:

- `firefox.deb` from Mozilla, `edge.deb`, and `opera.deb`.
- Matching executables `geckodriver`, `msedgedriver`, and `operadriver`.
- A `SHA256SUMS` manifest covering all six files.

Use vendor-provided packages and matching drivers. The workflow verifies their checksums and launches all four browsers against a local WebDriver fixture before uploading. It publishes images only. Existing browser sessions and the running grid configuration stay as they are. Set package visibility according to your distribution rights and deployment requirements.

The Compose file and browser catalog default to the NexusGrid GHCR `latest` tags. For a pinned deployment, replace those references with the published digests. Put the browser catalog in the configured directory as `browsers.json`. The example maps all four browser names to the same image digest but each session starts its own container. When clients request exact browser versions, configure the tested versions as catalog keys. The separate managed MCP gateway remains optional and can be configured with `NEXUS_GRID_BROWSER_MCP_URI`.

Before rollout, back up the current browser catalog, SQLite volume, and artifact paths. Keep the previous image digests and configuration. Validate the new container on a separate network and loopback port before updating the HTTPS proxy.

## Docker Desktop on Mac and Linux ARM64

The shared `grid:latest` and `chrome:latest` tags publish Linux AMD64 and
Linux ARM64 variants after both architectures pass their smoke tests. Docker
Desktop selects AMD64 on Intel Macs and ARM64 on Apple Silicon.

On ARM64, copy `browsers.arm64.example.json` to `browsers.json` in
`NEXUS_GRID_CONFIG_DIR` for the native Chrome image. The four-browser
`browsers:latest` bundle and its `browsers.example.json` catalog target AMD64.

### Opera with Selenium 4

Use the following `alwaysMatch` capabilities for an Opera session. Grid uses
`selenoid:options.browserName` to select the Opera catalog entry and forwards
the Chrome-compatible capabilities that OperaDriver expects.

```json
{
  "browserName": "chrome",
  "goog:chromeOptions": {"binary": "/usr/bin/opera", "w3c": true},
  "selenoid:options": {"browserName": "opera"}
}
```
