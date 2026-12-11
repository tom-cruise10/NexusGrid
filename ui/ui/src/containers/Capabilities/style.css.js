import styled from "styled-components/macro";

const borderLangsColor = "var(--grid-border)";
const borderSectionColor = "var(--grid-surface)";
const unselectedColor = "var(--grid-border)";
const selectedColor = "var(--grid-accent)";
const errorColor = "var(--grid-error)";
const grayColor = "var(--grid-muted)";

export const StyledCapabilities = styled.div`
  width: 100%;
  display: grid;
  grid-template-columns: minmax(180px, 250px) minmax(0, 1fr);
  align-items: start;
  gap: 20px;
  margin-top: 20px;
  padding: 20px;
  background: var(--grid-surface);
  border: 1px solid var(--grid-border);
  border-radius: 14px;

  @media (max-width: 820px) {
    grid-template-columns: minmax(0, 1fr);
  }

  .setup {
    min-width: 0;

    button {
      width: 100%;
      margin-top: 10px;
      cursor: pointer;
    }
    
    
  }

  .browser-select-label {
    display: block;
    margin-bottom: 6px;
    color: var(--grid-text);
    font-size: 13px;
    font-weight: 650;
  }

  .capabilities-browser-select {
    .browser-select__control {
      min-height: 42px;
      background: var(--grid-inset);
      border: 1px solid var(--grid-border);
      border-radius: 8px;
      box-shadow: none;
    }

    .browser-select__control--is-focused {
      border-color: var(--grid-accent);
      box-shadow: 0 0 0 1px var(--grid-accent);
    }

    .browser-select__single-value,
    .browser-select__input,
    .browser-select__input input { color: var(--grid-text); }

    .browser-select__placeholder,
    .browser-select__dropdown-indicator,
    .browser-select__loading-indicator,
    .browser-select__menu-notice { color: var(--grid-muted); }

    .browser-select__indicator-separator { background: var(--grid-border); }

    .browser-select__menu {
      z-index: 3;
      overflow: hidden;
      background: var(--grid-surface);
      color: var(--grid-text);
      border: 1px solid var(--grid-border);
      border-radius: 8px;
      box-shadow: 0 8px 24px rgba(0, 0, 0, .18);
    }

    .browser-select__option { color: var(--grid-text); background: var(--grid-surface); }
    .browser-select__option--is-focused { color: var(--grid-text); background: var(--grid-accent-bg); }
    .browser-select__option--is-selected { color: var(--grid-on-action); background: var(--grid-action); }
  }

  .new-session {
    height: 2rem;
    border: 1px solid ${unselectedColor};
    border-radius: 3px;
    background-color: ${borderSectionColor};
    color: ${selectedColor};
    text-transform: uppercase;
    font-size: 1.1em;

    &:hover:not(:disabled) {
      border-color: ${selectedColor};
      background-color: var(--grid-inset);
    }

    &:disabled {
      border-color: ${borderLangsColor};
      background-color: var(--grid-inset);
      color: ${grayColor};
      cursor: default;
    }
    
     &.error-true {
      border-color: ${errorColor};
      color: ${errorColor};
    }
  }
  
  .new-session-more-capabilities {
    background: none;
    border: none;
    color: ${grayColor};
    text-align: left;
    padding: 0;
  }
  
  textarea.more-capabilities {
    border: 1px solid ${unselectedColor};
    border-radius: 3px;
    background-color: ${borderSectionColor};
    color: ${selectedColor};
    font-size: 13px;
    font-family: "Source Code Pro",Menlo,Monaco,Consolas,"Courier New",monospace;
    padding: 5px;
    resize: vertical;
    width: 100%;
    box-sizing: border-box;
    margin-top: 10px;
    
    &.error-true {
      border-color: ${errorColor};
      color: ${errorColor};
    }
  }

}

  .capabilities-example { min-width: 0; }
  .capabilities-langs {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
    padding-bottom: 10px;
  }

  .capabilities-lang {
    border: 1px solid var(--grid-border);
    border-radius: 6px;
    background: var(--grid-inset);
    color: var(--grid-text);
    padding: 5px 9px;
    text-transform: capitalize;
    cursor: pointer;
  }

  .capabilities-lang:hover,
  .capabilities-lang[aria-pressed="true"] {
    border-color: var(--grid-accent);
    background: var(--grid-accent-bg);
    color: var(--grid-accent);
  }

  .capabilities-code {
    min-width: 0;
    height: clamp(240px, 50vh, 480px);
    overflow: auto;
    background: #0b1424;
    border: 1px solid #33435c;
    border-radius: 10px;
  }

  pre { margin: 0; }

  pre code.hljs {
    display: block;
    width: max-content;
    min-width: 100%;
    padding: 14px;
    font-family: "Source Code Pro", Menlo, Monaco, Consolas, monospace;
    font-size: 13px;
    line-height: 1.5;
    color: #edf3ff;
    background: #0b1424;
  }

  pre code .hljs-comment { color: #aebdd4; }
  pre code .hljs-string,
  pre code .hljs-regexp { color: #94e6b6; }
  pre code .hljs-keyword,
  pre code .hljs-selector-tag { color: #d2b9ff; }
  pre code .hljs-number,
  pre code .hljs-literal { color: #ffd598; }
`;
