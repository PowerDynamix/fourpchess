#include "game.hpp"

#include <algorithm>

namespace fourpchess {
namespace {

constexpr std::array<Coord, 8> knight_offsets{{
    {-2, -1}, {-2, 1}, {-1, -2}, {-1, 2}, {1, -2}, {1, 2}, {2, -1}, {2, 1},
}};
constexpr std::array<Coord, 8> king_offsets{{
    {-1, -1}, {-1, 0}, {-1, 1}, {0, -1}, {0, 1}, {1, -1}, {1, 0}, {1, 1},
}};
constexpr std::array<Coord, 4> orthogonal{{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}};
constexpr std::array<Coord, 4> diagonal{{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}}};
constexpr std::array<Coord, player_count> pawn_directions{{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}};
constexpr std::array promotions{PieceType::Queen, PieceType::Rook, PieceType::Bishop, PieceType::Knight};

constexpr Coord offset(Coord square, Coord direction, int distance = 1)
{
    return {square.row + direction.row * distance, square.col + direction.col * distance};
}

constexpr Coord rotate_from_red(Coord square, Player player)
{
    constexpr int last = board_size - 1;
    switch (player) {
    case Player::Blue: return {square.col, last - square.row};
    case Player::Yellow: return {last - square.row, last - square.col};
    case Player::Green: return {last - square.col, square.row};
    case Player::Red: return square;
    }
    return square;
}

constexpr int row_from_red(Coord square, Player player)
{
    return rotate_from_red(square, players[(player_count - seat(player)) % player_count]).row;
}

constexpr Coord pawn_diagonal(Player player, int side)
{
    const auto direction = pawn_directions[seat(player)];
    return {direction.row == 0 ? side : direction.row,
            direction.col == 0 ? side : direction.col};
}

struct CastlingMove {
    Coord king_from;
    Coord king_to;
    Coord king_pass;
    Coord rook_from;
    std::optional<Coord> outside_king_path;
};

constexpr CastlingMove castling_move(Player player, std::size_t side)
{
    constexpr int back_rank = board_size - 1;
    if (side == 0) {
        return {
            rotate_from_red({back_rank, 7}, player), rotate_from_red({back_rank, 9}, player),
            rotate_from_red({back_rank, 8}, player), rotate_from_red({back_rank, 10}, player),
            std::nullopt,
        };
    }
    return {
        rotate_from_red({back_rank, 7}, player), rotate_from_red({back_rank, 5}, player),
        rotate_from_red({back_rank, 6}, player), rotate_from_red({back_rank, 3}, player),
        rotate_from_red({back_rank, 4}, player),
    };
}

} // namespace

std::optional<Coord> Game::find_king(Player player) const
{
    for (int row = 0; row < board_size; ++row) {
        for (int col = 0; col < board_size; ++col) {
            const auto piece = board[row][col];
            if (piece.type == PieceType::King && piece.owner == player) {
                return Coord{row, col};
            }
        }
    }
    return std::nullopt;
}

Game::Attackers Game::square_attackers(Coord square, Player defender) const
{
    Attackers attackers;
    const auto hostile = [&](Piece piece) {
        return !piece.empty() && !eliminated[seat(piece.owner)] && !are_allies(defender, piece.owner) &&
               (!resigned[seat(piece.owner)] || piece.type == PieceType::King);
    };
    const auto scan_steps = [&](std::span<const Coord> directions, PieceType type) {
        for (auto direction : directions) {
            const auto from = offset(square, direction);
            if (is_valid_square(from)) {
                const auto piece = piece_at(from);
                if (piece.type == type && hostile(piece)) {
                    attackers.set(seat(piece.owner));
                }
            }
        }
    };
    const auto scan_rays = [&](std::span<const Coord> directions, PieceType type) {
        for (auto direction : directions) {
            for (auto from = offset(square, direction); is_valid_square(from); from = offset(from, direction)) {
                const auto piece = piece_at(from);
                if (piece.empty()) {
                    continue;
                }
                if ((piece.type == type || piece.type == PieceType::Queen) && hostile(piece)) {
                    attackers.set(seat(piece.owner));
                }
                break;
            }
        }
    };
    scan_steps(knight_offsets, PieceType::Knight);
    scan_steps(king_offsets, PieceType::King);
    scan_rays(orthogonal, PieceType::Rook);
    scan_rays(diagonal, PieceType::Bishop);
    for (auto player : players) {
        if (is_gray(player) || are_allies(defender, player)) {
            continue;
        }
        for (int side : {-1, 1}) {
            const auto from = offset(square, pawn_diagonal(player, side), -1);
            if (is_valid_square(from)) {
                const auto piece = piece_at(from);
                if (piece.type == PieceType::Pawn && piece.owner == player) {
                    attackers.set(seat(player));
                }
            }
        }
    }
    return attackers;
}

bool Game::is_square_attacked(Coord square, Player defender) const
{
    return is_valid_square(square) && square_attackers(square, defender).any();
}

Game::Attackers Game::king_attackers(Player player) const
{
    if (!eliminated[seat(player)]) {
        if (const auto king = find_king(player)) {
            return square_attackers(*king, player);
        }
    }
    return {};
}

bool Game::in_check(Player player) const
{
    return king_attackers(player).any();
}

std::vector<Move> Game::legal_moves() const
{
    if (game_over) {
        return {};
    }
    return legal_moves_for(turn);
}

std::vector<Move> Game::legal_moves_for(Player player) const
{
    if (eliminated[seat(player)] || !find_king(player)) {
        return {};
    }
    auto moves = pseudo_legal_moves(player);
    std::erase_if(moves, [&](Move move) { return leaves_king_in_check(player, move); });
    return moves;
}

bool Game::leaves_king_in_check(Player player, Move move) const
{
    Game simulation;
    simulation.mode = mode;
    simulation.board = board;
    simulation.eliminated = eliminated;
    simulation.resigned = resigned;
    simulation.castling = castling;
    simulation.en_passant = en_passant;
    simulation.apply_move_unchecked(player, move);
    return simulation.in_check(player);
}

std::vector<Move> Game::pseudo_legal_moves(Player player) const
{
    std::vector<Move> moves;
    for (int row = 0; row < board_size; ++row) {
        for (int col = 0; col < board_size; ++col) {
            const Coord from{row, col};
            const auto piece = piece_at(from);
            if (!is_valid_square(from) || piece.empty() || piece.owner != player) {
                continue;
            }
            if (resigned[seat(player)] && piece.type != PieceType::King) {
                continue;
            }
            switch (piece.type) {
            case PieceType::Pawn:
                append_pawn_moves(player, from, moves);
                break;
            case PieceType::Knight:
                append_piece_moves(player, from, knight_offsets, 1, moves);
                break;
            case PieceType::Bishop:
                append_piece_moves(player, from, diagonal, board_size - 1, moves);
                break;
            case PieceType::Rook:
                append_piece_moves(player, from, orthogonal, board_size - 1, moves);
                break;
            case PieceType::Queen:
                append_piece_moves(player, from, diagonal, board_size - 1, moves);
                append_piece_moves(player, from, orthogonal, board_size - 1, moves);
                break;
            case PieceType::King:
                append_piece_moves(player, from, king_offsets, 1, moves);
                if (!resigned[seat(player)]) {
                    append_castling_moves(player, from, moves);
                }
                break;
            case PieceType::Empty:
                break;
            }
        }
    }
    return moves;
}

bool Game::can_capture(Player mover, Piece target) const
{
    // A resigned king can also capture its own gray pieces.
    return !target.empty() && (eliminated[seat(target.owner)] ||
           (resigned[seat(target.owner)] && target.type != PieceType::King) ||
           !are_allies(mover, target.owner));
}

void Game::append_pawn_moves(Player player, Coord from, std::vector<Move>& moves) const
{
    const auto add_move = [&](Coord to) {
        if (row_from_red(to, player) < board_size / 2) {
            for (auto promotion : promotions) {
                moves.push_back({from, to, promotion});
            }
        } else {
            moves.push_back({from, to});
        }
    };
    const auto direction = pawn_directions[seat(player)];
    const auto single = offset(from, direction);
    if (is_valid_square(single) && piece_at(single).empty()) {
        add_move(single);
        const auto twice = offset(from, direction, 2);
        if (row_from_red(from, player) == board_size - 2 && is_valid_square(twice) && piece_at(twice).empty()) {
            moves.push_back({from, twice});
        }
    }
    for (int side : {-1, 1}) {
        const auto to = offset(from, pawn_diagonal(player, side));
        if (!is_valid_square(to)) {
            continue;
        }
        const auto target = piece_at(to);
        if (can_capture(player, target)) {
            add_move(to);
        } else if (target.empty() && std::ranges::any_of(players, [&](Player victim) {
                       const auto& ep = en_passant[seat(victim)];
                       return ep && ep->target == to && !are_allies(player, victim);
                   })) {
            add_move(to);
        }
    }
}

void Game::append_piece_moves(Player player, Coord from, std::span<const Coord> directions,
                              int distance, std::vector<Move>& moves) const
{
    for (auto direction : directions) {
        for (int step = 1; step <= distance; ++step) {
            const auto to = offset(from, direction, step);
            if (!is_valid_square(to)) {
                break;
            }
            const auto target = piece_at(to);
            if (target.empty() || can_capture(player, target)) {
                moves.push_back({from, to});
            }
            if (!target.empty()) {
                break;
            }
        }
    }
}

void Game::append_castling_moves(Player player, Coord from, std::vector<Move>& moves) const
{
    const auto& rights = castling[seat(player)];
    if ((!rights[0] && !rights[1]) || in_check(player)) {
        return;
    }
    for (std::size_t side = 0; side < rights.size(); ++side) {
        const auto castle = castling_move(player, side);
        if (!rights[side] || from != castle.king_from) {
            continue;
        }
        const auto rook = piece_at(castle.rook_from);
        if (rook.type != PieceType::Rook || rook.owner != player ||
            !piece_at(castle.king_pass).empty() || !piece_at(castle.king_to).empty() ||
            (castle.outside_king_path && !piece_at(*castle.outside_king_path).empty())) {
            continue;
        }
        if (!is_square_attacked(castle.king_pass, player) && !is_square_attacked(castle.king_to, player)) {
            moves.push_back({from, castle.king_to});
        }
    }
}

int Game::apply_move_unchecked(Player player, Move move)
{
    auto moved = piece_at(move.from);
    const auto target = piece_at(move.to);
    int points = 0;
    if (!target.empty() && !is_gray(target.owner)) {
        points = target.point_value();
    }

    const auto revoke_rook_right = [&](Player owner, Coord square) {
        auto& rights = castling[seat(owner)];
        for (std::size_t side = 0; side < rights.size(); ++side) {
            if (square == castling_move(owner, side).rook_from) {
                rights[side] = false;
            }
        }
    };
    if (target.type == PieceType::Rook) {
        revoke_rook_right(target.owner, move.to);
    }
    if (moved.type == PieceType::Pawn && target.empty()) {
        for (auto victim : players) {
            auto& ep = en_passant[seat(victim)];
            if (ep && !are_allies(player, victim) && move.to == ep->target) {
                auto& captured = piece_at(ep->pawn_square);
                if (!captured.empty() && !eliminated[seat(captured.owner)]) {
                    points = captured.point_value();
                }
                captured = {};
                ep.reset();
                break;
            }
        }
    }

    auto& rights = castling[seat(player)];
    if (moved.type == PieceType::King) {
        for (std::size_t side = 0; side < rights.size(); ++side) {
            const auto castle = castling_move(player, side);
            if (move.from == castle.king_from && move.to == castle.king_to) {
                piece_at(castle.king_pass) = piece_at(castle.rook_from);
                piece_at(castle.rook_from) = {};
                break;
            }
        }
        rights = {};
    } else if (moved.type == PieceType::Rook) {
        revoke_rook_right(player, move.from);
    }

    auto& ep = en_passant[seat(player)];
    ep.reset();
    if (moved.type == PieceType::Pawn) {
        const auto direction = pawn_directions[seat(player)];
        if (move.to == offset(move.from, direction, 2)) {
            ep = EnPassantTarget{offset(move.from, direction), move.to};
        }
        if (move.promotion != PieceType::Empty) {
            moved.type = move.promotion;
            moved.promoted = true;
        }
    }
    piece_at(move.from) = {};
    piece_at(move.to) = moved;
    return points;
}

} // namespace fourpchess
