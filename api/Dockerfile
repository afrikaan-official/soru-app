# ---- derleme ----
FROM golang:1.27-alpine AS build
WORKDIR /src
# Bagimliliklar ayri katmanda: kaynak degisince yeniden indirilmez.
# Kok sertifikalari acikca kur; imaj icerigine bel baglamayalim.
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# CGO kapali + statik binary: son imajda libc bile gerekmiyor.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

# ---- calisma ----
# scratch: imajda kabuk yok, paket yonetici yok, arac yok.
FROM scratch
# TLS kok sertifikalari (Apple/Google JWKS ve Anthropic API cagrilari icin).
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /api /api
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/api"]
