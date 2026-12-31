# Bogam = ogame.mod (ogamed) v13-fix.4, repris en l'état.
# En cas de quota, REGISTRE_BASE peut aussi valoir public.ecr.aws/docker ou docker.io.
ARG REGISTRE_BASE=mirror.gcr.io

# Étape 1 : compilation du service ogamed.
FROM ${REGISTRE_BASE}/library/golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/ogamed ./cmd/ogamed \
    && CGO_ENABLED=0 go build -o /out/ogamed-tbot ./cmd/ogamed-tbot

# Étape 2 : image légère avec seulement le programme, les certificats, Chromium et les pilotes de dessin Mesa (carte Intel).
FROM ${REGISTRE_BASE}/library/debian:bookworm-slim
LABEL org.opencontainers.image.source="https://github.com/Kamegrazi56/Bogam"
LABEL grazi.icon="/logo.png"
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates chromium fonts-liberation \
        libegl1 libegl-mesa0 libgl1-mesa-dri mesa-vulkan-drivers libvulkan1 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/ogamed /out/ogamed-tbot /usr/local/bin/
COPY bogam.png /usr/local/share/bogam/bogam.png

# Aucun identifiant ici : ils sont donnés par l'environnement (voir docker-compose.yml).
# Port 1020, comme l'ancien Bogam : la stack Portainer existante (1020:1020) reste valable.
# Connexion automatique coupée par défaut : sans identifiants, le programme
# s'arrête et le conteneur redémarre en boucle. À passer à true avec les identifiants.
ENV OGAMED_HOST=0.0.0.0 \
    OGAMED_PORT=1020 \
    OGAMED_AUTO_LOGIN=false \
    CORS_ENABLED=true
# Le compte saisi dans la page /compte est enregistré dans /data (volume à conserver).
ENV BOGAM_DATA_DIR=/data
# Navigateur de l'onglet Écran (page /ecran) : ouvert seulement à la demande ; son profil est dans /data/navigateur.
ENV BOGAM_CHROMIUM=chromium
# Carte graphique du navigateur : auto = NVIDIA, puis Intel en secours, puis processeur (voir docker-compose.yml).
# « graphics » est nécessaire pour dessiner (EGL/Vulkan), pas seulement calculer ; le kit NVIDIA ajoute ses bibliothèques au lancement.
ENV BOGAM_GPU=auto \
    NVIDIA_DRIVER_CAPABILITIES=all
RUN mkdir -p /data && chmod 700 /data
VOLUME /data
EXPOSE 1020
# Variante standard par défaut. La variante TBot reste dans l'image : commande "ogamed-tbot".
CMD ["ogamed"]
