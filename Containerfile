FROM docker.io/library/node:24-alpine AS web
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ web/
RUN npm run build

FROM docker.io/library/golang:1.27.5-alpine AS backend
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY *.go index.html ./
COPY internal/lab/ internal/lab/
COPY --from=web /src/web/kiki.js /src/web/kiki.css /src/web/favicon.ico ./web/
RUN go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o /kiki . && /kiki -version

FROM docker.io/library/alpine:3.23
RUN apk add --no-cache ca-certificates git openssh-client curl cmd:taskset \
 && addgroup -g 10001 kiki && adduser -D -u 10001 -G kiki kiki \
 && mkdir -p /admin/.kiki-private /projects
COPY --from=backend /kiki /usr/local/bin/kiki
ENV HOME=/home/kiki KIKI_CONTAINER_ORIGIN=http://127.0.0.1:8190
WORKDIR /projects
USER 10001:10001
EXPOSE 8190
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD curl --noproxy '*' -fsS -H "Host: ${KIKI_CONTAINER_ORIGIN#*://}" http://127.0.0.1:8190/ >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/kiki"]
CMD ["-shared","/admin/team.accounts.json","-port","8190"]
