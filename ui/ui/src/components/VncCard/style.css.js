import styled from "styled-components/macro";

export const StyledVNC = styled.div`
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;

    &.fullscreen {
        position: absolute;
        height: 100%;
        width: 100%;
        z-index: 2;
        top: 0;
        left: 0;
    }

    .vnc-connection-status {
        color: var(--grid-text);
        font-size: 13px;
        font-weight: 600;
    }

    .vnc-connection-status_disconnected,
    .control_disconnected { color: var(--grid-error); }

    .vnc-connection-status_connecting,
    .vnc-connection-status_disconnecting,
    .control_connecting,
    .control_disconnecting { color: var(--grid-wait); }

    .vnc-view-link { display: grid; gap: 5px; width: 100%; }
    .vnc-view-link input { width: 100%; }

    .vnc-card {
        height: clamp(220px, 62vh, 450px);
        width: 100%;
        display: flex;
        flex-direction: column;
        border: 1px solid var(--grid-border);
        border-radius: 8px;
    }

    .vnc-card_fullscreen { height: 100%; z-index: 2; }
    .vnc-card_small { width: auto; height: auto; }

    .vnc-card__controls {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: 4px;
        min-height: 36px;
        padding: 3px 5px;
        background: var(--grid-inset);
        border-radius: 8px 8px 0 0;
    }

    .control {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 28px;
        height: 27px;
        border: 1px solid transparent;
        border-radius: 5px;
        color: var(--grid-text);
        background: transparent;
        text-decoration: none;
    }

    .control_disconnected { color: var(--grid-error); }
    .control_connecting, .control_disconnecting { color: var(--grid-wait); }

    a.control, button.control { cursor: pointer; }
    a.control:hover, button.control:hover, .control:focus-visible {
        border-color: var(--grid-border);
        background: var(--grid-surface);
    }

    .control_copy { margin-left: auto; }

    .vnc-card__content {
        min-height: 0;
        flex: 1;
        display: flex;
        flex-direction: column;
        background: #000;
    }

    .vnc-card_small .vnc-card__content { height: 0; overflow: hidden; }
    .vnc-screen { height: 100%; }
`;
