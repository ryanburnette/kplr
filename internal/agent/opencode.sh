#!/bin/sh
set -eu

g_config_dir=${XDG_CONFIG_HOME:-$HOME/.config}/opencode
g_settings=$g_config_dir/cli.json
if ! test -e "$g_settings"; then
   mkdir -p "$g_config_dir"
   g_seed=$(mktemp "$g_config_dir/.cli.XXXXXXXX")
   trap 'rm -f "$g_seed"' EXIT
   g_preferences=${KPLR_OPENCODE_PREFERENCES-}
   if test -z "$g_preferences"; then
      g_preferences='{}'
   fi
   printf '%s\n' "$g_preferences" > "$g_seed"
   if ! ln "$g_seed" "$g_settings" && ! test -f "$g_settings"; then
      exit 1
   fi
   rm -f "$g_seed"
   trap - EXIT
fi

if test "${KPLR_OPENCODE_STANDALONE:-false}" = true; then
   set -- --standalone "$@"
fi
exec "${KPLR_OPENCODE_EXECUTABLE:-/usr/local/bin/opencode-cli}" "$@"
