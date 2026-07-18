# Frontend build
FROM node:alpine AS webbuild
WORKDIR /src/web/app
COPY web/app/package.json web/app/package-lock.json ./
RUN npm ci
COPY web/app/ ./
RUN npm run build

# Backend build (pure Go, no CGO — modernc.org/sqlite)
FROM golang:alpine AS gobuild
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=webbuild /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /decentd ./cmd/decentd

# Runtime: static binary + certs. Runs as any UID (--user at deploy
# time); the only writable path needed is the /data volume.
FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata
COPY --from=gobuild /decentd /usr/local/bin/decentd
ENV DECENT_DB=/data/decent.db \
    DECENT_ADDR=:8080
VOLUME /data
EXPOSE 8080
USER 65534:65534
ENTRYPOINT ["decentd"]
