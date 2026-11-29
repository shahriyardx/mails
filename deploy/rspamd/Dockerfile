# Rspamd with Mails' settings built in, so a platform that only runs images
# (no mounted config folder) needs nothing but env vars. See entrypoint.sh.
FROM rspamd/rspamd:3.14
COPY local.d /etc/rspamd/local.d
COPY entrypoint.sh /usr/local/bin/mails-rspamd
ENTRYPOINT ["/bin/sh", "/usr/local/bin/mails-rspamd"]
