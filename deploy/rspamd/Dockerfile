# Rspamd with Mails' settings built in, so a platform that only runs images
# (no mounted config folder) needs nothing but env vars. See entrypoint.sh.
FROM rspamd/rspamd:3.14
# Links the ghcr package to the repo (shown on the repo page, same access).
LABEL org.opencontainers.image.source="https://github.com/shahriyardx/mails" \
      org.opencontainers.image.description="Rspamd with Mails' settings, for spam filtering"
# Unbound: a private resolver for DNS blocklists (see unbound.conf).
USER root
RUN apt-get update \
 && apt-get install -y --no-install-recommends unbound \
 && rm -rf /var/lib/apt/lists/*
USER 11333:11333
COPY unbound.conf /etc/rspamd/unbound.conf
COPY local.d /etc/rspamd/local.d
COPY entrypoint.sh /usr/local/bin/mails-rspamd
ENTRYPOINT ["/bin/sh", "/usr/local/bin/mails-rspamd"]
