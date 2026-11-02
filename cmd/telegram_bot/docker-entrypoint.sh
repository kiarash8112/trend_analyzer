#!/bin/sh
# Starts the bot. If V2RAY_CONFIG is set, it first starts a local Xray client and sends the
# bot's traffic through it, for servers that cannot reach Telegram directly.
#
# V2RAY_CONFIG is a client config exported from a V2Ray app, as JSON or base64-encoded JSON.
# Only its outbounds are used. It holds credentials, so it is never logged.
set -eu

[ -n "${V2RAY_CONFIG:-}" ] || exec telegram_bot

PROXY_PORT=10809

render() {
	jq -ce --argjson port "$PROXY_PORT" 'select(.outbounds | length > 0) | {
		log: {loglevel: "warning"},
		inbounds: [{listen: "127.0.0.1", port: $port, protocol: "http"}],
		outbounds: .outbounds
	}' 2>/dev/null
}

config=$(printf '%s' "$V2RAY_CONFIG" | render) ||
	config=$(printf '%s' "$V2RAY_CONFIG" | base64 -d 2>/dev/null | render) || {
	echo "V2RAY_CONFIG must be a JSON client config with outbounds, or that JSON in base64; a vless:// or vmess:// link will not work" >&2
	exit 1
}
unset V2RAY_CONFIG

# If the client dies, stop the bot (PID 1) so the platform restarts the container.
(
	printf '%s' "$config" | xray run -config stdin: -format json || true
	echo "v2ray: client stopped" >&2
	kill -TERM 1
) &

tries=0
until nc -z 127.0.0.1 "$PROXY_PORT" 2>/dev/null; do
	tries=$((tries + 1))
	if [ "$tries" -ge 50 ]; then
		echo "v2ray: client did not start" >&2
		exit 1
	fi
	sleep 0.2
done

echo "v2ray: client running, sending bot traffic through it" >&2
export HTTPS_PROXY="http://127.0.0.1:$PROXY_PORT"
exec telegram_bot
