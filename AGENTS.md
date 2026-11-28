# AGENTS.md

## Project Overview
- **Purpose:** [1–2 sentence summary of the game or interactive desktop app]
- **Tech Stack:** Go ([version, e.g., 1.23+]), `://github.com`
- **Target Platform:** Desktop only (Linux / macOS / Windows)
- **Entrypoint:** `main.go` in the project root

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
- **Architecture:** [TBD — e.g., flat root packages or `internal/` packages; keep game state/logic decoupled from `rl.*` rendering calls]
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
