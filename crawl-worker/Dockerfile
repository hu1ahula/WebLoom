FROM node:24-bookworm-slim

WORKDIR /app
ENV NODE_ENV=production \
    CRAWL_REQUIRE_CDP=true

COPY package.json package-lock.json ./
RUN npm ci --omit=dev --ignore-scripts --no-audit --no-fund \
    && npm cache clean --force \
    && mkdir -p /input /app/skills /app/tools /app/runs \
    && chown node:node /app/runs

COPY src/*.ts ./src/
USER node
ENTRYPOINT ["node", "src/cli.ts"]
CMD ["/input/task.json"]
