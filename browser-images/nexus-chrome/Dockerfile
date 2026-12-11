FROM golang:1.27.5 AS helpers
WORKDIR /src
COPY nexus-chrome/devtools/ ./devtools/
COPY selenium/base/xseld/main.go ./xseld/main.go
RUN cd devtools && go mod download && CGO_ENABLED=0 go build -trimpath -o /devtools . && \
    CGO_ENABLED=0 go build -trimpath -o /xseld /src/xseld/main.go

FROM ubuntu:24.04 AS browser
ARG CFT_PLATFORM=linux64
RUN apt-get update && apt-get install -y --no-install-recommends unzip && rm -rf /var/lib/apt/lists/*
COPY nexus-chrome/.downloads/chrome.zip nexus-chrome/.downloads/chromedriver.zip /tmp/
RUN unzip -q /tmp/chrome.zip -d /opt && unzip -q /tmp/chromedriver.zip -d /opt && \
    mv "/opt/chrome-$CFT_PLATFORM" /opt/chrome && \
    mv "/opt/chromedriver-$CFT_PLATFORM" /opt/chromedriver

FROM ubuntu:24.04
ARG CHROME_VERSION
LABEL org.opencontainers.image.version=$CHROME_VERSION
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get upgrade -y --no-install-recommends && \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates fonts-liberation \
      libasound2t64 libatk-bridge2.0-0t64 libatk1.0-0t64 libatspi2.0-0t64 libcups2t64 libdbus-1-3 \
      libdrm2 libgbm1 libglib2.0-0t64 libgtk-3-0t64 libnspr4 libnss3 libx11-6 libxcomposite1 libxdamage1 \
      libxext6 libxfixes3 libxkbcommon0 libxrandr2 xvfb xauth x11vnc fluxbox wmctrl xsel && \
    rm -rf /var/lib/apt/lists/* && useradd -m browser
COPY --from=browser /opt/ /opt/
COPY --from=helpers /devtools /xseld /usr/local/bin/
COPY --chmod=0755 nexus-chrome/google-chrome /usr/bin/google-chrome
COPY --chmod=0755 nexus-chrome/start-chrome /usr/local/bin/start-chrome
RUN test "$(/usr/bin/google-chrome --version | awk '{print $NF}')" = "$CHROME_VERSION" && \
    test "$(/opt/chromedriver/chromedriver --version | awk '{print $2}')" = "$CHROME_VERSION"
USER browser
EXPOSE 4444 5900 7070 9090
ENTRYPOINT ["/usr/local/bin/start-chrome"]
