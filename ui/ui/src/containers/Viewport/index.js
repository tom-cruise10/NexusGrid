import React, { useEffect, useState } from "react";
import { HashRouter as Router, Link, Route, Switch, useLocation } from "react-router-dom";
import { merge, Observable, of, timer } from "rxjs";
import { catchError, delayWhen, flatMap, map, pluck, retryWhen, tap } from "rxjs/operators";
import { ajax } from "rxjs/ajax";
import { useObservable } from "rxjs-hooks";
import "event-source-polyfill";

import { GlobalStyle } from "./styles.css";
import "./dashboard.css";
import Dashboard from "./Dashboard";
import Admin from "../Admin";
import Navigation from "../../components/Navigation";
import Capabilities from "../Capabilities";
import Session from "../../components/Session";
import VncCard from "../../components/VncCard";
import Videos from "../../components/Videos";

const themes = [
    { value: "system", label: "System", icon: "monitor" },
    { value: "light", label: "Light", icon: "brightness-max" },
    { value: "dark", label: "Dark", icon: "brightness-low" },
    { value: "high-contrast", label: "High contrast", icon: "brightness-medium" },
];
const themeKey = "nexus-grid-theme";

function loadTheme() {
    try {
        const theme = window.localStorage.getItem(themeKey);
        return themes.some(({ value }) => value === theme) ? theme : "dark";
    } catch {
        return "dark";
    }
}

function Connection({ status, sse }) {
    const health = status === "error" || sse === "error" ? "error" : status === "ok" && sse === "ok" ? "ok" : "waiting";
    const message = { error: "Connection issue", ok: "Grid online", waiting: "Connecting" }[health];
    return <span className={`grid-connection grid-connection--${health}`} role="status">{message}</span>;
}

function Workspace({ state, browsers, sessions, origin, status, sse, theme, changeTheme, viewer }) {
    const { pathname } = useLocation();
    const isOverview = pathname === "/";
    const isSessions = pathname.startsWith("/sessions/");
    const isVideos = pathname === "/videos";
    const title = pathname === "/admin" ? "Administration" : isOverview ? "Overview" : isSessions ? "Session details" : isVideos ? "Recordings" : "Capabilities";
    const [query, setQuery] = useState("");
    const [recordingQuery, setRecordingQuery] = useState("");
    const links = [
        { href: "/", title: "Overview", icon: "view-apps", exact: true },
        { href: "/capabilities/", title: "Capabilities", icon: "gear", exact: true },
        ...(viewer?.role === "admin" ? [{ href: "/admin", title: "Admin", icon: "lock", exact: true }] : []),
        ...(state.videos ? [{ href: "/videos", title: "Recordings", icon: "media-play", exact: true }] : []),
    ];

    return (
        <div className="grid-shell" data-theme={theme}>
            <aside className="grid-sidebar">
                <Link to="/" className="grid-brand">
                    <img src={`${process.env.PUBLIC_URL}/nexus-grid.svg`} alt="" width="42" height="42" />
                    <strong>Nexus Grid</strong>
                </Link>
                <Navigation links={links} />
                <div className="grid-sidebar-footer">
                    <fieldset className="grid-theme">
                        <legend>Appearance</legend>
                        <div className="grid-theme-options">
                            {themes.map(({ value, label, icon }) => (
                                <label key={value}>
                                    <input type="radio" name="grid-theme" value={value} checked={theme === value} onChange={() => changeTheme(value)} />
                                    <span><i className={`icon dripicons-${icon}`} aria-hidden="true" />{label}</span>
                                </label>
                            ))}
                        </div>
                    </fieldset>
                </div>
            </aside>
            <div className="grid-workspace">
                <header className="grid-topbar">
                    <span className="grid-breadcrumb"><span>Workspace</span><i className="icon dripicons-chevron-right" aria-hidden="true" />{title}</span>
                    <div className="grid-topbar-actions">
                        <Connection status={status} sse={sse} />
                        {viewer && (
                            <form action="/logout" method="post" className="grid-profile">
                                <span title={viewer.user}>{viewer.user}</span>
                                <button type="submit">Sign out</button>
                            </form>
                        )}
                    </div>
                </header>
                <main className="grid-content">
                    <Switch>
                        <Route exact path="/admin" render={() => viewer?.role === "admin"
                            ? <Admin state={state} />
                            : <p>{viewer ? "Administrator access required." : "Checking account access…"}</p>
                        } />
                        <Route exact path="/" render={() => (
                            <Dashboard {...{ state, browsers, sessions, query, setQuery }} />
                        )} />
                        <Route exact path="/videos" render={() => (
                            <>
                                <h1>Recordings</h1>
                                <label className="grid-search">
                                    <i className="icon dripicons-search" aria-hidden="true" />
                                    <input type="search" aria-label="Filter recordings" placeholder="Filter recordings" value={recordingQuery} onChange={event => setRecordingQuery(event.target.value)} />
                                </label>
                                <Videos videos={state.videos || []} query={recordingQuery} />
                            </>
                        )} />
                        <Route exact path="/capabilities" render={() => (
                            <>
                                <h1>Capabilities</h1>
                                <p className="grid-subtitle">Configure browser options and start a manual session.</p>
                                <Capabilities browsers={state.browsers} origin={origin} />
                            </>
                        )} />
                        <Route exact path="/view/:session/:ticket" render={({ match }) => (
                            <>
                                <h1>Live browser view</h1>
                                <VncCard session={match.params.session} viewTicket={match.params.ticket} origin={origin}
                                    onVNCFullscreenChange={() => {}} />
                            </>
                        )} />
                        <Route path="/sessions/:session" render={({ match }) => (
                            <>
                                <Link className="grid-back" to="/">← Back to overview</Link>
                                <h1>Session details</h1>
                                <Session session={match.params.session} origin={origin} browser={sessions[match.params.session]} canShare={viewer?.role === "admin"} />
                            </>
                        )} />
                    </Switch>
                </main>
            </div>
        </div>
    );
}

const Viewport = () => {
    const [{ status, sse }, onStatus] = useState({ status: "unknown", sse: "unknown" });
    const [theme, setTheme] = useState(loadTheme);
    const [viewer, setViewer] = useState(null);

    useEffect(() => {
        const controller = new AbortController();
        fetch("/auth/session", { signal: controller.signal })
            .then(response => response.ok && response.json())
            .then(session => session && setViewer(session))
            .catch(() => {});
        return () => controller.abort();
    }, []);

    const changeTheme = value => {
        setTheme(value);
        try {
            window.localStorage.setItem(themeKey, value);
        } catch {
            // The current page still applies the selected theme.
        }
    };

    const { origin, state = {}, browsers = {}, sessions = {} } = useObservable(
        in$ => {
            return in$.pipe(
                flatMap(([pushStatus]) =>
                    merge(
                        ajax("/status").pipe(
                            pluck("response"),
                            tap(() => pushStatus({ status: "ok" })),
                            catchError(e => {
                                pushStatus({ status: "error" });
                                return of();
                            })
                        ),

                        new Observable(observer => {
                            const sse = new EventSource("/events");

                            sse.onmessage = x => observer.next(x.data);
                            sse.onerror = x => observer.error(x);
                            sse.onopen = () => pushStatus({ sse: "ok" });

                            return () => {
                                sse.close();
                            };
                        }).pipe(
                            map(event => JSON.parse(event)),
                            map(event => {
                                if (!event) {
                                    pushStatus({ status: "error" });
                                    return {};
                                }

                                if (event.errors && event.errors.length) {
                                    pushStatus({ status: "error", sse: "ok" });
                                    return event;
                                }

                                if (event.state) {
                                    pushStatus({ status: "ok", sse: "ok" });
                                    return event;
                                } else {
                                    console.error("Wrong data from backend", event);
                                    pushStatus({ status: "error" });
                                    return {
                                        ...event,
                                        errors: [],
                                    };
                                }
                            }),
                            retryWhen(errs =>
                                errs.pipe(
                                    tap(err => {
                                        console.error("Error connecting to SSE", err.target ? err.target.url : err);
                                        pushStatus({
                                            sse: "error",
                                            status: "unknown",
                                        });
                                    }),
                                    delayWhen(() => timer(3000))
                                )
                            )
                        )
                    )
                )
            );
        },
        {
            state: {},
        },
        [onStatus]
    );

    return (
        <>
            <GlobalStyle />
            <Router>
                <Workspace {...{ state, browsers, sessions, origin, status, sse, theme, changeTheme, viewer }} />
            </Router>
        </>
    );
};

export default Viewport;
