import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { once } from 'node:events';
import test from 'node:test';
import { createBrowserGateway } from './server.mjs';

async function bind(server) {
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  return 'http://127.0.0.1:' + server.address().port;
}

async function json(req) {
  const chunks = [];
  for await (const chunk of req) chunks.push(chunk);
  return JSON.parse(Buffer.concat(chunks));
}

function reply(res, body) {
  res.setHeader('Content-Type', 'application/json');
  res.end(JSON.stringify(body));
}

async function fixture(t, { idleMs = 15_000, maxAgeMs = 60_000, perToken = 1 } = {}) {
  let launches = 0;
  let connects = 0;
  let innerCount = 0;
  let refuseAttach = false;
  const launchesWith = [];
  const browsers = new Map();
  const connectors = new Map();
  let issuedViews = 0;
  const grid = createServer(async (req, res) => {
    if (req.url.startsWith('/automation/vnc-view/')) {
      const id = req.url.split('/').pop();
      assert.equal(req.headers.authorization, browsers.get(id));
      issuedViews++;
      return reply(res, { url: 'https://mock.invalid/#/view/' + id + '/fixture', expiresAt: Math.floor(Date.now() / 1000) + 300 });
    }
    if (req.method === 'POST') {
      const { capabilities: { alwaysMatch } } = await json(req);
      assert.equal(alwaysMatch['selenoid:options'].screenResolution, '1920x1080x24');
      assert.equal(alwaysMatch.browserName, 'chrome');
      launchesWith.push({
        browserVersion: alwaysMatch.browserVersion,
        enableVNC: alwaysMatch['selenoid:options'].enableVNC,
      });
      const id = 'mock' + ++launches;
      browsers.set(id, req.headers.authorization);
      return reply(res, { value: { sessionId: id, capabilities: { browserVersion: alwaysMatch.browserVersion, 'se:cdp': 'wss://mock.invalid/devtools/' + id + '/' } } });
    }
    const id = req.url.split('/').pop();
    assert.equal(req.headers.authorization, browsers.get(id));
    browsers.delete(id);
    return reply(res, { value: null });
  });
  const engine = createServer(async (req, res) => {
    assert.equal(req.headers.authorization, undefined);
    const id = req.headers['mcp-session-id'];
    if (req.method === 'DELETE') {
      connectors.delete(id);
      res.writeHead(204).end();
      return;
    }
    const message = await json(req);
    let result = {};
    if (message.method === 'initialize') {
      const key = 'inner' + ++innerCount;
      connectors.set(key, {});
      res.setHeader('Mcp-Session-Id', key);
      result = { protocolVersion: '2025-03-26', capabilities: { tools: {} } };
    } else if (message.id === undefined) {
      res.writeHead(202).end();
      return;
    } else if (message.method === 'tools/list') {
      result = { tools: [{ name: 'browser_navigate', inputSchema: {} }, { name: 'browser_connect_cdp', inputSchema: {} }] };
    } else {
      const current = connectors.get(id);
      assert.ok(current);
      if (message.params.name === 'browser_connect_cdp') {
        connects += 1;
        assert.equal(current.attached, undefined);
        if (refuseAttach) {
          refuseAttach = false;
          result = { isError: true };
        } else {
          current.attached = new URL(message.params.arguments.endpoint).pathname.split('/')[2];
        }
      } else if (message.params.name === 'browser_disconnect_cdp') {
        current.attached = undefined;
      } else {
        assert.ok(browsers.has(current.attached));
        result = { content: [{ type: 'text', text: current.attached }] };
      }
    }
    res.setHeader('Content-Type', 'text/event-stream');
    res.end('event: message\ndata: ' + JSON.stringify({ jsonrpc: '2.0', id: message.id, result }) + '\n\n');
  });
  const gridURL = await bind(grid);
  const connectorURL = await bind(engine) + '/mcp';
  const gateway = createBrowserGateway({ gridURL, connectorURL, idleMs, maxAgeMs, perToken, allowedBrowserVersions: ['159.0.8154.59'] });
  const url = await bind(gateway) + '/mcp';
  t.after(async () => {
    await gateway.releaseBrowsers();
    await Promise.all([gateway, grid, engine].map(server => new Promise(resolve => server.close(resolve))));
  });
  let rpcID = 0;
  async function client(owner) {
    const headers = { Authorization: 'Bearer fixture-' + owner, 'X-Nexus-Automation-ID': owner.repeat(24), 'Content-Type': 'application/json' };
    async function rpc(method, params) {
      const res = await fetch(url, {
        method: 'POST', headers,
        body: JSON.stringify({ jsonrpc: '2.0', id: ++rpcID, method, params }),
      });
      const session = res.headers.get('mcp-session-id');
      if (session) headers['Mcp-Session-Id'] = session;
      const body = await res.text();
      return { status: res.status, ...(body ? JSON.parse(body) : {}) };
    }
    assert.equal((await rpc('initialize', {})).status, 200);
    return {
      headers, rpc, tool: (name, args = {}) => rpc('tools/call', { name, arguments: args }),
      close: () => fetch(url, { method: 'DELETE', headers }),
    };
  }
  return { client, browsers, connectors, url, launchesWith, views: () => issuedViews, stats: () => [launches, connects], refuseNextAttach: () => { refuseAttach = true; } };
}

test('starts lazily, reuses each browser and enforces token ownership and quota', async t => {
  const f = await fixture(t);
  const a = await f.client('a');
  const b = await f.client('b');
  const a2 = await f.client('a');
  const list = await a.rpc('tools/list', {});
  assert.deepEqual(list.result.tools.map(tool => tool.name), ['browser_navigate', 'browser_session_info', 'browser_close', 'browser_new']);
  assert.deepEqual(f.stats(), [0, 0]);
  const go = client => client.tool('browser_navigate', { url: 'data:text/html,fixture' });
  const [one, two] = await Promise.all([go(a), go(b)]);
  assert.notEqual(one.result.content[0].text, two.result.content[0].text);
  assert.equal((await go(a)).result.content[0].text, one.result.content[0].text);
  assert.deepEqual(f.stats(), [2, 2]);
  assert.match((await go(a2)).result.content[0].text, /concurrency limit/);
  const wrongToken = await fetch(f.url, { method: 'DELETE', headers: { ...b.headers, 'Mcp-Session-Id': a.headers['Mcp-Session-Id'] } });
  assert.equal(wrongToken.status, 404);
  assert.equal((await a.tool('browser_close')).result.content[0].text, 'Browser released');
  assert.equal((await go(a2)).result.content[0].text, 'mock3');
  assert.equal((await a2.close()).status, 204);
  assert.equal(f.browsers.size, 1);
});

test('browser_new requests approved settings and keeps the same browser until close', async t => {
  const f = await fixture(t);
  const client = await f.client('a');
  const tools = await client.rpc('tools/list', {});
  const selection = tools.result.tools.find(tool => tool.name === 'browser_new');
  assert.deepEqual(selection.inputSchema.properties.browserVersion.enum, ['128.0', '159.0.8154.59']);
  assert.equal((await client.tool('browser_new', { browserVersion: 'unknown' })).error.code, -32602);
  assert.equal((await client.tool('browser_new', { enableVNC: 'true' })).error.code, -32602);
  assert.equal((await client.tool('browser_new', { args: [] })).error.code, -32602);
  assert.deepEqual(f.stats(), [0, 0]);
  const requested = { browserVersion: '159.0.8154.59', enableVNC: true };
  const opened = await client.tool('browser_new', requested);
  const details = JSON.parse(opened.result.content[0].text);
  assert.deepEqual(details, { sessionId: 'mock1', browserVersion: '159.0.8154.59', vncEnabled: true });
  assert.deepEqual(f.launchesWith, [requested]);
  const info = JSON.parse((await client.tool('browser_session_info')).result.content[0].text);
  assert.equal(info.viewOnlyVNC, 'https://mock.invalid/#/view/mock1/fixture');
  assert.ok(info.viewExpiresAt > Date.now() / 1000);
  await client.tool('browser_session_info');
  assert.equal(f.views(), 1);

  const same = await client.tool('browser_new', requested);
  assert.deepEqual(JSON.parse(same.result.content[0].text), details);
  assert.equal((await client.tool('browser_new', { enableVNC: false })).result.isError, true);
  assert.equal((await client.tool('browser_navigate')).result.content[0].text, 'mock1');
  assert.deepEqual(f.stats(), [1, 1]);
  await client.tool('browser_close');
  assert.equal((await client.tool('browser_navigate')).result.content[0].text, 'mock2');
  assert.deepEqual(f.launchesWith[1], { browserVersion: '128.0', enableVNC: false });
});

test('cleans up after a failed attach and after idle expiry', async t => {
  const f = await fixture(t, { idleMs: 120 });
  const a = await f.client('a');
  f.refuseNextAttach();
  assert.equal((await a.tool('browser_navigate')).result.isError, true);
  assert.equal(f.browsers.size, 0);
  assert.equal((await a.tool('browser_navigate')).result.content[0].text, 'mock2');
  const deadline = Date.now() + 2000;
  while ((f.browsers.size || f.connectors.size) && Date.now() < deadline) await new Promise(resolve => setTimeout(resolve, 25));
  assert.equal(f.browsers.size, 0);
  assert.equal(f.connectors.size, 0);
});

test('a new connection can close its token’s only browser, and needs an ID when that token owns several', async t => {
  const f = await fixture(t, { perToken: 2 });
  const a = await f.client('a');
  const a2 = await f.client('a');
  const b = await f.client('b');
  const opened = await a.tool('browser_navigate');
  const sessionId = opened.result.content[0].text;
  assert.equal((await b.tool('browser_close', { sessionId })).result.isError, true);
  assert.equal(f.browsers.size, 1);
  assert.equal((await a2.tool('browser_close')).result.content[0].text, 'Browser released');
  assert.equal(f.browsers.size, 0);
  const first = await a.tool('browser_navigate');
  const second = await a2.tool('browser_navigate');
  const cleanup = await f.client('a');
  assert.match((await cleanup.tool('browser_close')).result.content[0].text, /several open browsers/);
  assert.equal(f.browsers.size, 2);
  assert.equal((await cleanup.tool('browser_close', { sessionId: first.result.content[0].text })).result.content[0].text, 'Browser released');
  assert.equal(f.browsers.has(second.result.content[0].text), true);
});

test('maximum age closes a browser while requests keep it active', async t => {
  const f = await fixture(t, { idleMs: 1000, maxAgeMs: 100 });
  const a = await f.client('a');
  assert.ok((await a.tool('browser_navigate')).result);
  const deadline = Date.now() + 2200;
  while (f.browsers.size && Date.now() < deadline) {
    await a.rpc('ping');
    await new Promise(resolve => setTimeout(resolve, 80));
  }
  assert.equal(f.browsers.size, 0);
});
