# AGENTS.md

## Project Overview
- **Purpose:** Desktop 4-player chess game (FFA and 2v2 Teams) with flexible local hotseat multiplayer and pure-Go trainable bots.
- **Tech Stack:** Go (`1.27+`), [`raylib-go`](https://github.com/gen2brain/raylib-go)
- **Target Platform:** Desktop only (Linux / macOS / Windows)
- **Entrypoint:** `main.go` (GUI) and `cmd/train`, `cmd/arena` (headless CLIs)

## Dev Environment & Setup
- **CGo Requirement:** `raylib-go` requires CGo and native system OpenGL/windowing libraries. Keep `CGO_ENABLED=1` active (never run builds or tests with `CGO_ENABLED=0`).
- **Install dependencies:** `go mod download`
- **Run locally:** `go run .`
- **Headless / CI Environment Note:** If running in an environment without an active display server, graphical calls (`rl.InitWindow`) will fail unless wrapped with `xvfb-run -a`. Keep core simulation logic decoupled from `rl` calls so unit tests pass without a display.

## Build, Lint & Test Commands
- **Build binary:** `go build -o bin/app .`
- **Format code:** `gofmt -s -w .`
- **Static analysis:** `go vet ./...`
- **Linter (if installed):** `golangci-lint run`
- **Run all tests:** `go test -race ./...`
- **Run a single test:** `go test -v -run TestName ./...`
- **Verification rule:** Always run `gofmt`, `go vet`, `go build`, and `go test` before finishing a task.

## Code Style & Raylib Conventions
- **Architecture:** `internal/game`, `internal/bot`, and `internal/storage` hold pure simulation/training/replay logic decoupled from `rl.*` rendering calls; `internal/ui` owns all Raylib windowing, rendering, and audio.
- **Main Loop & Threading:** Raylib/OpenGL calls must run on the main OS thread (`runtime.LockOSThread()` if spawning goroutines). Never block the main loop from reaching `rl.WindowShouldClose()`.
- **Frame-Rate Independence:** Scale all movement, timers, and physics by `rl.GetFrameTime()` (`dt`). Do not tie game speed to frame rate.
- **Resource Lifecycle:** Pair every `rl.LoadTexture`, `rl.LoadSound`, `rl.LoadFont`, or `rl.LoadShader` with a matching `rl.Unload*` call before `rl.CloseWindow()`.
- **Drawing Bounds:** Keep all `rl.Draw*` calls strictly between `rl.BeginDrawing()` and `rl.EndDrawing()`.
- **Asset Loading:** Load assets relative to the project root (e.g., `assets/...`) or embed via `//go:embed`.
- **Naming:** Follow standard Go conventions (`camelCase` unexported, `PascalCase` exported, concise receiver names like `g *Game`, `p *Player`).

## Git & Dependencies
- **Commits:** Use [Conventional Commits](https://conventionalcommits.org) (`feat:`, `fix:`, `refactor:`, `chore:`).
- **New Packages:** Ask before adding new dependencies (such as ECS, physics, or audio libraries) to `go.mod`.

## Boundaries & Security
- **Do NOT modify:** Binary assets in `assets/` (textures, audio, fonts) unless explicitly asked.
- **Build Artifacts:** Do not commit compiled binaries (`bin/`, `*.exe`, `*.app`) to version control.
