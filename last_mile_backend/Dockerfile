FROM golang:1.24-alpine AS build

WORKDIR /app

RUN apk add --no-cache git ca-certificates && update-ca-certificates

# Go 1.26 directive compatibility (downloads toolchain if needed)
ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/server ./main.go

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=build /out/server /app/server

EXPOSE 8080

USER nonroot:nonroot
ENTRYPOINT ["/app/server"]

