FROM debian:trixie-slim AS unpack
RUN apt-get update -qq && apt-get install -y --no-install-recommends ca-certificates curl ostree >/dev/null
WORKDIR /work
RUN curl -fsSL --retry 3 -o orca.flatpak https://github.com/Snapmaker/OrcaSlicer/releases/download/v2.4.2/Snapmaker_Orca-Linux-flatpak_V2.4.2_x86_64.flatpak \
    && echo '295e05ff9b25e97e325d58b2eb47a76e97710897f0ce9a79cb9167dad823f44e  orca.flatpak' | sha256sum -c - \
    && ostree --repo=repo init --mode=bare-user \
    && ostree --repo=repo static-delta apply-offline orca.flatpak \
    && commit=$(find repo/objects -name '*.commit' | sed -E 's:repo/objects/(..)/(.+)\.commit$:\1\2:') \
    && ostree --repo=repo checkout -U "$commit" unpacked

FROM debian:trixie-slim
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    python3 libwebkit2gtk-4.1-0 libcurl4t64 libsecret-1-0 libopengl0 libgl1 libegl1 \
    libwayland-server0 fonts-dejavu-core >/dev/null && rm -rf /var/lib/apt/lists/*
COPY --from=unpack /work/unpacked/files/ /app/
ENV LD_LIBRARY_PATH=/app/lib LANG=C.UTF-8 LC_NUMERIC=C HOME=/tmp
USER 10001:10001
WORKDIR /tmp
RUN /app/bin/snapmaker-orca --help >/dev/null
COPY server.py /opt/server.py
CMD ["python3", "-u", "/opt/server.py"]
