#pragma once

#include "game.hpp"

#include <chrono>
#include <string_view>

namespace fourpchess {

using Duration = std::chrono::nanoseconds;

struct TimeControl {
    Duration initial{};
    Duration increment{};
    Duration delay{};
    bool untimed{};

    bool operator==(const TimeControl&) const = default;
    [[nodiscard]] static constexpr TimeControl untimed_control() { return {.untimed = true}; }
    [[nodiscard]] static std::optional<TimeControl> parse(std::string_view text);
    [[nodiscard]] std::string to_string() const;
};

struct Clock {
    TimeControl control;
    std::array<Duration, player_count> remaining{};
    Duration delay_remaining{};
    bool running{};

    explicit Clock(TimeControl control);
    [[nodiscard]] std::optional<Player> tick(Duration elapsed, Game& game);
    void on_move_completed(Player mover);
};

struct HistoryEntry {
    int ply;
    Player player;
    // A resignation has no move and leaves the ply unchanged.
    std::optional<Move> move;
    Game game_before;
    Clock clock_before;
};

class Session {
public:
    Game game;
    Clock clock;

    explicit Session(Mode mode, TimeControl control = TimeControl::untimed_control());
    Session(Game position, TimeControl control);

    [[nodiscard]] const std::vector<HistoryEntry>& history() const { return history_; }
    [[nodiscard]] MoveResult play_move(Move move);
    void resign(Player player);
    [[nodiscard]] bool undo();
    [[nodiscard]] bool undo_turn(Player player);

private:
    std::vector<HistoryEntry> history_;
    void undo_from(std::size_t index);
};

} // namespace fourpchess
