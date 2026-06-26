FROM golang:1.26-alpine AS build
RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /openproject-mcp .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /openproject-mcp /openproject-mcp
ENV OPENPROJECT_MCP_CONFIG=/data/config.json
EXPOSE 8080
ENTRYPOINT ["/openproject-mcp"]
