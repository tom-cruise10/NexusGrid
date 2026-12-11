# Install Nexus Grid with Docker Compose

The root Compose file pulls three services from GitHub Container Registry. The Grid image contains the dashboard and WebDriver API. The two MCP images provide the authenticated MCP gateway and its private browser connector. Grid launches browser workers from the browser catalog as sessions are requested.

## Prepare the host

Use Docker Engine with Docker Compose. Point your DNS name to a reverse proxy with a TLS certificate. Run these commands from a checkout of the repository:

```bash
git clone https://github.com/tom-cruise10/NexusGrid.git
cd NexusGrid
cp .env.example .env
sudo install -d -m 0755 /srv/nexus-grid/video
install -d -m 0700 secrets
(umask 077; openssl rand -hex 24 > secrets/grid-admin-password)
```

Set `NEXUS_GRID_ORIGIN` in `.env` to your real HTTPS origin, such as `https://grid.example.com`, without a trailing slash. Keep the password file private. On first startup, use its contents to sign in as `admin`. Compose creates the accounts volume and Docker networks. Keep the volume to retain accounts and automation tokens across upgrades.

Configure your HTTPS reverse proxy to forward requests to `http://127.0.0.1:18080`. Forward WebSocket upgrades for CDP and VNC. Disable proxy buffering for `/mcp` so MCP responses can stream.

For Nginx, add the map under `http` and the location inside your existing HTTPS `server` block:

```nginx
map $http_upgrade $nexus_connection {
    default upgrade;
    '' close;
}

location / {
    proxy_pass http://127.0.0.1:18080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $nexus_connection;
    proxy_buffering off;
    proxy_read_timeout 3600s;
}
```

## Pull and start

On Linux AMD64, the included catalog uses the Chrome, Firefox, and Edge bundle:

```bash
docker pull ghcr.io/tom-cruise10/nexusgrid/browsers:latest
docker compose pull
docker compose up -d --wait
docker compose ps
```

On Linux ARM64 or Apple Silicon with Docker Desktop, copy the native Chrome catalog and update the MCP version setting before starting:

```bash
cp packaging/browsers.arm64.example.json deployment/browsers.json
# Set NEXUS_GRID_MCP_CHROME_VERSION=stable in .env
docker pull ghcr.io/tom-cruise10/nexusgrid/chrome:latest
docker compose pull
docker compose up -d --wait
```

On Docker Desktop, set `NEXUS_GRID_VIDEO_DIR` to an absolute path shared with Docker and create it before startup. Keep `NEXUS_GRID_MCP_CHROME_VERSION` aligned with a Chrome version key in your browser catalog.

## Connect an automation client

Sign in, create an automation token in Admin, and use `Authorization: Bearer <token>` in the client. Use `https://your-grid.example.com/wd/hub` for WebDriver or `https://your-grid.example.com/mcp` for Streamable HTTP MCP. The connector and MCP gateway have no public ports.

For diagnostics, run `docker compose logs --tail 80 nexus browser-mcp-gateway browser-mcp-connector`. To update the services, repeat the pull and start commands. Back up the accounts volume and browser catalog before changing the deployment.

The [MCP publishing workflow](../.github/workflows/nexus-mcp.yml) tests and publishes `browser-mcp-gateway:latest` and `browser-mcp-connector:latest` for Linux AMD64 and ARM64.
