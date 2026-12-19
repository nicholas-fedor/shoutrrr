#!/bin/bash
#
# Fluxer E2E Test Environment Setup Script
#
# This script starts a local Fluxer instance, creates an account, a community,
# and a webhook, and writes them to .env for the end-to-end tests.
#
# Usage:
#   ./setup.sh [OPTIONS] [COMMAND]
#
# Commands:
#   start-server      Start Fluxer using docker compose
#   stop-server       Stop Fluxer and remove its container and data
#   status            Check the status of Fluxer
#   setup-all         Start a new instance, create the webhook, and write .env (default)
#
# Options:
#   --help, -h        Show this help message
#   --verbose, -v     Enable verbose output
#
# Environment:
#   FLUXER_PORT       The local port the instance is published on (default 8080)
#

set -euo pipefail

readonly RED='\033[0;31m'
readonly GREEN='\033[0;32m'
readonly BLUE='\033[0;34m'
readonly NC='\033[0m'

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ENV_FILE="${SCRIPT_DIR}/.env"

export FLUXER_PORT="${FLUXER_PORT:-8080}"

readonly FLUXER_BASE="http://localhost:${FLUXER_PORT}"
readonly FLUXER_API="${FLUXER_BASE}/api/v1"
readonly FLUXER_SERVICE="fluxer"
readonly FLUXER_USER="shoutrrr"
readonly CURL_CONNECT_TIMEOUT=5
readonly CURL_MAX_TIME=15

VERBOSE=false
COMPOSE_CMD=""

error() {
    echo -e "${RED}[ERROR]${NC} $1" >&2
    exit 1
}

info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

debug() {
    if [[ "$VERBOSE" == "true" ]]; then
        echo -e "${BLUE}[DEBUG]${NC} $1"
    fi
}

usage() {
    echo "Fluxer E2E Test Environment Setup Script"
    echo ""
    echo "Usage:"
    echo "  ./setup.sh [OPTIONS] [COMMAND]"
    echo ""
    echo "Commands:"
    echo "  start-server      Start Fluxer using docker compose"
    echo "  stop-server       Stop Fluxer and remove its container and data"
    echo "  status            Check the status of Fluxer"
    echo "  setup-all         Start a new instance, create the webhook, and write .env (default)"
    echo ""
    echo "Options:"
    echo "  --help, -h        Show this help message"
    echo "  --verbose, -v     Enable verbose output"
    echo ""
    echo "Environment:"
    echo "  FLUXER_PORT       The local port the instance is published on (default 8080)"
}

check_requirements() {
    local missing_cmds=()

    if ! command -v docker &> /dev/null; then
        missing_cmds+=("docker")
    fi

    if docker compose version &> /dev/null; then
        COMPOSE_CMD="docker compose"
    elif command -v docker-compose &> /dev/null; then
        COMPOSE_CMD="docker-compose"
    else
        missing_cmds+=("docker-compose")
    fi

    if ! command -v curl &> /dev/null; then
        missing_cmds+=("curl")
    fi

    if [[ ${#missing_cmds[@]} -gt 0 ]]; then
        error "Missing required commands: ${missing_cmds[*]}"
    fi

    if ! [[ "$FLUXER_PORT" =~ ^[0-9]+$ ]] || (( FLUXER_PORT < 1 || FLUXER_PORT > 65535 )); then
        error "FLUXER_PORT must be a port from 1 to 65535, got '${FLUXER_PORT}'"
    fi

    debug "Using compose command: ${COMPOSE_CMD}"
}

wait_for_server() {
    local max_attempts=120
    local attempt=1

    info "Waiting for the Fluxer API at ${FLUXER_BASE}..."

    while [[ $attempt -le $max_attempts ]]; do
        if curl -s --connect-timeout "${CURL_CONNECT_TIMEOUT}" --max-time "${CURL_MAX_TIME}" \
            -o /dev/null -w "%{http_code}" "${FLUXER_BASE}/.well-known/fluxer" 2>/dev/null | grep -q "200"; then
            info "The Fluxer API is ready"
            return 0
        fi

        debug "Attempt ${attempt}/${max_attempts}: API not ready yet"
        sleep 1
        ((attempt++))
    done

    error "Fluxer did not become ready after ${max_attempts} attempts"
}

# json_field prints the value of the first string field with a name in the
# JSON read from standard input. The values read here are IDs and tokens,
# which hold no escaped character. JSON without the field prints nothing. The
# caller then reports the reply.
json_field() {
    grep -o "\"$1\":\"[^\"]*\"" | head -n 1 | cut -d'"' -f4 || true
}

# api_post sends a JSON body to an API path and prints the reply. A second
# argument is the session token of the request.
api_post() {
    local path="$1" body="$2" token="${3:-}"
    local headers=(-H "Content-Type: application/json")

    if [[ -n "$token" ]]; then
        headers+=(-H "Authorization: ${token}")
    fi

    curl -sS --connect-timeout "${CURL_CONNECT_TIMEOUT}" --max-time "${CURL_MAX_TIME}" \
        -X POST "${FLUXER_API}${path}" "${headers[@]}" -d "${body}"
}

# create_session creates the account with the instance's own command, which
# prints a one-time link to set its password. Setting the password through the
# API returns a session token. It prints that token.
create_session() {
    local link reset_token password reply

    link="$($COMPOSE_CMD exec -T "${FLUXER_SERVICE}" fluxerd users create "${FLUXER_USER}" --admin 2>&1)" \
        || error "Failed to create the account: ${link}"
    # Output without a link leaves the token empty for the check below.
    reset_token="$(grep -o 'token=[A-Za-z0-9]*' <<< "${link}" | head -n 1 | cut -d= -f2 || true)"

    if [[ -z "${reset_token}" ]]; then
        error "The account's password link could not be read"
    fi

    password="$(head -c 24 /dev/urandom | base64 | tr -d '/+=')"
    reply="$(api_post "/auth/reset" "{\"token\":\"${reset_token}\",\"password\":\"${password}\"}")"

    json_field token <<< "${reply}"
}

write_env() {
    local session guild guild_id channel_id webhook webhook_id webhook_token

    info "Creating the account"
    session="$(create_session)"

    if [[ -z "${session}" ]]; then
        error "The account's session token could not be read"
    fi

    info "Creating the community and the webhook"
    guild="$(api_post "/guilds" '{"name":"Shoutrrr E2E"}' "${session}")"
    guild_id="$(json_field id <<< "${guild}")"
    channel_id="$(json_field system_channel_id <<< "${guild}")"

    if [[ -z "${guild_id}" || -z "${channel_id}" ]]; then
        error "The community could not be created: ${guild}"
    fi

    webhook="$(api_post "/channels/${channel_id}/webhooks" '{"name":"Shoutrrr"}' "${session}")"
    webhook_id="$(json_field id <<< "${webhook}")"
    webhook_token="$(json_field token <<< "${webhook}")"

    if [[ -z "${webhook_id}" || -z "${webhook_token}" ]]; then
        error "The webhook could not be created: ${webhook}"
    fi

    cat > "${ENV_FILE}" <<ENV
SHOUTRRR_FLUXER_URL=fluxer://localhost:${FLUXER_PORT}/api/webhooks/${webhook_id}/${webhook_token}?disabletls=yes
SHOUTRRR_FLUXER_API_URL=${FLUXER_API}
SHOUTRRR_FLUXER_SESSION=${session}
SHOUTRRR_FLUXER_CHANNEL_ID=${channel_id}
ENV

    info "Wrote ${ENV_FILE}"
}

start_server() {
    info "Starting Fluxer"

    if $COMPOSE_CMD up -d; then
        info "Fluxer started"
        info "The instance is available at ${FLUXER_BASE}"
    else
        error "Failed to start Fluxer"
    fi
}

stop_server() {
    info "Stopping Fluxer"

    if $COMPOSE_CMD down --volumes; then
        info "Fluxer stopped"
    else
        error "Failed to stop Fluxer"
    fi
}

check_status() {
    info "Checking Fluxer status"
    $COMPOSE_CMD ps
}

setup_all() {
    info "Starting Fluxer E2E test environment setup"

    echo ""
    info "=== Step 1/3: Starting a new Fluxer instance ==="
    $COMPOSE_CMD down --volumes >/dev/null 2>&1 || true
    start_server

    echo ""
    info "=== Step 2/3: Waiting for the instance ==="
    wait_for_server

    echo ""
    info "=== Step 3/3: Creating the webhook ==="
    write_env

    echo ""
    info "Setup complete. Run the tests with: go test -count=1 -v ."
}

main() {
    local command="setup-all"

    while [[ $# -gt 0 ]]; do
        case "$1" in
            --help | -h)
                usage
                exit 0
                ;;
            --verbose | -v)
                VERBOSE=true
                ;;
            start-server | stop-server | status | setup-all)
                command="$1"
                ;;
            *)
                usage
                error "Unknown argument: $1"
                ;;
        esac
        shift
    done

    check_requirements
    cd "$SCRIPT_DIR"

    case "$command" in
        start-server)
            start_server
            ;;
        stop-server)
            stop_server
            ;;
        status)
            check_status
            ;;
        setup-all)
            setup_all
            ;;
    esac
}

main "$@"
