import styled from "styled-components/macro";

export const StyledSession = styled.div`
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
    margin-top: 16px;

    .interactive {
        display: flex;
        flex-wrap: wrap;
        min-width: 0;
        gap: 14px;
    }

    .session-interactive-card,
    .session-info {
        padding: 16px;
        border: 1px solid var(--grid-border);
        border-radius: 12px;
        background: var(--grid-surface);
        min-width: 0;
    }

    .session-interactive-card { flex: 1 1 360px; max-width: 100%; overflow: auto; }

    @media (max-width: 600px) {
        .session-interactive-card { flex-basis: 100%; }
        .session-interactive-card, .session-info { padding: 12px; }
    }
    .session-interactive-card h2 { margin: 0 0 12px; font-size: 16px; }
    .session-info__main,
    .session-browser {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 8px;
    }

    .session-info__main { justify-content: space-between; overflow-wrap: anywhere; }
    .session-browser__name { text-transform: capitalize; font-weight: 650; }

    .session-browser__quota,
    .session-browser__version,
    .session-browser__resolution,
    .session-browser__version-separator,
    .session-info__id { color: var(--grid-muted); }

    .custom-capabilities__name {
        margin-top: 8px;
        color: var(--grid-text);
        font-family: ui-monospace, monospace;
        overflow-wrap: anywhere;
    }
`;
