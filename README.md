# NexusGrid

**Browser Automation Engine**

NexusGrid runs browsers in isolated containers for WebDriver, CDP, and managed browser MCP workflows. The dashboard provides live VNC, recordings, logs, SQLite accounts, and automation tokens.

| Directory | Component |
| --- | --- |
| [grid](grid/) | Browser session scheduler and WebDriver gateway |
| [ui](ui/) | Authenticated UI and administration |
| [browser-images](browser-images/) | Browser and driver image sources |
| [config-manager](config-manager/) | Configuration management CLI |
| [browser-mcp-gateway](browser-mcp-gateway/) | Managed browser MCP |
| [packaging](packaging/) | Combined Grid/UI and three-browser release images |

For a new server, follow the [Docker Compose installation guide](deployment/README.md).

Run `./test-mocks.sh` to exercise the grid, UI and MCP offline. The GitHub workflows publish Chrome updates and versioned release images. See [release packaging](packaging/README.md) for inputs, build checks, and deployment.

NexusGrid derives from the Apache-2.0 Aerokube projects. License and attribution files are included, and compatibility interfaces retain their upstream identifiers.
