#!/bin/sh
# A private, transient cluster for fictional data only. No Postgres TCP listener.
set -eu
umask 077
work="$(mktemp -d /tmp/checkpoint-demo.XXXXXXXX)"
export PGDATA="$work/db" PGHOST="$work" PGUSER=postgres
unset PGDATABASE PGSERVICE PGPASSWORD PGPORT
(
unset GOOGLE_CLIENT_ID GOOGLE_CLIENT_SECRET STRIPE_TEST_KEY STRIPE_WEBHOOK_SECRET
initdb --no-sync --auth-local=trust --auth-host=reject --encoding=UTF8 --locale=C -U postgres -D "$PGDATA" >/dev/null
cat >> "$PGDATA/postgresql.conf" <<EOF
listen_addresses = ''
unix_socket_directories = '$work'
unix_socket_permissions = 0700
shared_buffers = '16MB'
work_mem = '1MB'
maintenance_work_mem = '8MB'
max_connections = 18
max_parallel_workers_per_gather = 0
jit = off
log_statement = 'none'
log_min_error_statement = 'panic'
log_parameter_max_length_on_error = 0
EOF
pg_ctl -D "$PGDATA" -s -w -t 25 start
createuser --no-createdb --no-superuser --no-createrole checkpoint
createdb --owner=checkpoint checkpoint_demo
)
# A configuration error cannot redirect a buyer into a simulated login or payment.
if [ -n "${GOOGLE_CLIENT_ID:-}${GOOGLE_CLIENT_SECRET:-}${STRIPE_TEST_KEY:-}${STRIPE_WEBHOOK_SECRET:-}" ]; then
  exec /app/providers "$work"
fi
exec /app/showcase "$work"
