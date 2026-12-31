# The public demo (docs/DEMO.md): Farm Manager and its shop with a made-up farm. It holds no real data and needs no keys.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /farm-manager ./cmd/farm-manager

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /farm-manager /farm-manager
ENV FARM_DEMO=1 GOMEMLIMIT=400MiB PORT=10000
EXPOSE 10000
ENTRYPOINT ["/farm-manager"]
