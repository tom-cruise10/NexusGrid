import React, { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import "./admin.css";

const actions = { pending: "approve", active: "disable", disabled: "enable" };

async function call(path, body, method = body ? "POST" : "GET") {
    const response = await fetch(`/admin/${path}`, body ? {
        method,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
    } : { method });
    if (!response.ok) {
        throw new Error((await response.text()).trim() || "Management request failed.");
    }
    return response.status === 204 ? null : response.json();
}

function AutomationTokens() {
    const [tokens, setTokens] = useState(null);
    const [name, setName] = useState("");
    const [days, setDays] = useState("30");
    const [neverExpires, setNeverExpires] = useState(false);
    const [secret, setSecret] = useState("");
    const [message, setMessage] = useState("");
    const [busy, setBusy] = useState(false);

    const refresh = () => call("automation-tokens").then(setTokens);
    useEffect(() => {
        call("automation-tokens").then(setTokens).catch(error => setMessage(error.message));
    }, []);

    async function update(action) {
        setMessage("");
        setBusy(true);
        try {
            await action();
            await refresh();
        } catch (error) {
            setMessage(error.message);
        } finally {
            setBusy(false);
        }
    }

    return (
        <section className="grid-panel admin-wide" aria-labelledby="admin-automation-tokens">
            <div className="grid-panel-header"><h2 id="admin-automation-tokens">Automation tokens</h2></div>
            <p className="grid-panel-message">Tokens control their own sessions. Set 0 to pause a client or −1 to use only the grid limit.</p>
            {message && <p className="grid-panel-message" role="alert">{message}</p>}
            <form className="admin-limit" onSubmit={event => {
                event.preventDefault();
                update(async () => {
                    const lifetime = neverExpires ? { neverExpires: true } : { days: Number(days) };
                    const created = await call("automation-tokens", { name, ...lifetime });
                    setSecret(created.secret);
                    setName("");
                });
            }}>
                <label>Name<input required maxLength="64" value={name} onChange={event => setName(event.target.value)} /></label>
                {!neverExpires && <label>Expires in days<input required type="number" min="1" max="90" value={days} onChange={event => setDays(event.target.value)} /></label>}
                <label className="admin-token-checkbox"><input type="checkbox" checked={neverExpires}
                    onChange={event => setNeverExpires(event.target.checked)} /> Never expires</label>
                <button type="submit" disabled={busy || !name.trim()}>Create token</button>
            </form>
            {secret && (
                <div className="admin-token-secret">
                    <label>New token. Copy it now.<input readOnly value={secret} onFocus={event => event.target.select()} /></label>
                    <button type="button" onClick={() => setSecret("")}>Hide token</button>
                </div>
            )}
            {tokens?.length === 0 && <p className="grid-panel-message">No active automation tokens.</p>}
            {tokens?.length > 0 && (
                <ul className="admin-accounts">
                    {tokens.map(item => (
                        <li key={item.id}>
                            <div><strong>{item.name}</strong><small>{item.expires === 0 ? "Never expires" : `Expires ${new Date(item.expires * 1000).toLocaleString()}`}</small></div>
                            <form className="admin-client-quota" onSubmit={event => {
                                event.preventDefault();
                                const limit = Number(new FormData(event.currentTarget).get("limit"));
                                update(() => call(`automation-tokens/${item.id}/quota`, { limit }));
                            }}>
                                <label>Session limit<input name="limit" type="number" min="-1" max="1000" required
                                    defaultValue={item.quota ?? -1} aria-label={`Session limit for ${item.name}`} /></label>
                                <button type="submit" disabled={busy}>Save limit</button>
                            </form>
                            <button type="button" disabled={busy} aria-label={`Revoke ${item.name}`} onClick={() => {
                                if (window.confirm(`Revoke the “${item.name}” token?`)) {
                                    update(() => call(`automation-tokens/${item.id}`, null, "DELETE"));
                                    setSecret("");
                                }
                            }}>Revoke</button>
                        </li>
                    ))}
                </ul>
            )}
        </section>
    );
}

function BrowserSettings({ browser, save, busy }) {
    const [version, selectVersion] = useState(browser.default);
    const defaults = browser.versions.find(entry => entry.name === version);
    const [shm, setShm] = useState(defaults?.shmMiB ?? 0);
    const [tmpfs, setTmpfs] = useState(defaults?.tmpfsMiB ?? 0);
    const canSaveResources = defaults && shm !== "" && tmpfs !== "" &&
        (Number(shm) !== defaults.shmMiB || Number(tmpfs) !== defaults.tmpfsMiB);
    const submit = (event, action) => {
        event.preventDefault();
        const fields = { browser: browser.name, version, action };
        if (action === "resources") {
            if (Number(shm) !== defaults.shmMiB) fields.shmMiB = Number(shm);
            if (Number(tmpfs) !== defaults.tmpfsMiB) fields.tmpfsMiB = Number(tmpfs);
        }
        save("browsers", fields);
    };
    return (
        <div className="admin-browser">
            <h3>{browser.name}</h3>
            <form className="admin-version" onSubmit={event => submit(event, "default")}>
                <label>
                    Configured version
                    <select aria-label={`${browser.name} version`} value={version} onChange={event => {
                        const next = browser.versions.find(entry => entry.name === event.target.value);
                        selectVersion(next.name);
                        setShm(next.shmMiB);
                        setTmpfs(next.tmpfsMiB);
                    }}>
                        {!defaults && <option value={version} disabled>Choose a version</option>}
                        {browser.versions.map(entry => (
                            <option key={entry.name} value={entry.name}>
                                {entry.name}{entry.name === browser.default ? " (default)" : ""}
                            </option>
                        ))}
                    </select>
                </label>
                <button type="submit" disabled={busy || !defaults || version === browser.default}>Set default</button>
            </form>
            <form className="admin-resources" onSubmit={event => submit(event, "resources")}>
                <label>
                    Shared memory (MiB)
                    <input type="number" min="0" max="4096" required value={shm} onChange={event => setShm(event.target.value)} />
                </label>
                <label>
                    Temporary storage (MiB)
                    <input type="number" min="0" max="4096" required value={tmpfs} onChange={event => setTmpfs(event.target.value)} />
                </label>
                <button type="submit" disabled={busy || !canSaveResources}>Save resources</button>
            </form>
        </div>
    );
}

function ContainerInventory({ inventory, error, refresh }) {
    const containers = inventory?.containers ?? [];
    const unmatched = containers.filter(item => !item.sessionId).length;
    return (
        <section className="grid-panel admin-wide" aria-labelledby="admin-container-inventory">
            <div className="grid-panel-header">
                <h2 id="admin-container-inventory">Container inventory</h2>
                <button type="button" onClick={refresh}>Refresh</button>
            </div>
            {error && <p className="grid-panel-message" role="alert">{error}</p>}
            {inventory && !inventory.configured && <p className="grid-panel-message">Container inventory is disabled on this grid.</p>}
            {inventory?.configured && !containers.length && <p className="grid-panel-message">No containers registered to this grid.</p>}
            {inventory?.configured && containers.length > 0 && (
                <>
                    <p className="grid-panel-message">
                        {containers.length} registered · {unmatched} unmatched.
                        Unmatched containers can be starting or stopping.
                    </p>
                    <ul className="admin-containers">
                        {containers.map(item => (
                            <li key={item.id}>
                                <div>
                                    <strong title={item.id}>{item.name || item.id.slice(0, 12)}</strong>
                                    <span>{item.image}</span>
                                </div>
                                <div>
                                    <span>{item.kind} · {item.state}</span>
                                    <time dateTime={item.created}>{new Date(item.created).toLocaleString()}</time>
                                </div>
                                {item.sessionId
                                    ? <Link to={`/sessions/${item.sessionId}`}>{item.sessionId.slice(0, 8)}</Link>
                                    : <span>Unmatched</span>}
                            </li>
                        ))}
                    </ul>
                </>
            )}
        </section>
    );
}

export default function Admin({ state }) {
    const [accounts, setAccounts] = useState(null);
    const [catalog, setCatalog] = useState(null);
    const [grid, setGrid] = useState(null);
    const [inventory, setInventory] = useState(null);
    const [errors, setErrors] = useState({});
    const [notice, setNotice] = useState("");
    const [busy, setBusy] = useState(false);
    const [limitDraft, setLimitDraft] = useState(null);

    const load = useCallback((path, setter) => call(path)
        .then(value => {
            setter(value);
            setErrors(current => ({ ...current, [path]: "" }));
        })
        .catch(error => setErrors(current => ({ ...current, [path]: error.message }))), []);

    useEffect(() => {
        load("accounts", setAccounts);
        load("browsers", setCatalog);
        load("grid", setGrid);
        load("grid/containers", setInventory);
    }, [load]);

    const save = async (path, fields) => {
        setNotice("");
        setBusy(true);
        try {
            await call(path, fields);
            if (path === "grid/limit") {
                setNotice(`Limit saved. The grid will apply ${fields.limit} within a few seconds.`);
                setLimitDraft(null);
            } else if (path === "accounts") {
                setNotice("Account updated.");
                await load("accounts", setAccounts);
            } else {
                setNotice("Configuration saved. New sessions use it after the grid reloads.");
                await load("browsers", setCatalog);
            }
        } catch (error) {
            setNotice(error.message);
        } finally {
            setBusy(false);
        }
    };

    return (
        <div className="grid-admin">
            <h1>Administration</h1>
            <p className="grid-subtitle">Manage account access and browser settings.</p>
            <p className="admin-feedback" role="status">{notice}</p>
            <div className="admin-layout">
                <section className="grid-panel" aria-labelledby="admin-accounts">
                    <div className="grid-panel-header"><h2 id="admin-accounts">Accounts</h2></div>
                    {errors.accounts && <p className="grid-panel-message" role="alert">{errors.accounts}</p>}
                    {accounts && (
                        <ul className="admin-accounts">
                            {accounts.map(item => (
                                <li key={item.username}>
                                    <div><strong>{item.username}</strong><small>{item.role} · {item.status}</small></div>
                                    {item.role === "operator" && (
                                        <button type="button" disabled={busy} aria-label={`${actions[item.status]} ${item.username}`}
                                            onClick={() => save("accounts", { username: item.username, action: actions[item.status] })}>
                                            {actions[item.status]}
                                        </button>
                                    )}
                                </li>
                            ))}
                        </ul>
                    )}
                </section>
                <section className="grid-panel" aria-labelledby="admin-grid">
                    <div className="grid-panel-header">
                        <h2 id="admin-grid">Grid status</h2>
                        <button type="button" onClick={() => load("grid", setGrid)}>Refresh</button>
                    </div>
                    {errors.grid && <p className="grid-panel-message" role="alert">{errors.grid}</p>}
                    <dl className="admin-grid-details">
                        <div><dt>Version</dt><dd>{grid?.version || "—"}</dd></div>
                        <div><dt>Session limit</dt><dd>{state.total ?? "—"}</dd></div>
                        <div><dt>Active / queued</dt><dd>{state.used ?? "—"} / {state.queued ?? "—"}</dd></div>
                        <div><dt>Last configuration reload</dt><dd>{grid?.lastReloadTime ? new Date(grid.lastReloadTime).toLocaleString() : "—"}</dd></div>
                    </dl>
                    {grid?.limitEditable && (
                        <form className="admin-limit" onSubmit={event => {
                            event.preventDefault();
                            const value = Number(limitDraft);
                            if (limitDraft !== null && limitDraft !== "" && Number.isSafeInteger(value) && value >= 0) {
                                save("grid/limit", { limit: value });
                            }
                        }}>
                            <label>
                                Concurrent sessions
                                <input aria-describedby="admin-limit-help" type="number" min="0" step="1" required
                                    value={limitDraft ?? state.total ?? ""} onChange={event => setLimitDraft(event.target.value)} />
                            </label>
                            <button type="submit" disabled={busy || limitDraft === null || limitDraft === "" || Number(limitDraft) === state.total}>
                                Apply limit
                            </button>
                            <small id="admin-limit-help">Running sessions finish normally. A limit of 0 pauses new sessions.</small>
                        </form>
                    )}
                </section>
                <section className="grid-panel admin-wide" aria-labelledby="admin-browsers">
                    <div className="grid-panel-header">
                        <h2 id="admin-browsers">Browser configuration</h2>
                        {catalog?.configured && <a href="/admin/browsers/export">Download browsers.json</a>}
                    </div>
                    {errors.browsers && <p className="grid-panel-message" role="alert">{errors.browsers}</p>}
                    {catalog && !catalog.configured && <p className="grid-panel-message">Browser configuration is not mounted.</p>}
                    {catalog?.configured && (
                        <>
                            <p className="grid-panel-message">Settings affect new sessions. Use 0 for the grid default shared memory or to remove the temporary storage size override.</p>
                            {catalog.browsers.map(browser => (
                                <BrowserSettings key={JSON.stringify(browser)} {...{ browser, busy, save }} />
                            ))}
                        </>
                    )}
                </section>
                <AutomationTokens />
                <ContainerInventory inventory={inventory} error={errors["grid/containers"]}
                    refresh={() => load("grid/containers", setInventory)} />
                <section className="grid-panel admin-wide" aria-labelledby="admin-deployment">
                    <div className="grid-panel-header"><h2 id="admin-deployment">Service lifecycle</h2></div>
                    <p className="grid-panel-message">
                        Configuration Manager handles install, image downloads, start, stop, update, and cleanup on the host.
                        Service ports, startup arguments, and timeouts are deployment settings.
                    </p>
                </section>
            </div>
        </div>
    );
}
