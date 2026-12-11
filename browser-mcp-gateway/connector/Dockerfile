FROM node:22-alpine AS dependencies
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --ignore-scripts --no-audit --no-fund
COPY cdp.patch browser-context.patch /tmp/
RUN apk add --no-cache patch && \
    patch -d node_modules/@ejazullah/browser-mcp -p1 < /tmp/cdp.patch && \
    patch -d node_modules/@ejazullah/browser-mcp -p1 < /tmp/browser-context.patch

FROM node:22-alpine
WORKDIR /app
ENV PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1
COPY --from=dependencies /app/node_modules ./node_modules
USER node
EXPOSE 8932
ENTRYPOINT ["node", "node_modules/@ejazullah/browser-mcp/cli.js"]
CMD ["--port", "8932", "--host", "0.0.0.0", "--compact-snapshot", "--max-response-chars", "7000", "--tools", "navigate,navigate_back,snapshot,click,type,select_option,press_key,wait_for,handle_dialog,fusion_fields,connect_cdp,disconnect_cdp"]
