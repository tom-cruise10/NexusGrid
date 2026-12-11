FROM node:22-alpine
WORKDIR /app
COPY server.mjs ./
USER node
EXPOSE 8933
ENTRYPOINT ["node", "server.mjs"]
