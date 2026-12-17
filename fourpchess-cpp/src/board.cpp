#include "game.hpp"

namespace fourpchess {

std::string Coord::algebraic() const
{
    return static_cast<char>('a' + col) + std::to_string(board_size - row);
}

std::string Move::algebraic() const
{
    std::string result = from.algebraic() + '-' + to.algebraic();
    if (promotion != PieceType::Empty) {
        result += '=';
        switch (promotion) {
        case PieceType::Knight: result += 'N'; break;
        case PieceType::Bishop: result += 'B'; break;
        case PieceType::Rook: result += 'R'; break;
        case PieceType::Queen: result += 'Q'; break;
        case PieceType::King: result += 'K'; break;
        default: break;
        }
    }
    return result;
}

int Piece::point_value() const
{
    if (promoted) {
        return 1;
    }
    switch (type) {
    case PieceType::Pawn: return 1;
    case PieceType::Knight: return 3;
    case PieceType::Bishop:
    case PieceType::Rook: return 5;
    case PieceType::Queen: return 9;
    default: return 0;
    }
}

Game Game::starting(Mode mode)
{
    constexpr std::array back_rank{
        PieceType::Rook, PieceType::Knight, PieceType::Bishop, PieceType::Queen,
        PieceType::King, PieceType::Bishop, PieceType::Knight, PieceType::Rook,
    };
    constexpr int last = board_size - 1;
    Game game;
    game.mode = mode;
    game.castling.fill({true, true});
    for (std::size_t i = 0; i < back_rank.size(); ++i) {
        const int square = corner_size + static_cast<int>(i);
        const auto type = back_rank[i];
        game.piece_at({last, square}) = {type, Player::Red};
        game.piece_at({last - 1, square}) = {PieceType::Pawn, Player::Red};
        game.piece_at({square, 0}) = {type, Player::Blue};
        game.piece_at({square, 1}) = {PieceType::Pawn, Player::Blue};
        game.piece_at({0, last - square}) = {type, Player::Yellow};
        game.piece_at({1, last - square}) = {PieceType::Pawn, Player::Yellow};
        game.piece_at({last - square, last}) = {type, Player::Green};
        game.piece_at({last - square, last - 1}) = {PieceType::Pawn, Player::Green};
    }
    game.position_counts.emplace(game.state_hash(), 1);
    return game;
}

std::uint64_t Game::state_hash() const
{
    // Keep the Go FNV-1a input bytes so repetition counts can travel with saves.
    std::uint64_t hash = 14695981039346656037ull;
    const auto mix = [&hash](std::uint8_t byte) {
        hash ^= byte;
        hash *= 1099511628211ull;
    };
    mix(static_cast<std::uint8_t>(mode));
    mix(static_cast<std::uint8_t>(turn));
    for (auto player : players) {
        const auto i = seat(player);
        const int flags = eliminated[i] | (resigned[i] << 1) |
                          (castling[i][0] << 2) | (castling[i][1] << 3);
        mix(static_cast<std::uint8_t>(flags));
        if (const auto& target = en_passant[i]) {
            mix(static_cast<std::uint8_t>(target->target.row));
            mix(static_cast<std::uint8_t>(target->target.col));
        } else {
            mix(255);
        }
    }
    for (const auto& row : board) {
        for (auto piece : row) {
            mix(static_cast<std::uint8_t>(piece.type));
            mix(static_cast<std::uint8_t>(piece.owner));
        }
    }
    return hash;
}

bool Game::are_allies(Player first, Player second) const
{
    return first == second || (mode == Mode::Teams && seat(first) % 2 == seat(second) % 2);
}

bool Game::is_gray(Player player) const
{
    return eliminated[seat(player)] || resigned[seat(player)];
}

} // namespace fourpchess
