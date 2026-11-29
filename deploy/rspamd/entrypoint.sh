#!/bin/sh
# Starts Rspamd with the settings in local.d. Everything that differs per
# server comes from the environment:
#   RSPAMD_PASSWORD        required; Mails sends it to learn (RSPAMD_PASSWORD there too)
#   RSPAMD_REDIS           Redis as host:port or redis://user:pass@host:port (default rspamd-redis:6379)
#   RSPAMD_REDIS_PASSWORD  only if that Redis wants one
set -eu
if [ -z "${RSPAMD_PASSWORD:-}" ]; then
  echo "set RSPAMD_PASSWORD (an empty controller password would let anyone teach the filter)" >&2
  exit 1
fi
# Rspamd reads the Redis address once, at start. If the name does not
# resolve then, learning stays broken until a restart, and every learn
# answers a misleading 404 "already learned". So wait for it, and if it never
# appears, stop with a clear message and let the platform restart us.
redis="${RSPAMD_REDIS:-rspamd-redis:6379}"
redis_password="${RSPAMD_REDIS_PASSWORD:-}"
# Platforms often hand out a URL (redis://user:password@host:port/0);
# Rspamd wants host:port and the password apart.
case "$redis" in
  redis://*)
    rest="${redis#redis://}"
    rest="${rest%%/*}"
    case "$rest" in
      *@*)
        creds="${rest%@*}"
        rest="${rest##*@}"
        [ -n "$redis_password" ] || redis_password="${creds#*:}"
        ;;
    esac
    redis="$rest"
    ;;
esac
case "$redis" in *:*) ;; *) redis="$redis:6379" ;; esac
host="${redis%:*}"
tries=0
until getent hosts "$host" >/dev/null 2>&1; do
  tries=$((tries + 1))
  if [ "$tries" -ge 30 ]; then
    echo "cannot find Redis at $redis: set RSPAMD_REDIS to its private host:port, and deploy Redis first" >&2
    exit 1
  fi
  sleep 2
done
# The private resolver for blocklists, started first. A check that it came
# up: if it cannot start, stop here rather than run Rspamd with no DNS.
/usr/sbin/unbound-checkconf /etc/rspamd/unbound.conf >/dev/null || exit 1
/usr/sbin/unbound -d -c /etc/rspamd/unbound.conf &
unbound_pid=$!
sleep 2
if ! kill -0 "$unbound_pid" 2>/dev/null; then
  echo "unbound (the DNS resolver for blocklists) did not start" >&2
  exit 1
fi

set -- /usr/bin/rspamd -f \
  --var=CONTROLLER_PASSWORD="$RSPAMD_PASSWORD" \
  --var=REDIS_SERVERS="$redis" \
  --var=REDIS_PASSWORD="$redis_password"
exec "$@"
