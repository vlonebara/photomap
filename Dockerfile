# building the Go server
FROM golang:1.27.4-alpine AS backend-build

WORKDIR /build/server

COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/photomap ./cmd

# preparing an empty database from the application schema
RUN apk add --no-cache sqlite
RUN sqlite3 /out/photomap.db < db/schema/001_init.sql

# running the API with persistent database and media
FROM alpine:3.24 AS backend

RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app \
    && mkdir -p /app/data/media \
    && chmod 700 /app/data/media \
    && chown -R app:app /app/data

COPY --from=backend-build /out/photomap /usr/local/bin/photomap
COPY --from=backend-build --chown=app:app /out/photomap.db /app/data/photomap.db
COPY --chmod=755 docker/backend-entrypoint.sh /usr/local/bin/backend-entrypoint

WORKDIR /app/data
USER app

EXPOSE 8080
VOLUME ["/app/data"]

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/health || exit 1

ENTRYPOINT ["backend-entrypoint"]
CMD ["photomap"]

# installing and building the frontend independently of local node_modules
FROM node:26.13.1-alpine AS frontend-build

WORKDIR /build/web

COPY web/package.json web/package-lock.json ./
RUN npm install --global npm@12.2.3 && npm ci

COPY web/ ./
RUN npm run build

# serving the frontend and forwarding API requests to Go
FROM nginx:1.30.7-alpine AS frontend

# installing current security fixes for runtime libraries
RUN apk upgrade --no-cache

COPY docker/nginx.conf /etc/nginx/nginx.conf
COPY --from=frontend-build /build/web/dist/ /usr/share/nginx/html/

USER nginx
EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/health || exit 1

ENTRYPOINT ["nginx"]
CMD ["-g", "daemon off;"]
