import styled from "styled-components/macro";

export const StyledSessions = styled.div`
    .no-any {
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        min-height: 235px;
        gap: 7px;
        padding: 16px;
        color: var(--grid-muted);
        text-align: center;
    }

    .no-any strong { color: var(--grid-text); font-size: 15px; }

    .session-empty-icon {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 48px;
        height: 48px;
        margin-bottom: 5px;
        border-radius: 12px;
        color: var(--grid-accent);
        background: var(--grid-accent-bg);
        font-size: 19px;
    }

    .sessions__list { padding: 0 16px; }

    .session {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: 8px;
        padding: 12px 0;
    }

    .session + .session { border-top: 1px solid var(--grid-border); }
    .session_state-enter, .session_state-exit-active { opacity: 0; }
    .session_state-enter-active, .session_state-exit { opacity: 1; }
    .session_state-enter-active, .session_state-exit-active { transition: opacity 350ms; }

    .identity {
        min-width: 110px;
        flex: 1;
        color: var(--grid-text);
        text-decoration: none;
        overflow-wrap: anywhere;
    }

    .identity:hover, .id:hover { text-decoration: underline; }
    .browser .name { text-transform: capitalize; font-weight: 650; }
    .browser .version { margin-left: 5px; color: var(--grid-muted); font-size: 12px; }
    .session-name { color: var(--grid-muted); font-size: 12px; }

    .capability {
        border: 1px solid var(--grid-border);
        border-radius: 5px;
        padding: 2px 5px;
        color: var(--grid-accent);
        font-size: 11px;
    }

    .capability__manual { color: var(--grid-wait); }
    .capability__resolution { color: var(--grid-muted); }
    .capability__session-delete { color: var(--grid-error); background: transparent; cursor: pointer; }
`;
