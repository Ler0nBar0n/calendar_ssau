# --- сборка ---
FROM golang:1.23-bookworm AS build
WORKDIR /src
COPY . .
# go.sum не хранится в архиве: tidy скачает зависимости и создаст его
RUN go mod tidy && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/docgen ./cmd/docgen

# --- запуск: LibreOffice нужен для конвертации docx -> pdf, шрифты — для кириллицы ---
FROM debian:bookworm-slim
RUN apt-get update && \
    apt-get install -y --no-install-recommends libreoffice-writer fonts-dejavu fonts-liberation ca-certificates && \
    rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/server /out/docgen /app/
COPY templates /app/templates
ENV PORT=8000 STORAGE_DIR=/data/storage TEMPLATES_DIR=/app/templates
RUN useradd --system --uid 10001 app && mkdir -p /data/storage && chown -R app /data /app
USER app
EXPOSE 8000
# Миграции и начальные данные применяются самим сервером при старте.
CMD ["/app/server"]
