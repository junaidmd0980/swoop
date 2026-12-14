FROM golang:1.27.2-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/swoop ./cmd/swoop

FROM alpine:3.20
COPY --from=build /out/swoop /usr/local/bin/swoop
RUN mkdir -p /data/send /data/received
WORKDIR /data
CMD ["sleep", "infinity"]
