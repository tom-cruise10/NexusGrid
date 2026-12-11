# Nexus Chrome image workflow

The workflow in `.github/workflows/nexus-chrome.yml` runs on the repository's default branch twice daily at 06:19 and 18:19 UTC. It looks up Chrome for Testing Stable, downloads matching Chrome and ChromeDriver archives for Linux AMD64, and checks a new image before publication. Run **Publish Nexus Chrome image** manually to select another channel or a known exact version.

New versions are published as `ghcr.io/<owner>/<repository>/chrome:<full-version>`. The workflow logs in with GitHub's repository token and uses `packages: write` permission. Existing packages need to grant the workflow repository access. The job summary records the image digest. Pin that digest in the production browser catalog after validation.

The image uses the Nexus staging launcher and CDP bridge. The CI smoke test launches isolated headless and VNC-enabled sessions, navigates a local fixture, checks the Chrome and ChromeDriver versions, and verifies the CDP upgrade and VNC handshake. These checks cover the image; they do not qualify the production grid, update its catalog, or restart it. The local release test requires the same `SYS_ADMIN` capability as the current staging Chrome sandbox configuration.

When transferring this to a new repository, keep the `nexus-chrome/` and `selenium/base/xseld/main.go` paths relative to the workflow checkout. The repository and package names are derived from the GitHub repository automatically.
