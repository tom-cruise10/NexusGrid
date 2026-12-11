import styled from "styled-components/macro";

const contentBgColor = "#131614";
const colorBorder = "var(--grid-border)";
const colorAccent = "var(--grid-accent)";
const colorDelete = "var(--grid-error)";

export const StyledVideo = styled.div`
    display: flex;
    flex-direction: column;
    flex: 1 1 45%;
    padding: 10px 20px;
    margin-bottom: 30px;
    min-width: 0;
    max-width: 100%;
    border: 1px solid var(--grid-border);
    background: var(--grid-surface);
    border-radius: 12px;

    &:hover {
        .video {
            .controls {
                visibility: visible;
            }
        }
    }

    .name {
        color: var(--grid-text);
        font-size: 1.3em;
        font-weight: 300;
        padding: 0 5px 10px 0;
        border-bottom: 1px dashed ${colorBorder};
        overflow-wrap: anywhere;
        line-height: 30px;
        height: 30px;
    }

    .video {
        display: flex;
        flex: 1;
        min-width: 0;
        min-height: clamp(160px, 42vh, 300px);

        .controls {
            display: flex;
            flex-direction: column;
            align-items: center;
            flex: 0;
            flex-basis: 40px;
            color: var(--grid-text);


            .control {
                flex-basis: 50px;
                display: flex;
                justify-content: center;
                align-items: center;
                width: 100%;
                border-bottom: 1px dashed ${colorBorder};

                a {
                    text-decoration: none;
                    color: var(--grid-text);

                    &:hover {
                        color: ${colorAccent};
                    }
                }

                .delete {
                    cursor: pointer;
                    &:hover {
                        color: ${colorDelete};
                    }
                }
            }
        }

        .content {
            display: flex;
            flex: 1;
            padding: 5px;
            flex-basis: 0;
            min-width: 0;
            background-color: ${contentBgColor};
            justify-content: center;
            align-items: center;

            video {
                width: 100%;
                height: 100%;
            }
        }
    }
`;

export const StyledVideos = styled.div`
    .videos__list {
        display: flex;
        flex-wrap: wrap;
        gap: 16px;
    }

    .video__container {
        //TRANSITIONS
        &_state-enter {
            opacity: 0.01;
        }

        &_state-enter-active {
            opacity: 1;
            transition: opacity 500ms ease-in;
        }

        &_state-exit {
            opacity: 1;
        }

        &_state-exit-active {
            opacity: 0.01;
            transition: opacity 500ms ease-out;
        }
    }

    .no-any {
        color: var(--grid-text);
        display: flex;
        flex-wrap: wrap;
        flex-direction: column;
        align-items: center;
        font-size: 1.2em;
        justify-content: center;

        .nosession-any-text {
            margin: 10px;
        }

        // don't show until all videos are gone
        &_state-enter-active {
            display: none;
        }
    }
`;
