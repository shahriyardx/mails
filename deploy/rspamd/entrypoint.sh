#!/bin/sh
# Starts Rspamd with the settings in local.d. Everything that differs per
# server comes from the environment:
#   RSPAMD_PASSWORD        required; Mails sends it to learn (RSPAMD_PASSWORD there too)
#   RSPAMD_REDIS           Redis host:port for Bayes (default rspamd-redis:6379)
#   RSPAMD_REDIS_PASSWORD  only if that Redis wants one
set -eu
if [ -z "${RSPAMD_PASSWORD:-}" ]; then
  echo "set RSPAMD_PASSWORD (an empty controller password would let anyone teach the filter)" >&2
  exit 1
fi
set -- /usr/bin/rspamd -f \
  --var=CONTROLLER_PASSWORD="$RSPAMD_PASSWORD" \
  --var=REDIS_SERVERS="${RSPAMD_REDIS:-rspamd-redis:6379}" \
  --var=REDIS_PASSWORD="${RSPAMD_REDIS_PASSWORD:-}"
exec "$@"
