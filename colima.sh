#!/bin/sh
set -eu

g_bridge_pid=
g_bridge_port=
fn_cleanup_bridge() {
   if test -n "$g_bridge_pid"; then
      kill -INT "$g_bridge_pid" 2> /dev/null || :
      wait "$g_bridge_pid" 2> /dev/null || :
   fi
   if test -n "$g_bridge_port"; then
      colima ssh -- sudo nft delete element inet "$KPLR_FIREWALL_TABLE" git_ports \
         "{ $g_bridge_port }" > /dev/null 2>&1 || :
   fi
   rm -f "$KPLR_RUNTIME_DIR/port" "$KPLR_GIT_BRIDGE_CONTEXT/go.mod" \
      "$KPLR_GIT_BRIDGE_CONTEXT/main.go" "$KPLR_GIT_BRIDGE_CONTEXT/gitbridge/main.go" \
      "$KPLR_GIT_BRIDGE_CONTEXT/gitbridge/main_test.go"
   rmdir "$KPLR_GIT_BRIDGE_CONTEXT/gitbridge" "$KPLR_GIT_BRIDGE_CONTEXT" "$KPLR_RUNTIME_DIR"
}
trap fn_cleanup_bridge EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

KPLR_CODEX_AUTH="${CODEX_HOME:-$HOME/.codex}/auth.json"
if ! test -r "$KPLR_CODEX_AUTH"; then
   printf '%s\n' "Codex credentials are unavailable at $KPLR_CODEX_AUTH" >&2
   exit 1
fi

g_codex_version=$(codex --version)
KPLR_CODEX_VERSION=${g_codex_version#codex-cli }
KPLR_SANDBOX_UID=$(id -u)
KPLR_SANDBOX_GID=$(id -g)
export KPLR_CODEX_AUTH KPLR_CODEX_VERSION KPLR_SANDBOX_UID KPLR_SANDBOX_GID

if test "${1:-}" = --build; then
   shift
   printf '%s\n' 'kplr: building sandbox image' >&2
   docker --context colima compose build sandbox
fi

unset BU_CDP_WS
g_browser_rule=
g_endpoint_file="$HOME/Library/Application Support/Google/Chrome/DevToolsActivePort"
if test -r "$g_endpoint_file"; then
   g_port=$(sed -n '1p' "$g_endpoint_file")
   g_path=$(sed -n '2p' "$g_endpoint_file")
   case "$g_port" in
      '' | *[!0-9]*)
         printf '%s\n' 'Chrome did not publish a valid debugging port.' >&2
         exit 1
         ;;
   esac
   case "$g_path" in
      /devtools/browser/?*) ;;
      *)
         printf '%s\n' 'Chrome did not publish a browser WebSocket path.' >&2
         exit 1
         ;;
   esac
   if nc -z -G 1 127.0.0.1 "$g_port" || nc -z -G 1 ::1 "$g_port"; then
      g_chrome_host=${BROWSER_USE_CHROME_HOST:-192.168.5.2}
      case "$g_chrome_host" in
         '' | *[!0-9.]*)
            printf '%s\n' 'BROWSER_USE_CHROME_HOST must be an IPv4 address.' >&2
            exit 1
            ;;
      esac
      BU_CDP_WS="ws://$g_chrome_host:$g_port$g_path"
      g_browser_rule="ip daddr $g_chrome_host tcp dport $g_port accept"
      export BU_CDP_WS
   fi
fi

KPLR_GIT_BRIDGE_TOKEN=$(openssl rand -hex 32)
export KPLR_GIT_BRIDGE_TOKEN
(
   cd "$KPLR_RUNTIME_DIR"
   exec "$KPLR_BINARY" bridge-serve
) > "$KPLR_RUNTIME_DIR/port" &
g_bridge_pid=$!
g_start_attempt=0
while ! test -s "$KPLR_RUNTIME_DIR/port"; do
   if ! kill -0 "$g_bridge_pid" 2> /dev/null || test "$g_start_attempt" -ge 10; then
      printf '%s\n' 'The Mac Git bridge did not start.' >&2
      exit 1
   fi
   g_start_attempt=$((g_start_attempt + 1))
   sleep 1
done
IFS= read -r g_bridge_port < "$KPLR_RUNTIME_DIR/port"
KPLR_GIT_BRIDGE="192.168.5.2:$g_bridge_port"
export KPLR_GIT_BRIDGE

printf '%s\n' 'kplr: applying Colima firewall and Git bridge' >&2
if test -n "$g_browser_rule"; then
   printf '%s\n' 'kplr: Chrome debugging detected; allowing the Chrome port' >&2
fi
colima ssh -- sudo nft -f - << EOF
add table inet ${KPLR_FIREWALL_TABLE}
add set inet ${KPLR_FIREWALL_TABLE} git_ports { type inet_service; }
add chain inet ${KPLR_FIREWALL_TABLE} vm_input
add chain inet ${KPLR_FIREWALL_TABLE} forwarded
add chain inet ${KPLR_FIREWALL_TABLE} egress
flush chain inet ${KPLR_FIREWALL_TABLE} vm_input
flush chain inet ${KPLR_FIREWALL_TABLE} forwarded
flush chain inet ${KPLR_FIREWALL_TABLE} egress
table inet ${KPLR_FIREWALL_TABLE} {
   set blocked_ipv4 {
      type ipv4_addr
      flags interval
      elements = { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8,
         169.254.0.0/16, 172.16.0.0/12, 192.168.0.0/16, 198.18.0.0/15,
         224.0.0.0/4, 240.0.0.0/4 }
   }
   chain vm_input {
      type filter hook input priority -5; policy accept;
      iifname "${KPLR_BRIDGE_INTERFACE}" counter drop
   }
   chain forwarded {
      type filter hook forward priority -5; policy accept;
      iifname "${KPLR_BRIDGE_INTERFACE}" jump egress
      oifname "${KPLR_BRIDGE_INTERFACE}" ct state established,related accept
      oifname "${KPLR_BRIDGE_INTERFACE}" counter drop
   }
   chain egress {
      oifname != "eth0" counter drop
      meta nfproto ipv6 counter drop
      $g_browser_rule
      ip daddr 192.168.5.2 tcp dport @git_ports accept
      ip daddr @blocked_ipv4 counter drop
   }
}
add element inet ${KPLR_FIREWALL_TABLE} git_ports { $g_bridge_port }
EOF

printf '%s\n' 'kplr: starting Docker sandbox' >&2
docker --context colima compose run --rm sandbox "$@"
