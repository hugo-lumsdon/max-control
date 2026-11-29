FROM node:22-alpine AS frontend
WORKDIR /app/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27.4-alpine AS backend
WORKDIR /app
COPY go.mod ./
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/embed.go
COPY --from=frontend /app/web/dist web/dist
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o /max-control ./cmd/server
RUN mkdir /data && chown 65532:65532 /data

# The binary embeds the GUI and timezone database; no runtime packages needed.
FROM scratch
COPY --from=backend /max-control /max-control
COPY --from=backend --chown=65532:65532 /data /data
USER 65532:65532
ENV MAX_LISTEN=0.0.0.0:8080 MAX_DATA=/data
EXPOSE 8080
ENTRYPOINT ["/max-control"]
