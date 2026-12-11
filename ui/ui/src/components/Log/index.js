import React, { Component } from "react";
import { Terminal } from "xterm";
import { FitAddon } from "xterm-addon-fit";
import urlTo from "../../util/urlTo";
import isSecure from "../../util/isSecure";

import "xterm/css/xterm.css";
import { StyledLog } from "./style.css";
import { BehaviorSubject, defer, fromEvent, Observable } from "rxjs";
import { debounceTime, distinctUntilChanged, filter, map, startWith, switchMap, tap } from "rxjs/operators";

export default class Log extends Component {
    constructor(props) {
        super(props);

        const terminal = new Terminal({
            cursorBlink: false,
            tabStopWidth: 4,
            disableStdin: true,
            enableBold: false,
            fontSize: 13,
            lineHeight: 1,
            theme: {
                background: "#111827",
                foreground: "#e6edf7",
                brightBlue: "#a9cbff",
                brightGreen: "#8ce6b3",
                brightRed: "#ff9ea8",
            },
        });
        const fitAddon = new FitAddon();
        terminal.loadAddon(fitAddon);
        this.term = terminal;
        this.fitAddon = fitAddon;
        this.props$ = new BehaviorSubject(props);
    }

    UNSAFE_componentWillReceiveProps(nextProps) {
        this.props$.next(nextProps);
    }

    componentDidMount() {
        this.term.open(this.termel);
        this.fitAddon.fit();
        this.term.writeln("\x1b[94mInitializing…\x1b[0m");

        this.resize = fromEvent(window, "resize")
            .pipe(
                debounceTime(100),
                startWith({}),
                tap(() => this.fitAddon.fit())
            )
            .subscribe();

        this.subscription = this.props$
            .pipe(
                filter(it => it && it.session && it.origin && it.browser),
                distinctUntilChanged((prev, { origin }) => prev.origin === origin),
                map(({ session }) => {
                    const wsProxyUrl = urlTo(window.location.href);
                    return `${isSecure(wsProxyUrl) ? "wss" : "ws"}://${wsProxyUrl.host}/ws/logs/${session}`;
                }),
                switchMap(ws => {
                    return defer(() => {
                        this.term.clear();

                        return new Observable(observer => {
                            observer.next(`Connecting to ${ws}...\n\r`);

                            const socket = new WebSocket(ws);
                            const decoder = new TextDecoder("utf8");

                            socket.binaryType = "arraybuffer";
                            socket.onmessage = event => {
                                if (event) {
                                    observer.next(decoder.decode(event.data) + "\r");
                                }
                            };

                            socket.onopen = () => {
                                observer.next("\x1b[92mConnected\x1b[0m\r\n");
                            };

                            socket.onclose = () => {
                                observer.next("\x1b[91mDisconnected\x1b[0m\r\n");
                            };

                            return () => {
                                socket && socket.readyState !== WebSocket.CLOSED && socket.close();
                            };
                        });
                    });
                })
            )
            .subscribe(msg => this.term.write(msg));
    }

    componentWillUnmount() {
        this.resize && this.resize.unsubscribe();
        this.subscription && this.subscription.unsubscribe();
        this.term.dispose();
    }

    render() {
        const { hidden, className } = this.props;

        return (
            <StyledLog className={`${className} hidden-${hidden}`}>
                <div className="log-card">
                    <div className="log-card__content">
                        <div
                            className="term"
                            ref={term => {
                                this.termel = term;
                            }}
                        />
                    </div>
                </div>
            </StyledLog>
        );
    }
}
