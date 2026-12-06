# Stage 1: Build browser extension + Vue 3 frontend (runs natively on $BUILDPLATFORM for fast multi-arch CI)
FROM --platform=$BUILDPLATFORM node:22-alpine AS web_builder

WORKDIR /web

RUN apk add --no-cache zip

# 1. Build & pack Jasmine / Jeff-Board browser extension into /web/public/jeff-board-extension.zip
COPY ./public ./public
COPY ./browser-extension ./browser-extension
RUN cd /web/browser-extension \
    && npx --yes pnpm@12 install --frozen-lockfile \
    && npx --yes pnpm@12 type-check \
    && npx --yes pnpm@12 test \
    && npx --yes pnpm@12 pack:zip

# 2. Build main Vue 3 frontend bundle into /web/dist
COPY ./package.json ./.npmrc ./.env ./
RUN npx --yes pnpm@9.15.9 install --no-frozen-lockfile

COPY ./index.html ./vite.config.ts ./tsconfig.json ./tailwind.config.js ./postcss.config.js ./
COPY ./config ./config
COPY ./src ./src

RUN npx --yes pnpm@9.15.9 run type-check \
    && npx --yes pnpm@9.15.9 run build-only


# Stage 2: Cross-compile pure-Go static binary (CGO_ENABLED=0, embeds freshly built /web/dist)
FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS server_builder

ARG TARGETOS=linux
ARG TARGETARCH
ARG BUILDCOMMIT=

WORKDIR /build

COPY ./go.mod ./go.sum ./
RUN go mod download

COPY ./main.go ./
COPY ./api ./api
COPY ./assets ./assets
COPY ./conf ./conf
COPY ./global ./global
COPY ./initialize ./initialize
COPY ./lang ./lang
COPY ./lib ./lib
COPY ./models ./models
COPY ./router ./router
COPY ./structs ./structs
COPY --from=web_builder /web/dist ./dist

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -o jeff-board \
       -ldflags="-s -w -X sun-panel/global.RUNCODE=release -X sun-panel/global.ISDOCKER=docker -X sun-panel/global.BUILDCOMMIT=${BUILDCOMMIT}" \
       ./main.go


# Stage 3: Minimal Alpine runtime image
FROM alpine:3.21

WORKDIR /app

COPY --from=web_builder /web/dist /app/web
COPY --from=server_builder /build/jeff-board /app/jeff-board
COPY ./seed /app/seed
COPY ./docker/entrypoint.sh /entrypoint.sh

EXPOSE 3005

RUN apk add --no-cache bash ca-certificates su-exec tzdata \
    && sed -i 's/\r$//' /entrypoint.sh \
    && chmod +x /app/jeff-board /entrypoint.sh \
    && test -f /app/jeff-board \
    && /app/jeff-board -config \
    && mkdir -p /app/defaults \
    && rm -rf /app/defaults/conf \
    && mv /app/conf /app/defaults/conf

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD wget --spider -q "http://127.0.0.1:${JEFFBOARD_PORT:-${ANGE_PORT:-3005}}/" || exit 1

ENTRYPOINT ["/entrypoint.sh"]
CMD ["/app/jeff-board"]
