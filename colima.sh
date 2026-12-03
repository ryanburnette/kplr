#!/bin/sh
set -eu

g_bridge_pid=
g_bridge_port=
g_chat_pid=
g_chat_port=
g_inference_pid=
g_inference_port=
g_basecamp_pid=
g_basecamp_port=
fn_cleanup_bridge() {
   if test -n "$g_chat_pid"; then
      kill -TERM "$g_chat_pid" 2> /dev/null || :
      wait "$g_chat_pid" 2> /dev/null || :
   fi
   if test -n "$g_chat_port"; then
      colima ssh -- sudo nft delete element inet "$KPLR_FIREWALL_TABLE" inference_ports \
         "{ $g_chat_port }" > /dev/null 2>&1 || :
   fi
   if test -n "$g_basecamp_pid"; then
      kill -TERM "$g_basecamp_pid" 2> /dev/null || :
      wait "$g_basecamp_pid" 2> /dev/null || :
   fi
   if test -n "$g_basecamp_port"; then
      colima ssh -- sudo nft delete element inet "$KPLR_FIREWALL_TABLE" basecamp_ports \
         "{ $g_basecamp_port }" > /dev/null 2>&1 || :
   fi
   if test -n "$g_inference_pid"; then
      kill -TERM "$g_inference_pid" 2> /dev/null || :
      wait "$g_inference_pid" 2> /dev/null || :
   fi
   if test -n "$g_inference_port"; then
      colima ssh -- sudo nft delete element inet "$KPLR_FIREWALL_TABLE" inference_ports \
         "{ $g_inference_port }" > /dev/null 2>&1 || :
   fi
   if test -n "$g_bridge_pid"; then
      kill -INT "$g_bridge_pid" 2> /dev/null || :
      wait "$g_bridge_pid" 2> /dev/null || :
   fi
   if test -n "$g_bridge_port"; then
      colima ssh -- sudo nft delete element inet "$KPLR_FIREWALL_TABLE" git_ports \
         "{ $g_bridge_port }" > /dev/null 2>&1 || :
   fi
   rm -f "$KPLR_RUNTIME_DIR/skills.compose.json" "$KPLR_RUNTIME_DIR/chat-port" "$KPLR_RUNTIME_DIR/basecamp-port" "$KPLR_RUNTIME_DIR/port" \
      "$KPLR_RUNTIME_DIR/inference-port" "$KPLR_GIT_BRIDGE_CONTEXT/go.mod" "$KPLR_GIT_BRIDGE_CONTEXT/main.go" \
      "$KPLR_GIT_BRIDGE_CONTEXT"/bridge/git/*.go "$KPLR_GIT_BRIDGE_CONTEXT"/bridge/basecamp/client/*.go
   rmdir "$KPLR_GIT_BRIDGE_CONTEXT/bridge/git" "$KPLR_GIT_BRIDGE_CONTEXT/bridge/basecamp/client" \
      "$KPLR_GIT_BRIDGE_CONTEXT/bridge/basecamp" "$KPLR_GIT_BRIDGE_CONTEXT/bridge" \
      "$KPLR_GIT_BRIDGE_CONTEXT" "$KPLR_RUNTIME_DIR"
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

if test -n "$KPLR_SKILL_COMPOSE_FILES"; then
   COMPOSE_FILE=$KPLR_SKILL_COMPOSE_FILES
   COMPOSE_PATH_SEPARATOR='|'
   export COMPOSE_FILE COMPOSE_PATH_SEPARATOR
fi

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

unset KPLR_INFERENCE_URL KPLR_INFERENCE_TOKEN
g_inference_element=
if test -n "$KPLR_INFERENCE_MODEL"; then
   g_codex_home=${CODEX_HOME:-$HOME/.codex}
   for g_policy in "$g_codex_home/cloud-requirements-cache.json" \
      "/Library/Application Support/OpenAI/Codex/requirements.toml" /etc/codex/requirements.toml; do
      if test -s "$g_policy"; then
         printf '%s\n' 'kplr: inference bridge is unavailable with managed Codex requirements' >&2
         exit 1
      fi
   done
   KPLR_INFERENCE_TOKEN=$(openssl rand -hex 32)
   export KPLR_INFERENCE_MODEL KPLR_INFERENCE_TOKEN
   "$KPLR_BINARY" inference-serve > "$KPLR_RUNTIME_DIR/inference-port" &
   g_inference_pid=$!
   g_start_attempt=0
   while ! test -s "$KPLR_RUNTIME_DIR/inference-port"; do
      if ! kill -0 "$g_inference_pid" 2> /dev/null || test "$g_start_attempt" -ge 10; then
         printf '%s\n' 'The Mac inference bridge did not start.' >&2
         exit 1
      fi
      g_start_attempt=$((g_start_attempt + 1))
      sleep 1
   done
   IFS= read -r g_inference_port < "$KPLR_RUNTIME_DIR/inference-port"
   KPLR_INFERENCE_URL="http://192.168.5.2:$g_inference_port/v1"
   export KPLR_INFERENCE_URL
   g_inference_element="add element inet $KPLR_FIREWALL_TABLE inference_ports { $g_inference_port }"
   printf '%s\n' "kplr: Codex inference bridge active for $KPLR_INFERENCE_MODEL" >&2
fi

unset KPLR_CHAT_URL KPLR_CHAT_TOKEN
g_chat_element=
if test -n "$KPLR_CHAT_ROUTE"; then
   KPLR_CHAT_TOKEN=$(openssl rand -hex 32)
   export KPLR_CHAT_TOKEN
   "$KPLR_BINARY" chat-inference-serve > "$KPLR_RUNTIME_DIR/chat-port" &
   g_chat_pid=$!
   g_start_attempt=0
   while ! test -s "$KPLR_RUNTIME_DIR/chat-port"; do
      if ! kill -0 "$g_chat_pid" 2> /dev/null || test "$g_start_attempt" -ge 10; then
         printf '%s\n' 'kplr: the OpenAI-compatible chat bridge did not start' >&2
         exit 1
      fi
      g_start_attempt=$((g_start_attempt + 1))
      sleep 1
   done
   IFS= read -r g_chat_port < "$KPLR_RUNTIME_DIR/chat-port"
   KPLR_CHAT_URL="http://192.168.5.2:$g_chat_port/v1"
   export KPLR_CHAT_URL
   g_chat_element="add element inet $KPLR_FIREWALL_TABLE inference_ports { $g_chat_port }"
   printf '%s\n' 'kplr: OpenAI-compatible chat inference bridge active' >&2
fi

unset KPLR_BASECAMP_URL KPLR_BASECAMP_TOKEN
g_basecamp_element=
if test "$KPLR_BASECAMP_ENABLED" = true; then
   KPLR_BASECAMP_TOKEN=$(openssl rand -hex 32)
   export KPLR_BASECAMP_TOKEN
   (
      cd "$KPLR_RUNTIME_DIR"
      exec "$KPLR_BINARY" basecamp-serve
   ) > "$KPLR_RUNTIME_DIR/basecamp-port" &
   g_basecamp_pid=$!
   g_start_attempt=0
   while ! test -s "$KPLR_RUNTIME_DIR/basecamp-port"; do
      if ! kill -0 "$g_basecamp_pid" 2> /dev/null || test "$g_start_attempt" -ge 10; then
         printf '%s\n' 'kplr: the Basecamp bridge did not start' >&2
         exit 1
      fi
      g_start_attempt=$((g_start_attempt + 1))
      sleep 1
   done
   IFS= read -r g_basecamp_port < "$KPLR_RUNTIME_DIR/basecamp-port"
   KPLR_BASECAMP_URL="http://192.168.5.2:$g_basecamp_port"
   export KPLR_BASECAMP_URL
   g_basecamp_element="add element inet $KPLR_FIREWALL_TABLE basecamp_ports { $g_basecamp_port }"
   printf '%s\n' 'kplr: Basecamp CLI bridge active' >&2
fi

printf '%s\n' 'kplr: applying Colima firewall and Git bridge' >&2
if test -n "$g_browser_rule"; then
   printf '%s\n' 'kplr: Chrome debugging detected; allowing the Chrome port' >&2
fi
colima ssh -- sudo nft -f - << EOF
add table inet ${KPLR_FIREWALL_TABLE}
add set inet ${KPLR_FIREWALL_TABLE} git_ports { type inet_service; }
add set inet ${KPLR_FIREWALL_TABLE} inference_ports { type inet_service; }
add set inet ${KPLR_FIREWALL_TABLE} basecamp_ports { type inet_service; }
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
      ip daddr 192.168.5.2 tcp dport @inference_ports accept
      ip daddr 192.168.5.2 tcp dport @basecamp_ports accept
      ip daddr @blocked_ipv4 counter drop
   }
}
add element inet ${KPLR_FIREWALL_TABLE} git_ports { $g_bridge_port }
$g_inference_element
$g_chat_element
$g_basecamp_element
EOF

printf '%s\n' 'kplr: starting Docker sandbox' >&2
docker --context colima compose run --rm sandbox "$@"
