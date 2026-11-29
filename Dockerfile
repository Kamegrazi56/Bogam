# Bogam = ogame.mod (ogamed) v13-fix.4, repris en l'état.
# Étape 1 : compilation du service ogamed.
FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/ogamed ./cmd/ogamed \
    && CGO_ENABLED=0 go build -o /out/ogamed-tbot ./cmd/ogamed-tbot

# Étape 2 : image légère avec seulement le programme et les certificats.
FROM debian:bookworm-slim
LABEL org.opencontainers.image.source="https://github.com/Kamegrazi56/Bogam"
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/ogamed /out/ogamed-tbot /usr/local/bin/

# Aucun identifiant ici : ils sont donnés par l'environnement (voir docker-compose.yml).
ENV OGAMED_HOST=0.0.0.0 \
    OGAMED_PORT=8080 \
    CORS_ENABLED=true
EXPOSE 8080
# Variante TBot par défaut (compatible avec le projet TBot). Pour la variante standard : commande "ogamed".
CMD ["ogamed-tbot"]
