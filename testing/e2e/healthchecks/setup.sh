#!/bin/bash
#
# Healthchecks E2E Test Environment Setup Script
#
# This script starts a local Healthchecks server, creates a project with an
# API key and a ping key, and writes them to .env for the end-to-end tests.
#
# Usage:
#   ./setup.sh [OPTIONS] [COMMAND]
#
# Commands:
#   start-server      Start Healthchecks using docker compose
#   stop-server       Stop Healthchecks and remove its container
#   status            Check the status of Healthchecks
#   setup-all         Start a new server, create the project, and write .env (default)
#
# Options:
#   --help, -h        Show this help message
#   --verbose, -v     Enable verbose output
#
# Environment:
#   HEALTHCHECKS_PORT  The local port the server is published on (default 8000)
#

set -euo pipefail

readonly RED='\033[0;31m'
readonly GREEN='\033[0;32m'
readonly BLUE='\033[0;34m'
readonly NC='\033[0m'

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ENV_FILE="${SCRIPT_DIR}/.env"
COMPOSE_FILE="${SCRIPT_DIR}/docker-compose.yaml"

export HEALTHCHECKS_PORT="${HEALTHCHECKS_PORT:-8000}"

readonly HC_BASE="http://localhost:${HEALTHCHECKS_PORT}"
readonly HC_SERVICE="healthchecks"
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
    echo "Healthchecks E2E Test Environment Setup Script"
    echo ""
    echo "Usage:"
    echo "  ./setup.sh [OPTIONS] [COMMAND]"
    echo ""
    echo "Commands:"
    echo "  start-server      Start Healthchecks using docker compose"
    echo "  stop-server       Stop Healthchecks and remove its container"
    echo "  status            Check the status of Healthchecks"
    echo "  setup-all         Start a new server, create the project, and write .env (default)"
    echo ""
    echo "Options:"
    echo "  --help, -h        Show this help message"
    echo "  --verbose, -v     Enable verbose output"
    echo ""
    echo "Environment:"
    echo "  HEALTHCHECKS_PORT  The local port the server is published on (default 8000)"
}

check_requirements() {
    local missing_cmds=()

    if ! command -v docker &> /dev/null; then
        missing_cmds+=("docker")
    fi

    if docker compose version &> /dev/null 2>&1; then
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

    if ! [[ "$HEALTHCHECKS_PORT" =~ ^[0-9]+$ ]] || (( HEALTHCHECKS_PORT < 1 || HEALTHCHECKS_PORT > 65535 )); then
        error "HEALTHCHECKS_PORT must be a port from 1 to 65535, got '${HEALTHCHECKS_PORT}'"
    fi

    debug "Using compose command: ${COMPOSE_CMD}"
}

wait_for_server() {
    local max_attempts="${1:-60}"
    local attempt=1

    info "Waiting for the Healthchecks API at ${HC_BASE}..."

    while [[ $attempt -le $max_attempts ]]; do
        if curl -s --connect-timeout "${CURL_CONNECT_TIMEOUT}" --max-time "${CURL_MAX_TIME}" \
            -o /dev/null -w "%{http_code}" "${HC_BASE}/api/v3/status/" 2>/dev/null | grep -q "200"; then
            info "The Healthchecks API is ready"
            return 0
        fi

        debug "Attempt ${attempt}/${max_attempts}: API not ready yet"
        sleep 1
        ((attempt++))
    done

    error "Healthchecks did not become ready after ${max_attempts} attempts"
}

# create_project creates a user and a project with new keys through Django's
# shell, since Healthchecks has no API for either. It prints the API key and
# the ping key on one line.
create_project() {
    $COMPOSE_CMD exec -T "${HC_SERVICE}" ./manage.py shell 2>/dev/null <<'PYTHON' | tail -n 1
import secrets

from django.contrib.auth.models import User

from hc.accounts.models import Project

user = User.objects.create_user("shoutrrr", "shoutrrr@example.com", secrets.token_urlsafe(24))
project = Project.objects.create(
    owner=user,
    name="Shoutrrr E2E",
    api_key=secrets.token_urlsafe(24),
    ping_key=secrets.token_urlsafe(16),
)
print(project.api_key, project.ping_key)
PYTHON
}

write_env() {
    info "Creating the Healthchecks project"

    local keys api_key ping_key
    keys="$(create_project)" || error "Failed to create the project"
    read -r api_key ping_key <<< "${keys}"

    if [[ -z "${api_key:-}" || -z "${ping_key:-}" ]]; then
        error "The project's keys could not be read"
    fi

    cat > "${ENV_FILE}" <<ENV
SHOUTRRR_HEALTHCHECKS_API_URL=${HC_BASE}/api/v3
SHOUTRRR_HEALTHCHECKS_API_KEY=${api_key}
SHOUTRRR_HEALTHCHECKS_PING_KEY=${ping_key}
ENV

    info "Wrote ${ENV_FILE}"
}

start_server() {
    info "Starting Healthchecks"

    if [[ ! -f "$COMPOSE_FILE" ]]; then
        error "Docker compose file not found at ${COMPOSE_FILE}"
    fi

    cd "$SCRIPT_DIR"

    if $COMPOSE_CMD up -d; then
        info "Healthchecks started"
        info "Server is available at ${HC_BASE}"
    else
        error "Failed to start Healthchecks"
    fi
}

stop_server() {
    info "Stopping Healthchecks"

    if [[ -z "$COMPOSE_CMD" ]]; then
        check_requirements
    fi

    cd "$SCRIPT_DIR"

    if $COMPOSE_CMD down; then
        info "Healthchecks stopped"
    else
        error "Failed to stop Healthchecks"
    fi
}

check_status() {
    if [[ -z "$COMPOSE_CMD" ]]; then
        check_requirements
    fi

    cd "$SCRIPT_DIR"

    info "Checking Healthchecks status"
    $COMPOSE_CMD ps
}

setup_all() {
    info "Starting Healthchecks E2E test environment setup"
    echo ""

    check_requirements

    echo ""
    info "=== Step 1/3: Starting a new Healthchecks server ==="
    cd "$SCRIPT_DIR"
    $COMPOSE_CMD down >/dev/null 2>&1 || true
    start_server

    echo ""
    info "=== Step 2/3: Waiting for the server ==="
    wait_for_server

    echo ""
    info "=== Step 3/3: Creating the project ==="
    write_env

    echo ""
    info "Setup complete. Run the tests with: go test -v ."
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

    case "$command" in
        start-server)
            check_requirements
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
