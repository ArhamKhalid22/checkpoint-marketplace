FROM node:24-alpine AS frontend
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /checkpoint ./cmd/checkpoint

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 checkpoint
COPY --from=backend /checkpoint /usr/local/bin/checkpoint
COPY --from=frontend /src/dist /app/public
USER checkpoint
ENV HOST=0.0.0.0 PORT=8080 WEB_ROOT=/app/public
EXPOSE 8080
CMD ["/usr/local/bin/checkpoint"]
