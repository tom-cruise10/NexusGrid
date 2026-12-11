# Nexus Grid managed browser MCP

This separate service provides Streamable HTTP at `/mcp`. The Nexus Grid HTTPS gateway authenticates requests with an automation bearer token and forwards them to the service. Point the Nexus Grid UI at the internal service origin with `-browser-mcp-uri http://browser-mcp-gateway:8933`, with SQLite login enabled.

Keep this service on a private Docker network shared with the UI and the browser MCP connector. It trusts the token identity headers set by the UI. Run the backend browser connector with support for reusing its first CDP connection across tools.

| Environment variable | Value |
| --- | --- |
| `GRID_URL` | Internal origin of the authenticated Nexus Grid UI |
| `BROWSER_CONNECTOR_URL` | Internal Streamable HTTP endpoint of the browser MCP connector |
| `BROWSER_VERSION` | Chrome version, defaults to `128.0` |
| `BROWSER_ALLOWED_VERSIONS` | Comma-separated additional Chrome versions approved for `browser_new`; include only versions configured in the grid |
| `BROWSER_VNC` | Set to `true` to enable VNC for managed sessions |

Configure the MCP client for Streamable HTTP and set `Authorization: Bearer <automation token>` on the MCP connection. Initialization and tool discovery leave the browser unallocated. The first browser action starts Chrome at 1920×1080 with the `en-US` locale. Keep the MCP session ID for follow-up requests. Use `browser_session_info` to inspect the managed session and `browser_close` to release the browser. Closing the MCP transport with HTTP DELETE also releases it. Idle browser sessions are reaped after two minutes. The maximum MCP session age is two hours.

If your workflow opens a new MCP connection for cleanup, `browser_close` can release the token's only open browser with no arguments. For parallel workflows, save the `sessionId` from `browser_session_info` and pass it to `browser_close`. The cleanup connection must use the same automation token.

To start explicitly, call `browser_new` with arguments such as `{"browserVersion":"159.0.8154.59","enableVNC":true}` when that version is approved. The returned details include the grid session ID, browser version, and VNC state. Later browser tools reuse that session. Close it before choosing different settings.

When VNC is enabled, `browser_session_info` includes a five-minute `viewOnlyVNC` URL and a Unix timestamp in `viewExpiresAt` if the grid can issue a view. The recipient signs in to Nexus Grid to watch.

Managed MCP and direct WebDriver requests share the grid's per-token quota and global limit. The existing direct browser MCP remains available for clients supplying a CDP URL.

Run the local protocol and lifecycle tests with `node --test browser-mcp-gateway/server.test.mjs` from the workspace root. The tests use loopback WebDriver and browser MCP fixtures.
