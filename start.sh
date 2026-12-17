#!/usr/bin/env bash
set -euo pipefail

usage() {
    printf '%s\n' 'Usage: ./start.sh [--config FILE] [--check] [--control-plane | --data-sink]' \
                  '       ./start.sh [--config FILE] --migrate'
}

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
config="$root/config/config.yaml"
args=(-root "$root")
while (( $# )); do
    case "$1" in
        --config)
            if (( $# < 2 )) || [[ -z $2 || $2 == --* ]]; then usage >&2; exit 2; fi
            config=$2
            shift ;;
        --config=?*) config=${1#--config=} ;;
        --check|--control-plane|--data-sink|--migrate) args+=("$1") ;;
        -h|--help) usage; exit 0 ;;
        *) usage >&2; exit 2 ;;
    esac
    shift
done

# Relative --config paths are relative to the caller. Only Launcher reads .env.
if [[ ! -f $config ]]; then
    echo '未找到统一配置，请检查 config/config.yaml 或 --config 指定的文件。' >&2
    exit 1
fi
if ! command -v go >/dev/null; then
    echo '需要 Go 1.26.3 或更高版本，请检查 PATH。' >&2
    exit 1
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/crawler-start.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
# Restrict the compiler environment without removing credentials from Launcher.
(
    while IFS= read -r name; do
        case "$name" in
            PATH|HOME|TMPDIR|TMP|TEMP|LANG|LC_ALL|XDG_CACHE_HOME|XDG_CONFIG_HOME|USER|LOGNAME) ;;
            USERPROFILE|APPDATA|LOCALAPPDATA|SYSTEMROOT|SystemRoot|WINDIR|PATHEXT|COMSPEC) ;;
            GOROOT|GOPATH|GOCACHE|GOMODCACHE|GOPROXY|GOSUMDB|GONOSUMDB|GOPRIVATE|GONOPROXY|GOTOOLCHAIN|GOENV|GOFLAGS|CGO_ENABLED|CC|CXX) ;;
            SSL_CERT_FILE|SSL_CERT_DIR|HTTP_PROXY|HTTPS_PROXY|NO_PROXY|http_proxy|https_proxy|no_proxy) ;;
            *) export -n "$name" ;;
        esac
    done < <(compgen -e)
    exec go build -C "$root/launcher" -o "$tmp/launcher" .
)

# Forward signals sent to the script alone and wait for graceful service shutdown.
"$tmp/launcher" "${args[@]}" -config "$config" &
pid=$!
stop() {
    trap '' INT TERM HUP
    kill -TERM "$pid" 2>/dev/null || true
    wait "$pid"
    exit $?
}
trap stop INT TERM HUP
wait "$pid"
