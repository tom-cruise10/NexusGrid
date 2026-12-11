import React from "react";
import { Link } from "react-router-dom";
import { CSSTransition, TransitionGroup } from "react-transition-group";
import { StyledSessions } from "./style.css";
import BeatLoader from "react-spinners/BeatLoader";

import styled from "styled-components/macro";
import { useSessionDelete } from "./service";

const Sessions = ({ sessions = {}, query = "" }) => {
    function withQuery(query, sessions) {
        return id => {
            if (id.includes(query)) {
                return true;
            }

            if (sessions[id].caps.name && sessions[id].caps.name.toLowerCase().includes(query.toLowerCase())) {
                return true;
            }

            if (sessions[id].caps.browserName.toLowerCase().includes(query.toLowerCase())) {
                return true;
            }

            return query === "";
        };
    }

    const ids = Object.keys(sessions)
        .filter(withQuery(query, sessions))
        // moving manual on top
        // can be moved to golang actually
        .sort(a => (sessions[a].caps.labels && sessions[a].caps.labels.manual ? -1 : 1));

    return (
        <StyledSessions>
            <TransitionGroup className="sessions__list">
                {ids.map(id => {
                    return (
                        <CSSTransition key={id} timeout={500} classNames="session_state" unmountOnExit>
                            <Session id={id} session={sessions[id]} />
                        </CSSTransition>
                    );
                })}
            </TransitionGroup>
            <CSSTransition
                in={!ids.length}
                timeout={500}
                exit={false}
                classNames="sessions__no-any_state"
                unmountOnExit
            >
                <div className="no-any">
                    <span className="session-empty-icon"><i className="icon dripicons-monitor" aria-hidden="true" /></span>
                    <strong>{query ? "No matching sessions" : "No active sessions"}</strong>
                    <span>{query ? "Try a different filter." : "New browser sessions will appear here."}</span>
                </div>
            </CSSTransition>
        </StyledSessions>
    );
};

const Session = ({ id, session: { quota, caps } }) => {
    const [deleting, deleteSession] = useSessionDelete(id);

    return (
        <div className={`session ${(caps.labels && caps.labels.manual && "session_manual") || ""}`}>
            <SessionId>
                <span className="quota">{quota}</span> /{" "}
                <Link to={deleting ? `#` : `/sessions/${id}`} className="id">
                    {id.substring(0, id.indexOf('-') === -1 ? 8 : id.indexOf('-'))}
                </Link>
            </SessionId>
            <Link className="identity" to={deleting ? `#` : `/sessions/${id}`}>
                <div className="browser">
                    <span className="name">{caps.browserName}</span>
                    <span className="version">{caps.version}</span>
                </div>

                {caps.name && (
                    <div className="session-name" title={caps.name}>
                        {caps.name}
                    </div>
                )}
            </Link>

            <Capabilities>
                {caps.labels && caps.labels.manual && <span className="capability capability__manual">MANUAL</span>}
                {caps.enableVNC && <span className="capability">VNC</span>}
                {caps.screenResolution && (
                    <span className="capability  capability__resolution">{caps.screenResolution}</span>
                )}
            </Capabilities>
            <Actions>
                {caps.labels && caps.labels.manual && (
                    <button type="button" className="capability capability__session-delete" disabled={deleting} aria-label="Delete session" onClick={deleteSession}>
                        {deleting ? (
                            <BeatLoader size={2} color={"#fff"} />
                        ) : (
                            <span title="Delete" className="icon dripicons-trash" />
                        )}
                    </button>
                )}
            </Actions>
        </div>
    );
};

const primaryColor = "var(--grid-text)";
const secondaryColor = "var(--grid-muted)";

const SessionId = styled.div`
    display: flex;
    align-items: center;
    flex-shrink: 0;
    flex-basis: 118px;
    padding-right: 5px;

    .quota {
        color: ${secondaryColor};
        margin-right: 3px;
    }

    .id {
        margin-left: 3px;
        text-decoration: none;
        color: ${primaryColor};
    }
`;

const Capabilities = styled.div`
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 5px;
`;

const Actions = styled.div`
    display: flex;
    align-items: center;
`;

export default Sessions;
