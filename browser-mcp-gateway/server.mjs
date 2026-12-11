import { createHash, randomUUID } from 'node:crypto';
import { createServer } from 'node:http';
import { pathToFileURL } from 'node:url';

const tools = new Set([
  'browser_navigate', 'browser_navigate_back', 'browser_snapshot', 'browser_click',
  'browser_type', 'browser_select_option', 'browser_press_key', 'browser_wait_for',
  'browser_handle_dialog', 'browser_fusion_fields',
]);
const localTools = [
  { name: 'browser_session_info', description: 'Show the browser session managed for this MCP connection.', inputSchema: { type: 'object', properties: {} } },
  {
    name: 'browser_close',
    description: 'Release this connection’s browser, or the token’s only open browser. Pass a sessionId when choosing among several browsers.',
    inputSchema: { type: 'object', properties: { sessionId: { type: 'string', description: 'Grid session ID owned by this automation token.' } } },
  },
];
const rpcResult = (id, result) => ({ jsonrpc: '2.0', id, result });
const rpcError = (id, code, message) => ({ jsonrpc: '2.0', id: id ?? null, error: { code, message } });
const textResult = (text, isError = false) => ({ content: [{ type: 'text', text }], ...(isError ? { isError } : {}) });

export function createBrowserGateway({
  gridURL, connectorURL, browserVersion = '128.0', allowedBrowserVersions = [browserVersion], vnc = false,
  idleMs = 120_000, maxAgeMs = 7_200_000, perToken = 2, sessionLimit = 128,
}) {
  const sessions = new Map();
  const capacity = new Map();
  const approvedVersions = [...new Set([browserVersion, ...allowedBrowserVersions])];
  const newBrowserTool = {
    name: 'browser_new',
    description: 'Start Chrome for this MCP connection with an approved version and optional VNC.',
    inputSchema: { type: 'object', additionalProperties: false, properties: {
      browserVersion: { type: 'string', enum: approvedVersions, default: browserVersion },
      enableVNC: { type: 'boolean', default: vnc },
    } },
  };
  const describeBrowser = browser => ({
    sessionId: browser.id, browserVersion: browser.version, vncEnabled: browser.settings.enableVNC,
  });

  async function connector(session, method, params = {}, id, timeoutMs = 35_000) {
    const body = { jsonrpc: '2.0', method, params, ...(id === undefined ? {} : { id }) };
    const headers = { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream' };
    if (session.inner) headers['Mcp-Session-Id'] = session.inner;
    if (session.protocol) headers['MCP-Protocol-Version'] = session.protocol;
    const response = await fetch(connectorURL, { method: 'POST', headers, body: JSON.stringify(body), signal: AbortSignal.timeout(timeoutMs) });
    if (!response.ok) throw new Error('Browser connector request failed');
    if (id === undefined) {
      await response.body?.cancel();
      return;
    }
    const sessionID = response.headers.get('mcp-session-id');
    if (sessionID) session.inner = sessionID;
    if (response.headers.get('content-type')?.includes('text/event-stream')) {
      let text = '';
      const decoder = new TextDecoder();
      const reader = response.body.getReader();
      try {
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          text += decoder.decode(value, { stream: true });
          if (text.length > 1_048_576) break;
          const events = text.split(/\r?\n\r?\n/);
          text = events.pop();
          for (const event of events) {
            const payload = event.split(/\r?\n/).filter(line => line.startsWith('data:')).map(line => line.slice(5).trim()).join('\n');
            if (payload) {
              const message = JSON.parse(payload);
              if (message.id === id) return message;
            }
          }
        }
        throw new Error('Browser connector did not return a tool response');
      } finally {
        await reader.cancel().catch(() => {});
      }
    }
    return response.json();
  }

  async function openConnector(session) {
    const reply = await connector(session, 'initialize', session.initialization, 'grid-init');
    if (!reply.result || !session.inner) throw new Error('Browser connector did not initialize a session');
    session.protocol = reply.result.protocolVersion;
    await connector(session, 'notifications/initialized');
    return reply.result;
  }

  async function grid(session, method, path = '', body, requestTimeout = 40_000) {
    const headers = { Authorization: session.authorization };
    if (body) headers['Content-Type'] = 'application/json';
    return fetch(new URL('/wd/hub/session' + path, gridURL), {
      method, headers, body: body ? JSON.stringify(body) : undefined, signal: AbortSignal.timeout(requestTimeout),
    });
  }

  async function release(session) {
    let released = true;
    if (session.browser) {
      try {
        const response = await grid(session, 'DELETE', '/' + session.browser.id, undefined, 5_000);
        await response.body?.cancel();
        released = response.ok || response.status === 404;
        // A revoked token loses access before cleanup. Disconnect CDP so the grid's idle timer can finish.
        if (response.status === 401 || response.status === 403) released = true;
      } catch {
        released = false;
      }
      if (released) session.browser = undefined;
    }
    if (session.inner) {
      const inner = session.inner;
      session.inner = undefined;
      session.ready = false;
      await fetch(connectorURL, {
        method: 'DELETE', headers: { 'Mcp-Session-Id': inner, 'MCP-Protocol-Version': session.protocol },
        signal: AbortSignal.timeout(4_000),
      }).then(response => response.body?.cancel()).catch(() => {});
    }
    if (!released) return false;
    if (!session.reserved) return true;
    session.reserved = false;
    const remaining = capacity.get(session.owner) - 1;
    if (remaining > 0) capacity.set(session.owner, remaining);
    else capacity.delete(session.owner);
    return true;
  }

  async function ensureBrowser(session, settings = { browserVersion, enableVNC: vnc }) {
    if (session.browser) {
      if (session.ready) return;
      if (!await release(session)) throw new Error('Previous browser cleanup is pending');
    }
    const used = capacity.get(session.owner) ?? 0;
    if (used >= perToken) throw new Error('Automation token has reached its browser MCP concurrency limit');
    capacity.set(session.owner, used + 1);
    session.reserved = true;
    session.ready = false;
    try {
      if (!session.inner) await openConnector(session);
      const response = await grid(session, 'POST', '', { capabilities: { alwaysMatch: {
        browserName: 'chrome', browserVersion: settings.browserVersion,
        'goog:chromeOptions': { args: ['--lang=en-US', '--window-size=1920,1080'] },
        'selenoid:options': {
          screenResolution: '1920x1080x24', enableVNC: settings.enableVNC,
          name: 'Browser MCP · ' + session.label,
          labels: { 'nexus-grid.client': session.owner },
          sessionTimeout: Math.max(10_000, idleMs) + 'ms',
        },
      } } });
      if (!response.ok) {
        await response.body?.cancel();
        throw new Error(response.status === 429 ? 'Grid concurrency limit reached' : 'Grid could not create a browser');
      }
      const { value } = await response.json();
      if (!/^[a-zA-Z0-9_-]{1,128}$/.test(value?.sessionId ?? '')) throw new Error('Grid returned an invalid browser session');
      session.browser = {
        id: value.sessionId, version: value.capabilities?.browserVersion ?? settings.browserVersion, settings,
      };
      const endpoint = value.capabilities?.['se:cdp'];
      if (!endpoint || !/^wss?:\/\//.test(endpoint)) throw new Error('Grid did not return a CDP URL');
      const attached = await connector(session, 'tools/call', {
        name: 'browser_connect_cdp', arguments: { endpoint, timeout: 20_000 },
      }, 'grid-attach');
      if (!attached.result || attached.result.isError) throw new Error('Browser connector could not attach to the grid session');
      session.ready = true;
    } catch (error) {
      await release(session);
      throw error;
    }
  }

  async function handle(session, message) {
    const { method, id, params = {} } = message;
    if (method === 'notifications/initialized' && id === undefined) return;
    if (method === 'ping') return rpcResult(id, {});
    if (method === 'tools/list') {
      if (!session.inner) await openConnector(session);
      const reply = await connector(session, method, params, id);
      if (!Array.isArray(reply.result?.tools)) throw new Error('Browser connector could not list tools');
      return rpcResult(id, { tools: [...reply.result.tools.filter(tool => tools.has(tool.name)), ...localTools, newBrowserTool] });
    }
    if (method !== 'tools/call') return rpcError(id, -32601, 'Method not supported');
    if (params.name === 'browser_session_info') {
      const browser = session.browser;
      if (!browser) return rpcResult(id, textResult(JSON.stringify({ status: 'idle' })));
      const details = describeBrowser(browser);
      if (details.vncEnabled) {
        if (!browser.view || browser.view.expiresAt * 1000 <= Date.now()) {
          browser.view = undefined;
          try {
            const response = await fetch(new URL('/automation/vnc-view/' + browser.id, gridURL), {
              method: 'POST', headers: { Authorization: session.authorization }, signal: AbortSignal.timeout(5_000),
            });
            if (response.ok) {
              const view = await response.json();
              if (typeof view.url === 'string' && Number.isFinite(view.expiresAt)) browser.view = view;
            } else {
              await response.body?.cancel();
            }
          } catch {
            // Session details remain available if a view cannot be issued.
          }
        }
        if (browser.view) {
          details.viewOnlyVNC = browser.view.url;
          details.viewExpiresAt = browser.view.expiresAt;
        }
      }
      return rpcResult(id, textResult(JSON.stringify(details)));
    }
    if (params.name === 'browser_new') {
      const args = params.arguments === undefined ? {} : params.arguments;
      if (!args || typeof args !== 'object' || Array.isArray(args) ||
          Object.keys(args).some(key => key !== 'browserVersion' && key !== 'enableVNC')) {
        return rpcError(id, -32602, 'Only browserVersion and enableVNC can be selected');
      }
      const settings = {
        browserVersion: args.browserVersion === undefined ? browserVersion : args.browserVersion,
        enableVNC: args.enableVNC === undefined ? vnc : args.enableVNC,
      };
      if (!approvedVersions.includes(settings.browserVersion) || typeof settings.enableVNC !== 'boolean') {
        return rpcError(id, -32602, 'Choose an approved browserVersion and a boolean enableVNC');
      }
      if (session.ready && session.browser &&
          (session.browser.settings.browserVersion !== settings.browserVersion ||
           session.browser.settings.enableVNC !== settings.enableVNC)) {
        return rpcResult(id, textResult('Close the current browser before changing its settings', true));
      }
      try {
        await ensureBrowser(session, settings);
        return rpcResult(id, textResult(JSON.stringify(describeBrowser(session.browser))));
      } catch (error) {
        return rpcResult(id, textResult(error.message, true));
      }
    }
    if (params.name === 'browser_close') {
      if (!session.browser) {
        return rpcResult(id, textResult('No browser is attached to this MCP connection. Pass the sessionId from browser_session_info to close a browser from an earlier connection.', true));
      }
      return rpcResult(id, await release(session) ? textResult('Browser released') : textResult('Browser cleanup is pending', true));
    }
    if (!tools.has(params.name)) return rpcError(id, -32602, 'Browser tool is not available');
    try {
      await ensureBrowser(session);
      return await connector(session, method, params, id);
    } catch (error) {
      return rpcResult(id, textResult(error.message, true));
    }
  }

  const serialize = (session, work) => {
    const pending = session.queue.then(work);
    session.queue = pending.catch(() => {});
    return pending;
  };

  async function end(id, session) {
    session.closing = true;
    if (await release(session)) sessions.delete(id);
  }

  const timer = setInterval(() => {
    const now = Date.now();
    for (const [id, session] of sessions) {
      const tooOld = now - session.created >= maxAgeMs;
      if (session.expiring || (!tooOld && (session.active || (!session.closing && now - session.touched < idleMs)))) continue;
      session.closing = true;
      session.expiring = true;
      void serialize(session, async () => {
        try { await end(id, session); } finally { session.expiring = false; }
      }).catch(() => {});
    }
  }, Math.min(5000, idleMs));
  timer.unref();

  const server = createServer(async (req, res) => {
    const send = (status, message) => {
      res.writeHead(status, message ? { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' } : {});
      res.end(message ? JSON.stringify(message) : undefined);
    };
    if (req.url !== '/mcp') return send(404);
    const authorization = req.headers.authorization;
    const owner = req.headers['x-nexus-automation-id'];
    if (!authorization?.startsWith('Bearer ') || !/^[a-f0-9]{24}$/.test(owner ?? '')) return send(401);
    const digest = createHash('sha256').update(authorization).digest('hex');
    const id = req.headers['mcp-session-id'];
    let session = id && sessions.get(id);
    if (id && (!session || session.digest !== digest || session.owner !== owner || session.closing)) return send(404);
    if (session && Date.now() - session.created >= maxAgeMs) {
      session.closing = true;
      void serialize(session, () => end(id, session)).catch(() => {});
      return send(404);
    }
    if (req.method === 'GET') return send(405);
    if (req.method === 'DELETE') {
      if (!session) return send(404);
      session.closing = true;
      await serialize(session, () => end(id, session));
      return send(204);
    }
    if (req.method !== 'POST') return send(405);
    let message;
    try {
      const chunks = [];
      let size = 0;
      for await (const chunk of req) {
        size += chunk.length;
        if (size > 262_144) return send(413);
        chunks.push(chunk);
      }
      message = JSON.parse(Buffer.concat(chunks));
    } catch {
      return send(400, rpcError(null, -32700, 'Invalid MCP request'));
    }
    if (!message || message.jsonrpc !== '2.0' || typeof message.method !== 'string') {
      return send(400, rpcError(message?.id, -32600, 'Invalid MCP request'));
    }
    if (message.method === 'initialize') {
      if (session || message.id === undefined) return send(400, rpcError(message.id, -32600, 'Invalid MCP initialization'));
      if (sessions.size >= sessionLimit) return send(429, rpcError(message.id, -32000, 'MCP session limit reached'));
      const newID = randomUUID();
      session = { owner, authorization, digest, label: Buffer.from(req.headers['x-nexus-automation-name'] ?? '', 'base64url').toString().slice(0, 64) || owner,
        initialization: message.params ?? {}, created: Date.now(), touched: Date.now(), queue: Promise.resolve(), active: 1 };
      sessions.set(newID, session);
      try {
        const result = await openConnector(session);
        res.setHeader('Mcp-Session-Id', newID);
        return send(200, rpcResult(message.id, { ...result, serverInfo: { name: 'Nexus Grid Browser MCP', version: '1.0.0' } }));
      } catch {
        await end(newID, session);
        return send(502, rpcError(message.id, -32000, 'Browser connector initialization failed'));
      } finally {
        session.active = 0;
      }
    }
    if (!session) return send(400, rpcError(message.id, -32600, 'MCP session required'));
    let target = session;
    if (message.method === 'tools/call' && message.params?.name === 'browser_close') {
      const closeID = message.params.arguments?.sessionId;
      if (closeID !== undefined || !session.browser) {
        const owned = [...sessions.values()].filter(candidate => !candidate.closing &&
          candidate.owner === session.owner && candidate.digest === session.digest && candidate.browser);
        if (closeID !== undefined) {
          target = owned.find(candidate => candidate.browser.id === closeID);
          if (!target) return send(200, rpcResult(message.id, textResult('Browser session is unavailable to this automation token', true)));
        } else if (owned.length === 1) {
          target = owned[0];
        } else if (owned.length > 1) {
          return send(200, rpcResult(message.id, textResult('This token has several open browsers. Pass the sessionId to close.', true)));
        }
      }
    }
    if (target.active >= 10) return send(429, rpcError(message.id, -32000, 'Too many pending MCP requests'));
    target.active += 1;
    try {
      const result = await serialize(target, () => {
        if (target.closing) return rpcError(message.id, -32000, 'MCP session is closing');
        return handle(target, message);
      });
      return send(message.id === undefined ? 202 : 200, message.id === undefined ? undefined : result);
    } catch {
      return send(502, rpcError(message.id, -32000, 'Browser connector request failed'));
    } finally {
      target.active -= 1;
      if (!target.browser || message.method === 'tools/call' && message.params?.name !== 'browser_session_info') {
        target.touched = Date.now();
      }
    }
  });
  server.once('close', () => clearInterval(timer));
  server.releaseBrowsers = async () => {
    clearInterval(timer);
    await Promise.allSettled([...sessions].map(([id, session]) => {
      session.closing = true;
      return serialize(session, () => end(id, session));
    }));
  };
  return server;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const { GRID_URL, BROWSER_CONNECTOR_URL } = process.env;
  if (!GRID_URL || !BROWSER_CONNECTOR_URL) throw new Error('GRID_URL and BROWSER_CONNECTOR_URL are required');
  const server = createBrowserGateway({
    gridURL: GRID_URL,
    connectorURL: BROWSER_CONNECTOR_URL,
    browserVersion: process.env.BROWSER_VERSION || '128.0',
    allowedBrowserVersions: (process.env.BROWSER_ALLOWED_VERSIONS || '').split(',').map(value => value.trim()).filter(Boolean),
    vnc: process.env.BROWSER_VNC === 'true',
    perToken: Infinity,
  }).listen(8933, '0.0.0.0');
  process.once('SIGTERM', async () => {
    server.close();
    await server.releaseBrowsers();
    process.exit(0);
  });
}
