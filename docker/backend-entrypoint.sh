#!/bin/sh
set -eu

# reading private values before starting Go
read_secret() {
    secret_file="/run/secrets/$2"
    if [ -f "$secret_file" ]; then
        export "$1=$(cat "$secret_file")"
    fi
}

read_secret JWT_SECRET jwt_secret
read_secret ADMIN_PASSWORD admin_password

# passing shutdown signals directly to the server
exec "$@"
