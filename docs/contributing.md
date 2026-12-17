# Build and contribute

## Install prerequisites

The desktop build uses Go 1.27.4 or later and compiles Raylib's C sources through CGo. Keep `CGO_ENABLED=1` for builds and tests. Install the native compiler and graphics dependencies for your platform. [Project instructions](../AGENTS.md) · [Go installation](https://go.dev/doc/install)

| Platform | What to install |
| --- | --- |
| Linux | A C compiler and the development packages for the native graphics and windowing backend. The upstream requirements list package names for Ubuntu and Fedora, covering EGL and GBM, DRM, X11, Wayland, and xkbcommon. [Raylib Go requirements](https://github.com/gen2brain/raylib-go#requirements) |
| macOS | Xcode or the Xcode Command Line Tools. The default backend uses Cocoa and the system graphics frameworks. [Raylib Go requirements](https://github.com/gen2brain/raylib-go#requirements) |
| Windows | A C compiler compatible with Go's CGo build, such as MinGW-w64. Ensure the matching compiler is on `PATH` in the shell running Go. [Raylib Go requirements](https://github.com/gen2brain/raylib-go#requirements) |

Run the game from the repository root so it can find `assets/` and the local data files.

```sh
# Bash or another POSIX shell
export CGO_ENABLED=1
go mod download
go run .
```

```powershell
# Windows PowerShell
$env:CGO_ENABLED = '1'
go mod download
go run .
```

![Expected window after launching the desktop build from the repository root](screenshots/lobby.png)

To build a desktop executable, run `go build -o bin/app .` on Linux or macOS, or `go build -o bin/app.exe .` on Windows. Launch that executable while your working directory is still the repository root. The CLI entry points are `go run ./cmd/train`, `go run ./cmd/arena`, and `go run ./cmd/mcp`. [AI tools and examples](ai-system.md)

## Verify a change

Run the checks from the repository root with CGo enabled.

```sh
gofmt -s -l .
go vet ./...
go build ./...
go test -race ./...
```

An empty `gofmt` result means formatting is clean. Use `gofmt -s -w` on the Go files you edit. To run one regression test, use `go test -v -run '^TestMultiPlayerEnPassant$' ./internal/game`. The Go suite can run without a desktop session. The multiplayer tests need permission to open a loopback TCP listener. The parser, opening explorer, and puzzle mining tests use a checked-in PGN4 fixture, and the optional corpus test also reads `replays/chess.com/` when present. [Loopback tests](../internal/netplay/netplay_test.go) · [Replay fixture](../internal/storage/testdata/chesscom/ffa.pgn4)

For a graphical smoke test on Linux without a desktop session, install Xvfb and run `RAYLIB_PLATFORM=x11 xvfb-run -a go run .`. Run the ordinary unit tests directly. [Project headless guidance](../AGENTS.md) · [Raylib Go backend selection](https://github.com/gen2brain/raylib-go#build-tags)

| Symptom | What to check |
| --- | --- |
| Missing C compiler or native header | Run `go env CGO_ENABLED CC GOOS GOARCH` and check the toolchain and platform packages above. |
| Raylib fails to initialize the display | Run in an active graphical session or use the Linux Xvfb smoke-test command. |
| Missing pieces, fonts, sounds, or models | Launch from the repository root and check the `assets/` and `models/` paths used at startup. |
| Loopback tests fail with `operation not permitted` | Run the tests in an environment that allows local TCP sockets. |

## Package boundaries

| Package | Responsibilities |
| --- | --- |
| [`internal/game`](../internal/game) | Board geometry, legal moves, state transitions, clocks, and undoable sessions. Start here for rules changes. |
| [`internal/storage`](../internal/storage) | PGN4, FEN4, JSON, match saves, replay metadata, and local statistics. |
| [`internal/bot`](../internal/bot) | Bot search, model features and checkpoints, training, review, opening statistics, and puzzle extraction. |
| [`internal/netplay`](../internal/netplay) | The TCP lobby, clients, host-side rules and clocks, and match synchronization. |
| [`internal/mcp`](../internal/mcp) | The stdio review protocol and its tools. |
| [`internal/ui`](../internal/ui) | Raylib windowing, drawing, input, assets, audio, and screen state. |

Keep Raylib on the main OS thread and drawing between `BeginDrawing` and `EndDrawing`. Use frame time for animation and timers, and release loaded graphics and audio resources before their devices close. Keep rules and other headless logic in their own packages. Follow the project's Conventional Commit convention and ask before adding a new Go dependency. [Application loop](../internal/ui/app.go) · [Project conventions](../AGENTS.md)

## Work on the C++ port

The C++20 targets are a headless static library and a test executable. The Go desktop implementation supplies the behavior reference. On Linux, generate a GNU Make build with Premake 5, then compile and run the tests from the repository root.

```sh
cd fourpchess-cpp
premake5 gmake
make -C build
./build/bin/Debug/fourpchess_tests
```

If you are using the optional local Premake bundle, the roadmap shows how to invoke it. The parity suite compares six seeded games with Go, including legal moves, state hashes, scores, and outcomes. For a rules change, use a position that isolates the behavior, run it against Go, and compare the C++ result before updating parity expectations. Keep build outputs, local replay archives, and generated checkpoints outside commits. [C++ engine guide](cpp-engine.md) · [C++ migration roadmap](../fourpchess-cpp/roadmap.md) · [C++ parity tests](../fourpchess-cpp/tests/game_test.cpp) · [Premake documentation](https://premake.github.io/docs/What-Is-Premake/)
