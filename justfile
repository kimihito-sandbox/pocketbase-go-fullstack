default:
    @just --list

dev:
    #!/usr/bin/env bash
    trap 'kill 0' EXIT
    go tool templ generate --watch &
    cd frontend && pnpm exec vite &
    sleep 1 && go tool air &
    wait

build:
    go tool templ generate
    cd frontend && pnpm run build
    go build -o server .

test:
    go tool templ generate
    go test ./...

test-v:
    go tool templ generate
    go test -v ./...

clean:
    rm -rf tmp pb_data frontend/dist
    find . -name "*_templ.go" -delete

seed:
    go run ./cmd/seed/main.go

setup:
    cd frontend && pnpm install
