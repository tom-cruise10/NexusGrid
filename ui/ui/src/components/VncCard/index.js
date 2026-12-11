import React, { Component } from "react";
import { Link } from "react-router-dom";

import VncScreen from "./VncScreen";
import { StyledVNC } from "./style.css";
import { ajax } from "rxjs/ajax";

export default class VncCard extends Component {
    state = { connection: "connecting" };

    connection = (connection) => {
        this.setState({ connection: connection });
    };

    handleFullscreen = () => {
        this.props.onVNCFullscreenChange(!this.state.fullscreen);
        this.setState({ fullscreen: !this.state.fullscreen });
    };

    handleLock = () => {
        this.setState({ unlocked: !this.state.unlocked });
        this.screen && this.screen.lock(!this.state.unlocked);
    };

    createViewLink = async () => {
        try {
            const response = await fetch(`/admin/vnc-view/${encodeURIComponent(this.props.session)}`, { method: "POST" });
            if (!response.ok) throw new Error((await response.text()).trim() || "Could not create view link.");
            const { url } = await response.json();
            this.setState({ viewLink: url, viewError: "" });
        } catch (error) {
            this.setState({ viewError: error.message });
        }
    };

    render() {
        const { origin, session, browser = {}, className, viewTicket, canShare } = this.props;
        const { connection, fullscreen, unlocked, viewLink, viewError } = this.state;
        const connected = connection === "connected";

        if (browser.caps && !browser.caps.enableVNC) {
            return <span />;
        }

        return (
            <StyledVNC className={`${className} ${fullscreen && "fullscreen"}`}>
                <div className={`vnc-card ${!connected && "vnc-card_small"} ${fullscreen && "vnc-card_fullscreen"}`}>
                    <div className="vnc-card__controls">
                        <Back />
                        <Connection connection={connection} />
                        {canShare && connected && !viewTicket && <button type="button" onClick={this.createViewLink}>Share view</button>}
                        {connected && !viewTicket && <Lock locked={!unlocked} handleLock={this.handleLock} />}
                        {connected && <Fullscreen handleFullscreen={this.handleFullscreen} fullscreen={fullscreen} />}
                        {connected && !viewTicket && (
                            <Clipboard
                                upload={copyFromDocker}
                                session={session}
                                title="Copy from browser"
                                operator={"copy"}
                            />
                        )}
                        {connected && !viewTicket && (
                            <Clipboard
                                upload={pasteToDocker}
                                session={session}
                                title="Paste into browser"
                                operator={"upload"}
                            />
                        )}
                    </div>

                    <div className="vnc-card__content">
                        <VncScreen
                            ref={(instance) => {
                                this.screen = instance;
                            }}
                            session={session}
                            viewTicket={viewTicket}
                            origin={origin}
                            onUpdateState={(state) => this.connection(state)}
                        />
                    </div>
                </div>

                {viewLink && <label className="vnc-view-link">
                    View link expires in 5 minutes
                    <input readOnly value={viewLink} onFocus={event => event.target.select()} />
                </label>}
                {viewError && <p role="alert">{viewError}</p>}
                {!connected && (
                    <div role="status" className={`vnc-connection-status vnc-connection-status_${connection}`}>VNC {connection}</div>
                )}
            </StyledVNC>
        );
    }
}
function copyFromDocker(sessionId) {
    const request = {
        url: "/clipboard/" + sessionId,
        method: "GET",
        async: false,
        responseType: "text",
    };
    ajax(request).subscribe((x) => {
        if (navigator.clipboard) {
            navigator.clipboard.writeText(x.response);
        }
    });
}

function pasteToDocker(sessionId) {
    if (navigator.clipboard) {
        navigator.clipboard.readText().then((text) => {
            let request = {
                url: "/clipboard/" + sessionId,
                method: "POST",
                body: text,
                async: false,
                headers: { "Content-Type": "application/x-www-form-urlencoded" },
            };
            ajax(request).subscribe((msg) => msg);
        });
    }
}

function Back() {
    return (
        <Link className="control" to="/" aria-label="Back to overview" title="Back to overview">
            <span className="icon dripicons-arrow-left" aria-hidden="true" />
        </Link>
    );
}

function Connection({ connection }) {
    if (connection === "connected") {
        return null;
    }
    const icon = connection === "disconnected" ? "document-delete" : "dots-3";
    return (
        <span className={`control control_${connection}`} aria-hidden="true">
            <span className={`icon dripicons-${icon}`} />
        </span>
    );
}

function Fullscreen({ handleFullscreen, fullscreen }) {
    const label = fullscreen ? "Exit fullscreen" : "Enter fullscreen";
    return (
        <button type="button" className="control" onClick={handleFullscreen} title={label} aria-label={label}>
            <span className={`icon dripicons-${fullscreen ? "chevron-down" : "chevron-up"}`} aria-hidden="true" />
        </button>
    );
}

function Clipboard({ upload, session, title, operator }) {
    return (
        <button type="button" className={`control control_${operator}`} onClick={() => upload(session)} title={title} aria-label={title}>
            <span className={`icon dripicons-${operator}`} aria-hidden="true" />
        </button>
    );
}

function Lock({ locked, handleLock }) {
    const label = locked ? "Unlock screen" : "Lock screen";
    return (
        <button type="button" className="control" onClick={handleLock} title={label} aria-label={label}>
            <span className={`icon dripicons-${locked ? "lock" : "lock-open"}`} aria-hidden="true" />
        </button>
    );
}
