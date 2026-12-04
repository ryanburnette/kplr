#!/bin/sh
set -eu

g_attempt=0
while ! test -f /run/kplr/ready; do
   g_attempt=$((g_attempt + 1))
   test "$g_attempt" -lt 30
   sleep 1
done

nft -f /run/kplr/firewall.nft

g_uid=$1
g_gid=$2
shift 2
exec setpriv --reuid "$g_uid" --regid "$g_gid" --clear-groups \
   --bounding-set=-all --inh-caps=-all --ambient-caps=-all --no-new-privs -- "$@"
