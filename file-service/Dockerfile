# Stage 1: build the program with the full Go toolchain
FROM golang:1.27.5-alpine AS build
WORKDIR /src

# the modules first, so Docker can reuse this layer when only the code changes
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /file-service .

# Stage 2: only the finished program
FROM alpine:3
COPY --from=build /file-service /file-service
USER nobody
ENTRYPOINT ["/file-service"]
