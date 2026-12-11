import { createGlobalStyle } from "styled-components/macro";

export const GlobalStyle = createGlobalStyle`
    * { box-sizing: border-box; }

    body {
        margin: 0;
        font: 14px/1.5 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
    }

    button, input, select { font: inherit; }
    :focus-visible { outline: 2px solid var(--grid-accent, #2563eb); outline-offset: 3px; }
`;
