FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/agent ./...

FROM alpine:3.20
RUN adduser -D -u 1000 agent
COPY --from=build /out/agent /usr/local/bin/agent
USER agent
ENTRYPOINT ["/usr/local/bin/agent"]
