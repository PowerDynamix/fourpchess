#include "game.hpp"

#include <algorithm>

namespace fourpchess {

int Game::active_player_count() const
{
    return static_cast<int>(std::ranges::count(eliminated, false));
}

int Game::non_resigned_active_count() const
{
    return static_cast<int>(std::ranges::count_if(players, [&](Player player) { return !is_gray(player); }));
}

bool Game::can_resign_to_win(Player player) const
{
    if (game_over || mode != Mode::FFA || is_gray(player) || non_resigned_active_count() != 2) {
        return false;
    }
    return std::ranges::any_of(players, [&](Player opponent) {
        return opponent != player && !is_gray(opponent) &&
               scores[seat(player)] > scores[seat(opponent)] + checkmate_bonus;
    });
}

MoveResult Game::make_move(Move move)
{
    if (game_over) {
        return MoveResult::GameOver;
    }
    const auto legal = legal_moves();
    if (std::ranges::find(legal, move) == legal.end()) {
        return MoveResult::Illegal;
    }

    const auto mover = turn;
    const auto moved = piece_at(move.from);
    const auto target = piece_at(move.to);
    const bool captured_king = target.type == PieceType::King && !eliminated[seat(target.owner)];
    const int points = apply_move_unchecked(mover, move);
    if (mode == Mode::FFA) {
        scores[seat(mover)] += points;
        score_breakdown[seat(mover)].captures += points;
    }
    ++ply;
    if (moved.type == PieceType::Pawn || !target.empty()) {
        half_move_clock = 0;
    } else {
        ++half_move_clock;
    }

    if (captured_king) {
        const auto victim = seat(target.owner);
        eliminated[victim] = true;
        en_passant[victim].reset();
        castling[victim] = {};
        if (mode == Mode::Teams) {
            finish_teams_win(target.owner);
            return MoveResult::Played;
        }
        award_checkmate(mover);
        if (active_player_count() <= 1) {
            finish_ffa();
            return MoveResult::Played;
        }
    }

    // FFA mates take effect before an intervening seat can move.
    if (mode == Mode::FFA) {
        for (auto opponent : players) {
            if (opponent == mover || eliminated[seat(opponent)]) {
                continue;
            }
            const auto attackers = king_attackers(opponent);
            if (attackers.any() && legal_moves_for(opponent).empty()) {
                eliminated[seat(opponent)] = true;
                en_passant[seat(opponent)].reset();
                split_checkmate_bonus(attackers);
                if (active_player_count() <= 1) {
                    finish_ffa();
                    return MoveResult::Played;
                }
            }
        }
    }

    advance_turn_and_check_end(mover);
    if (!game_over && !disable_auto_draw) {
        const int occurrences = ++position_counts[state_hash()];
        if (occurrences >= 3 || half_move_clock >= 200) {
            adjudicate();
        }
    }
    return MoveResult::Played;
}

void Game::advance_turn_and_check_end(Player last_mover)
{
    auto next = last_mover;
    for (std::size_t step = 0; step < player_count; ++step) {
        next = next_player(next);
        if (eliminated[seat(next)]) {
            continue;
        }
        en_passant[seat(next)].reset();
        if (!legal_moves_for(next).empty()) {
            if (!disable_auto_draw && has_insufficient_material()) {
                adjudicate();
            } else {
                turn = next;
            }
            return;
        }

        const auto attackers = king_attackers(next);
        if (mode == Mode::Teams) {
            if (attackers.any()) {
                finish_teams_win(next);
            } else {
                adjudicate();
            }
            return;
        }

        eliminated[seat(next)] = true;
        if (attackers.any()) {
            split_checkmate_bonus(attackers);
        } else {
            scores[seat(last_mover)] += stalemate_bonus;
            score_breakdown[seat(last_mover)].stalemate += stalemate_bonus;
        }
        if (active_player_count() <= 1) {
            finish_ffa();
            return;
        }
    }
    adjudicate();
}

bool Game::has_insufficient_material() const
{
    int minors = 0;
    for (const auto& row : board) {
        for (auto piece : row) {
            if (piece.empty() || is_gray(piece.owner)) {
                continue;
            }
            switch (piece.type) {
            case PieceType::Pawn:
            case PieceType::Rook:
            case PieceType::Queen:
                return false;
            case PieceType::Bishop:
            case PieceType::Knight:
                if (++minors >= 2) {
                    return false;
                }
                break;
            default:
                break;
            }
        }
    }
    return true;
}

void Game::award_checkmate(Player player, int points)
{
    scores[seat(player)] += points;
    score_breakdown[seat(player)].checkmate += points;
}

void Game::split_checkmate_bonus(Attackers attackers)
{
    const auto share = checkmate_bonus / static_cast<int>(attackers.count());
    for (auto player : players) {
        if (attackers.test(seat(player))) {
            award_checkmate(player, share);
        }
    }
}

void Game::award_last_non_resigned_player()
{
    for (auto player : players) {
        if (!is_gray(player)) {
            award_checkmate(player);
            return;
        }
    }
}

void Game::finish_teams_win(Player loser)
{
    game_over = true;
    has_winner = true;
    winner_team = 1 - static_cast<int>(seat(loser) % 2);
}

void Game::finish_ffa()
{
    game_over = true;
    auto best = Player::Red;
    bool tie = false;
    for (auto player : {Player::Blue, Player::Yellow, Player::Green}) {
        const auto p = seat(player);
        const auto b = seat(best);
        const bool same_score = scores[p] == scores[b];
        if (scores[p] > scores[b] || (same_score && eliminated[b] && !eliminated[p])) {
            best = player;
            tie = false;
        } else if (same_score && eliminated[p] == eliminated[b]) {
            tie = true;
        }
    }
    is_draw = tie;
    has_winner = !tie;
    if (has_winner) {
        winner = best;
    }
}

void Game::adjudicate()
{
    if (game_over) {
        return;
    }
    if (mode == Mode::FFA) {
        finish_ffa();
    } else {
        game_over = true;
        is_draw = true;
    }
}

void Game::resign(Player player)
{
    if (game_over || is_gray(player)) {
        return;
    }
    const auto index = seat(player);
    resigned[index] = true;
    en_passant[index].reset();
    castling[index] = {};
    if (mode == Mode::Teams) {
        finish_teams_win(player);
    } else if (non_resigned_active_count() <= 1) {
        award_last_non_resigned_player();
        finish_ffa();
    } else if (has_insufficient_material()) {
        adjudicate();
    } else if (turn == player && legal_moves_for(player).empty()) {
        eliminated[index] = true;
        if (active_player_count() <= 1) {
            finish_ffa();
        } else {
            skip_eliminated_turn();
        }
    }
}

void Game::handle_timeout(Player player)
{
    const auto index = seat(player);
    if (game_over || eliminated[index]) {
        return;
    }
    if (!resigned[index]) {
        resign(player);
        return;
    }
    eliminated[index] = true;
    en_passant[index].reset();
    if (mode == Mode::Teams) {
        finish_teams_win(player);
    } else if (active_player_count() <= 1 || non_resigned_active_count() <= 1) {
        award_last_non_resigned_player();
        finish_ffa();
    } else if (has_insufficient_material()) {
        adjudicate();
    } else if (turn == player) {
        skip_eliminated_turn();
    }
}

void Game::skip_eliminated_turn()
{
    do {
        turn = next_player(turn);
    } while (eliminated[seat(turn)]);
}

} // namespace fourpchess
