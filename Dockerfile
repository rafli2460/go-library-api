# Tahap 1: compile aplikasi di image yang berisi Go.
FROM golang:1.27 AS build
WORKDIR /src

# Download dependency dulu. Langkah ini di-cache selama go.mod dan go.sum tidak berubah,
# jadi build berikutnya jauh lebih cepat.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api

# Tahap 2: image akhir hanya berisi binary. Tanpa Go, tanpa shell, dan berjalan sebagai user non-root.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
