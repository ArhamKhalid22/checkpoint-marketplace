FROM node:24-alpine AS frontend
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.25-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /checkpoint ./cmd/checkpoint

FROM alpine:3.23
RUN adduser -D -H -u 10001 checkpoint && mkdir -p /data && chown checkpoint:checkpoint /data
COPY --from=backend /checkpoint /usr/local/bin/checkpoint
COPY --from=frontend /src/dist /app/public
USER checkpoint
ENV HOST=0.0.0.0 PORT=8080 DB_PATH=/data/checkpoint.db WEB_ROOT=/app/public
EXPOSE 8080
CMD ["/usr/local/bin/checkpoint"]
