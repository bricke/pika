#!/usr/bin/env bash
set -e

ROOT="$(cd "$(dirname "$0")" && pwd)"

# Build backend
echo "Building backend..."
cd "$ROOT/backend"
go build -o pika ./cmd/pika

# Start backend in background
./pika "$@" &
BACKEND_PID=$!
echo "Backend running (PID $BACKEND_PID)"

# Trap Ctrl+C to kill both processes
cleanup() {
    echo ""
    echo "Stopping..."
    kill "$BACKEND_PID" 2>/dev/null
    exit 0
}
trap cleanup INT TERM

# Start frontend (blocks until Ctrl+C)
cd "$ROOT/frontend"
npm install --silent
npm run dev &
FRONTEND_PID=$!

wait "$FRONTEND_PID"
cleanup
