# Work with the headless C++ engine

The C++20 port builds `fourpchess_core`, a static library for the rules, clock, and session. `fourpchess_tests` runs independently of a window or audio device. Use the Go desktop implementation as the reference for game behavior. [C++ roadmap](../fourpchess-cpp/roadmap.md) · [Build instructions](contributing.md#work-on-the-c-port)

## Where to make a change

| Part | C++ | Go reference |
| --- | --- | --- |
| Board geometry, notation, initial setup, and hash | [board.cpp](../fourpchess-cpp/src/board.cpp), [game.hpp](../fourpchess-cpp/src/game.hpp) | [board.go](../internal/game/board.go), [types.go](../internal/game/types.go) |
| Move generation, castling, en passant, and promotion | [moves.cpp](../fourpchess-cpp/src/moves.cpp) | [moves.go](../internal/game/moves.go) |
| Turn advancement, scoring, resignation, and endings | [game.cpp](../fourpchess-cpp/src/game.cpp) | [moves.go](../internal/game/moves.go) |
| Time controls, ticking, move history, and undo | [session.cpp](../fourpchess-cpp/src/session.cpp), [session.hpp](../fourpchess-cpp/src/session.hpp) | [clock.go](../internal/game/clock.go), [session.go](../internal/game/session.go) |

## Play and undo a timed move

Use `Game::starting(mode)` when you need rules without clocks or undo. Use `Session` for live play with clock state and history. Coordinates are zero-based and ordered as row, column. For example, `g2` is `{12, 6}`. `Clock::tick` takes elapsed time as a `std::chrono` duration and returns the seat if it flags. `Session::play_move` applies the move, records the previous state, and awards the clock increment.

Save this example as `session-example.cpp`.

```cpp
#include "session.hpp"

#include <chrono>
#include <iostream>

int main()
{
    using namespace fourpchess;
    using namespace std::chrono_literals;

    const auto control = TimeControl::parse("1+5");
    if (!control) {
        return 1;
    }

    Session match{Mode::FFA, *control};
    const Move opening{{12, 6}, {10, 6}};
    if (match.clock.tick(2s, match.game) || match.play_move(opening) != MoveResult::Played) {
        return 2;
    }

    const auto red_seconds = [&match] {
        return std::chrono::duration_cast<std::chrono::seconds>(
            match.clock.remaining[seat(Player::Red)]).count();
    };
    std::cout << opening.algebraic() << ": " << red_seconds() << " seconds for Red\n";

    if (!match.undo() || match.game.turn != Player::Red) {
        return 3;
    }
    std::cout << "After undo: " << red_seconds() << " seconds for Red\n";
}
```

With the Debug core built, run these commands from `fourpchess-cpp/`, using the path where you saved the example.

```sh
c++ -std=c++20 -Isrc /path/to/session-example.cpp \
  build/bin/Debug/libfourpchess_core.a -o build/session-example
./build/session-example
```

Red's clock reads `63` seconds after playing `g2-g4` because two seconds elapsed and the move earned five back. Undo restores the board, Red's turn, and the `58` seconds remaining immediately before the move. `undo_turn(player)` can unwind to that seat's previous turn across several recorded moves. [Session and clock implementation](../fourpchess-cpp/src/session.cpp)

## Check parity when changing rules

1. Start with a fixed position and a short move sequence. Place pieces only on playable squares in custom positions, use one king for each active seat, and configure the relevant castling or en passant rights.
2. Compare the Go and C++ legal moves and the resulting turn, board, scores, elimination flags, and outcome. Use `state_hash()` to compare position identity. It covers mode, turn, castling, en passant target squares, seat flags, and board piece types and owners. Compare scores and clocks separately. [C++ state hash](../fourpchess-cpp/src/board.cpp) · [Go state hash](../internal/game/board.go)
3. Run `fourpchess_tests`. Its focused cases cover special moves, outcomes, and clock undo. The six seeded Go parity games also compare legal move order and per-ply state so that a change in one of those behaviors has a reproducible failure. Update a reference digest only after verifying the same intended change in Go. [Parity suite](../fourpchess-cpp/tests/game_test.cpp)
