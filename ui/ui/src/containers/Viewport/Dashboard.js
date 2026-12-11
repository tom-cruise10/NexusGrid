import React from "react";
import { Link } from "react-router-dom";

import Sessions from "../../components/Sessions";

function Metric({ icon, label, value, tone }) {
    return (
        <article className="grid-metric">
            <div>
                <h2>{label}</h2>
                <strong>{value ?? "—"}</strong>
            </div>
            <span className={`grid-metric-icon grid-tone--${tone}`} aria-hidden="true">
                <i className={`icon dripicons-${icon}`} />
            </span>
        </article>
    );
}

function Capacity({ used, pending, total }) {
    const available = Number.isFinite(total) && Number.isFinite(used) && Number.isFinite(pending);
    const running = available && total > 0 ? Math.min(100, 100 * used / total) : 0;
    const occupied = available && total > 0 ? Math.min(100, 100 * (used + pending) / total) : 0;
    return (
        <section className="grid-panel grid-capacity" aria-labelledby="capacity-title">
            <div className="grid-panel-header">
                <h2 id="capacity-title">Slot utilization</h2>
            </div>
            <div className="grid-capacity-body">
                <div className="grid-capacity-ring" style={{ "--running": `${running}%`, "--occupied": `${occupied}%` }}>
                    <div>
                        <strong>{available && total > 0 ? `${Math.round(occupied)}%` : "—"}</strong>
                        <span>Occupied</span>
                    </div>
                </div>
                <dl className="grid-capacity-breakdown">
                    <div className="grid-tone--blue"><dt>Running</dt><dd>{used ?? "—"}</dd></div>
                    <div className="grid-tone--violet"><dt>Starting</dt><dd>{pending ?? "—"}</dd></div>
                    <div className="grid-tone--neutral"><dt>Free</dt><dd>{available ? Math.max(0, total - used - pending) : "—"}</dd></div>
                </dl>
            </div>
        </section>
    );
}

const browserNames = { chrome: "Chrome", firefox: "Firefox", opera: "Opera", microsoftedge: "Edge" };

export default function Dashboard({ state, browsers, sessions, query, setQuery }) {
    const { used, pending, queued, total, browsers: catalog = {} } = state;
    const hasCapacity = Number.isFinite(total) && Number.isFinite(used) && Number.isFinite(pending);
    const remaining = hasCapacity ? Math.max(total - used - pending, 0) : null;
    const entries = Object.entries(catalog || {});
    return (
        <>
            <div className="grid-heading">
                <div>
                    <h1>Grid overview</h1>
                    <p className="grid-subtitle">Browser Automation Engine</p>
                </div>
                <Link className="grid-primary" to="/capabilities/">
                    <i className="icon dripicons-plus" aria-hidden="true" /> New session
                </Link>
            </div>
            <div className="grid-metrics" aria-label="Grid capacity">
                <Metric icon="monitor" tone="blue" label="Active sessions" value={used} />
                <Metric icon="loading" tone="violet" label="Starting" value={pending} />
                <Metric icon="clock" tone="amber" label="Queued" value={queued} />
                <Metric icon="stack" tone="green" label="Available slots" value={remaining} />
            </div>
            <div className="grid-panels">
                <section className="grid-panel" aria-labelledby="sessions-title">
                    <div className="grid-panel-header">
                        <h2 id="sessions-title">Live sessions <span className="grid-count">{Object.keys(sessions).length}</span></h2>
                        <label className="grid-search">
                            <i className="icon dripicons-search" aria-hidden="true" />
                            <input type="search" aria-label="Filter sessions" placeholder="Filter sessions" value={query} onChange={event => setQuery(event.target.value)} />
                        </label>
                    </div>
                    <Sessions sessions={sessions} query={query.trim()} />
                </section>
                <div className="grid-side-panels">
                    <Capacity used={used} pending={pending} total={total} />
                    <section className="grid-panel" aria-labelledby="browser-title">
                        <div className="grid-panel-header"><h2 id="browser-title">Browser catalog</h2></div>
                        {entries.length === 0 && <p className="grid-panel-message">Browser catalog unavailable.</p>}
                        <ul className="grid-browser-list">
                            {entries.map(([browser, versions]) => (
                                <li key={browser}>
                                    <span className="grid-browser-icon"><i className="icon dripicons-browser" aria-hidden="true" /></span>
                                    <div>
                                        <h3>{browserNames[browser] || browser}</h3>
                                        <div className="grid-browser-versions">
                                            {Object.keys(versions || {}).map(item => <span key={item}>{item}</span>)}
                                        </div>
                                    </div>
                                    <small>{(browsers && browsers[browser]) || 0} active</small>
                                </li>
                            ))}
                        </ul>
                    </section>
                </div>
            </div>
        </>
    );
}
