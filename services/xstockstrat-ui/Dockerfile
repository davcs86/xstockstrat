ARG UI_THEME=staging

FROM node:24-alpine AS base
RUN corepack enable && corepack prepare pnpm@9.15.9 --activate
# Configure npm to retry failed requests and use longer timeouts
RUN npm config set fetch-timeout 120000 && \
    npm config set fetch-retry-mintimeout 20000 && \
    npm config set fetch-retry-maxtimeout 120000 && \
    npm config set fetch-retries 5

FROM base AS deps
WORKDIR /workspace
COPY pnpm-workspace.yaml package.json pnpm-lock.yaml .npmrc ./
COPY packages/proto/gen/ts/ ./packages/proto/gen/ts/
COPY services/xstockstrat-ui/package.json ./services/xstockstrat-ui/
RUN pnpm install --frozen-lockfile --filter xstockstrat-ui...

FROM base AS builder
WORKDIR /workspace
COPY --from=deps /workspace ./
COPY services/xstockstrat-ui/ ./services/xstockstrat-ui/
ARG UI_THEME
RUN pnpm --filter xstockstrat-ui run build
# The server keeps its runtime dependencies external: ship them, and only them.
RUN pnpm --filter xstockstrat-ui deploy --prod /runtime

FROM node:24-alpine AS runner
ARG UI_THEME
LABEL io.xstockstrat.ui-theme=$UI_THEME
WORKDIR /app
# NODE_ENV=production also makes the session cookies Secure (src/lib/server/auth.ts).
# SHUTDOWN_TIMEOUT stays under the orchestrator's stop grace: an alert stream is open on every page.
# BODY_SIZE_LIMIT is above the largest Connect request (a formula's source with its test bars).
ENV NODE_ENV=production HOST=0.0.0.0 PORT=3000 SHUTDOWN_TIMEOUT=8 BODY_SIZE_LIMIT=4M
COPY --from=builder /runtime/node_modules ./node_modules
COPY --from=builder /runtime/package.json ./package.json
COPY --from=builder /workspace/services/xstockstrat-ui/build ./build
USER node
EXPOSE 3000
CMD ["node", "build"]
