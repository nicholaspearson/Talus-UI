# --- frontend build ---
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-fund --no-audit
COPY web/ ./
RUN npm run build

# --- backend build ---
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /talos-ui ./cmd/talos-ui

# --- runtime ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /talos-ui /talos-ui
ENV TALOS_UI_LISTEN=:8080 TALOS_UI_DATA_DIR=/data
VOLUME /data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/talos-ui"]
