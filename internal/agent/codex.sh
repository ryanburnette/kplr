#!/bin/sh
set -eu

case "${KPLR_CODEX_SANDBOX_MODE:-read-only}" in
   read-only | workspace-write | danger-full-access)
      g_sandbox_mode=${KPLR_CODEX_SANDBOX_MODE:-read-only}
      ;;
   *)
      printf '%s\n' 'kplr: invalid Codex sandbox mode' >&2
      exit 1
      ;;
esac

if test "${KPLR_CODEX_DISABLE_DAEMON:-false}" = true; then
   set -- --no-daemon "$@"
fi

case "${KPLR_CODEX_INFERENCE:-bridge}" in
   bridge)
      set -- \
         -c 'cli_auth_credentials_store="ephemeral"' \
         -c 'model_provider="kplr"' \
         -c "model=\"${KPLR_INFERENCE_MODEL:?Start Codex with kplr run}\"" \
         -c 'model_providers.kplr.name=".kplr inference bridge"' \
         -c "model_providers.kplr.base_url=\"${KPLR_INFERENCE_URL:?Start Codex with kplr run}\"" \
         -c 'model_providers.kplr.env_key="KPLR_INFERENCE_TOKEN"' "$@"
      ;;
   native) ;;
   *)
      printf '%s\n' 'kplr: invalid Codex inference mode' >&2
      exit 1
      ;;
esac

exec "${KPLR_CODEX_EXECUTABLE:-/usr/local/bin/codex-cli}" \
   -c "sandbox_mode=\"$g_sandbox_mode\"" "$@"
