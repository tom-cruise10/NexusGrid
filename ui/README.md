# Nexus Grid UI

**Browser Automation Engine**


Nexus Grid continues development from the archived Aerokube upstream. The badges above reference upstream releases and CI.

Simple status page with UI updates by SSE,
backed by constant polling of status handle
of [selenoid](https://github.com/aerokube/selenoid) on small go backend.

![ui](docs/img/stats-sessions.png)

## Usage

We distribute UI as a lightweight [Docker](http://docker.com/) container. To run it type:
```
$ docker run -d --name selenoid-ui  \
    --link selenoid                 \
    -p 8080:8080                    \
    aerokube/selenoid-ui --selenoid-uri=http://selenoid:4444
```

where `--link selenoid` links with running container named `selenoid` with selenoid inside

Then access the UI on port 8080:
```
http://localhost:8080/
```
The following flags are supported:

- `--listen` - host and port to listen (e.g. `:1234`)
- `--period` - data refresh period (e.g. `5s` or `1m`)
- `--selenoid-uri` - selenoid uri to fetch data from (e.g. `http://selenoid.example.com:4444/`)

## Features, Screenshots and Complete Guide

Can be found at http://aerokube.com/selenoid-ui/latest/

## Usage note

This UI is designed for debug purposes for one selenoid node. If you need
monitoring capabilities on more than one selenoid, consider
to use [external monitoring system](http://aerokube.com/selenoid/latest/#_sending_statistics_to_external_systems)

## Browser sign-in

To enable the Nexus Grid sign-in page, put bcrypt `username:hash` entries in
a private file and start the UI with `-login-users /path/to/users` and
`-login-origin https://grid.example.com`. Use bcrypt cost 10 through 12.
Keep the UI and WebDriver listeners private behind a TLS reverse proxy, redirect
HTTP to HTTPS, and route the dashboard and its API and live streams through the
authenticated UI. Direct access to the underlying grid bypasses the UI gate.

This mode issues eight-hour browser sessions and clears them on process restart.
Only trusted grid operators should receive accounts because each account can
operate the whole grid. The legacy `-users` Basic Auth mode is available
separately. Browser sign-in and Basic Auth cannot be enabled together.

## SQLite accounts and Admin

The workspace `compose.nexus.yml` starts the grid and UI with one bootstrap
administrator, named `admin` by default. Set `NEXUS_GRID_ORIGIN` to the TLS
proxy's public origin, `NEXUS_GRID_CONFIG_DIR` to a directory containing
`browsers.json`, and `NEXUS_GRID_ADMIN_PASSWORD_FILE` to a private file with a
12–72 byte password. Run `docker compose -f compose.nexus.yml up -d --build`
from the workspace root. Back up the SQLite volume and browser configuration.
Changing the bootstrap secret after first start never overwrites the database
account. Existing bcrypt accounts can be imported into an empty database by
using `-login-users` alongside `-login-db`.

Signup requests wait for approval. Operators can work with grid sessions.
Administrators can approve, disable, or re-enable operators, view grid status,
export `browsers.json`, and edit the default version, shared memory, and
temporary storage for configured browsers. The grid picks up changes on its next
configuration reload. CM host lifecycle commands remain host operations.

### Live concurrency

Under **Admin → Grid status**, set **Concurrent sessions** to change the total
number of starting and running sessions. Lowering the limit lets existing
sessions finish and holds queued requests until capacity is available. A limit
of zero pauses new sessions. The Compose services share `limit.json` so the
setting survives a grid restart. `NEXUS_GRID_LIMIT` is the fallback when that
file has not been created.

### Container inventory

Set `NEXUS_GRID_INSTANCE` in the development Compose file to a stable name
unique among grids sharing the Docker host. The grid tags new browser and
recorder containers with that identity. The Admin inventory matches owned
containers against active sessions and lists unmatched entries for review.
Containers created before ownership tagging require a separate host inventory.

### CDP clients that accept only a URL

With the HTTPS login gate enabled, an authenticated `POST /wd/hub/session` automatically includes a one-use ticket in the returned `value.capabilities["se:cdp"]` URL. Pass the URL unchanged to the CDP connector. Open it within 90 seconds and before the browser's idle timeout. Treat the full URL as a credential and avoid copying it into logs or sharing it.

The ticket is consumed at the WebSocket handshake. For a retry after consumption, use the standard CDP URL with the login cookie, or create a fresh browser session. Logging out revokes tickets and disconnects associated connections.

### Automation tokens

An administrator can issue and revoke a token in **Administration → Automation tokens**. Store the value shown at creation in the automation client's secret store. Send `Authorization: Bearer <token>` on WebDriver requests. A token can create sessions and control sessions created by that same token. The session response contains the usual one-use CDP URL, which the connector opens without headers.

Choose an expiration of 1–90 days or select **Never expires**. The admin API accepts either `days` or `neverExpires: true`; tokens without a deadline return `expires: 0` in the admin list. Tokens cannot use the dashboard, admin routes, or other tokens' sessions. Browser container network and environment overrides and custom artifact names are unavailable to token callers. Revocation immediately closes the token's active CDP connections and denies further requests. The browser is cleaned up by its idle timer. Rotate by creating a replacement token, updating the client, then revoking the old token.

Set each token's **Session limit** in Administration. Use `0` to pause intake for that token or `-1` to use only the grid-wide limit. The private grid learns an updated limit on that token's next session request and then rechecks that token's queued requests. Keep the core WebDriver listener private so only the trusted UI can set internal quota metadata.

### WebDriver BiDi

Request `webSocketUrl: true` in the W3C capabilities when creating a session with a driver that supports BiDi. If the driver returns a BiDi endpoint, the grid publishes it under `/bidi/<session-id>/`, and the HTTPS UI advertises a secure WebSocket URL. Send the existing login cookie or the automation bearer token that owns the session on the WebSocket connection. The WebDriver BiDi URL is distinct from the `se:cdp` URL.

The offline suites cover URL rewriting, a simulated BiDi event, ownership checks, and stream teardown. Browser and driver combinations still need runtime qualification.

### View-only VNC links

On a VNC-enabled session, an administrator can select **Share view**. The recipient signs in to Nexus Grid and opens the link within five minutes. The view is scoped to that session and closes when the link expires or the session ends. Viewers do not extend the browser idle timer. The relay filters keyboard, pointer, and clipboard traffic at the server.

The current relay supports RFB 3.8 with 32-bit true-color display traffic. The offline tests cover the protocol filter and signed-in access. Browser and server interoperability still needs a runtime check.
