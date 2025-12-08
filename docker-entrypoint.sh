#!/bin/sh
set -e

# Default config path
CONFIG_PATH="${CONFIG_PATH:-configs/config.yaml}"

case "$1" in
    server)
        # Run HTTP server
        echo "Starting HTTP server..."
        exec ./bin/server -config "$CONFIG_PATH"
        ;;
    rpc)
        # Run RPC server
        echo "Starting RPC server..."
        exec ./bin/rpc -config "$CONFIG_PATH"
        ;;
    scripts)
        # Run scripts CLI
        shift  # Remove 'scripts' from arguments
        echo "Running scripts: $@"
        exec ./bin/scripts --config "$CONFIG_PATH" "$@"
        ;;
    *)
        # If command doesn't match, try to run it directly
        # This allows running arbitrary commands like 'sh' for debugging
        exec "$@"
        ;;
esac
