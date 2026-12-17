#include "session.hpp"

#include <algorithm>
#include <charconv>
#include <utility>

namespace fourpchess {
namespace {

std::optional<Duration> parse_duration(std::string_view text, Duration unit)
{
    if (text.empty()) {
        return std::nullopt;
    }
    Duration::rep amount{};
    const auto end = text.data() + text.size();
    const auto [next, error] = std::from_chars(text.data(), end, amount);
    if (error != std::errc{} || next != end || amount < 0 || amount > Duration::max() / unit) {
        return std::nullopt;
    }
    return amount * unit;
}

constexpr char ascii_lower(char ch)
{
    return ch >= 'A' && ch <= 'Z' ? static_cast<char>(ch + 'a' - 'A') : ch;
}

} // namespace

std::optional<TimeControl> TimeControl::parse(std::string_view text)
{
    constexpr auto spaces = " \t\n\r\f\v";
    const auto first = text.find_first_not_of(spaces);
    if (first == std::string_view::npos) {
        return untimed_control();
    }
    text = text.substr(first, text.find_last_not_of(spaces) - first + 1);
    if (std::ranges::equal(text, std::string_view{"untimed"}, {}, ascii_lower)) {
        return untimed_control();
    }

    const auto plus = text.find('+');
    if (plus == std::string_view::npos || plus + 1 == text.size()) {
        return std::nullopt;
    }
    const auto initial = parse_duration(text.substr(0, plus), std::chrono::minutes{1});
    auto extra = text.substr(plus + 1);
    const bool simple_delay = ascii_lower(extra.back()) == 'd';
    if (simple_delay) {
        extra.remove_suffix(1);
    }
    const auto period = parse_duration(extra, std::chrono::seconds{1});
    if (!initial || !period) {
        return std::nullopt;
    }
    if (simple_delay) {
        return TimeControl{.initial = *initial, .delay = *period};
    }
    return TimeControl{.initial = *initial, .increment = *period};
}

std::string TimeControl::to_string() const
{
    using namespace std::chrono;
    if (untimed) {
        return "untimed";
    }
    const auto base = std::to_string(duration_cast<minutes>(initial).count()) + '+';
    if (delay > Duration::zero()) {
        return base + std::to_string(duration_cast<seconds>(delay).count()) + 'd';
    }
    return base + std::to_string(duration_cast<seconds>(increment).count());
}

Clock::Clock(TimeControl control)
    : control(control), delay_remaining(control.delay), running(!control.untimed)
{
    if (running) {
        remaining.fill(control.initial);
    }
}

std::optional<Player> Clock::tick(Duration elapsed, Game& game)
{
    if (control.untimed || !running || game.game_over || elapsed <= Duration::zero() || game.is_gray(game.turn)) {
        return std::nullopt;
    }
    if (delay_remaining > Duration::zero()) {
        const auto spent = std::min(delay_remaining, elapsed);
        delay_remaining -= spent;
        elapsed -= spent;
        if (elapsed == Duration::zero()) {
            return std::nullopt;
        }
    }

    const auto player = game.turn;
    auto& time_left = remaining[seat(player)];
    if (elapsed < time_left) {
        time_left -= elapsed;
        return std::nullopt;
    }
    time_left = Duration::zero();
    game.handle_timeout(player);
    if (game.game_over) {
        running = false;
    } else {
        delay_remaining = control.delay;
    }
    return player;
}

void Clock::on_move_completed(Player mover)
{
    if (control.untimed) {
        return;
    }
    auto& time_left = remaining[seat(mover)];
    time_left += std::min(control.increment, Duration::max() - time_left);
    delay_remaining = control.delay;
}

Session::Session(Mode mode, TimeControl control) : Session(Game::starting(mode), control) {}

Session::Session(Game position, TimeControl control) : game(std::move(position)), clock(control)
{
    if (game.game_over) {
        clock.running = false;
    }
}

MoveResult Session::play_move(Move move)
{
    const auto mover = game.turn;
    const auto ply = game.ply + 1;
    history_.push_back({ply, mover, move, game, clock});
    const auto result = game.make_move(move);
    if (result != MoveResult::Played) {
        history_.pop_back();
        return result;
    }
    clock.on_move_completed(mover);
    if (game.game_over) {
        clock.running = false;
    }
    return result;
}

void Session::resign(Player player)
{
    if (game.game_over || game.is_gray(player)) {
        return;
    }
    history_.push_back({game.ply, player, std::nullopt, game, clock});
    game.resign(player);
    if (game.game_over) {
        clock.running = false;
    }
}

bool Session::undo()
{
    if (history_.empty()) {
        return false;
    }
    undo_from(history_.size() - 1);
    return true;
}

bool Session::undo_turn(Player player)
{
    for (std::size_t i = history_.size(); i > 0; --i) {
        const auto& entry = history_[i - 1];
        if (entry.player == player && entry.game_before.turn == player && !entry.game_before.resigned[seat(player)]) {
            undo_from(i - 1);
            return true;
        }
    }
    return false;
}

void Session::undo_from(std::size_t index)
{
    game = std::move(history_[index].game_before);
    clock = history_[index].clock_before;
    history_.erase(history_.begin() + static_cast<std::ptrdiff_t>(index), history_.end());
}

} // namespace fourpchess
