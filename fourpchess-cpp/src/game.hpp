#pragma once

#include <array>
#include <bitset>
#include <cstddef>
#include <cstdint>
#include <optional>
#include <span>
#include <string>
#include <unordered_map>
#include <vector>

namespace fourpchess {

inline constexpr int board_size = 14;
inline constexpr int corner_size = 3;
inline constexpr int playable_squares = 160;
inline constexpr int checkmate_bonus = 20;
inline constexpr int stalemate_bonus = 20;

enum class Player : std::uint8_t { Red, Blue, Yellow, Green };
enum class Mode : std::uint8_t { FFA, Teams };
enum class PieceType : std::uint8_t { Empty, Pawn, Knight, Bishop, Rook, Queen, King };

inline constexpr std::array players{Player::Red, Player::Blue, Player::Yellow, Player::Green};
inline constexpr auto player_count = players.size();

constexpr std::size_t seat(Player player)
{
    return static_cast<std::size_t>(player);
}

constexpr Player next_player(Player player)
{
    return players[(seat(player) + 1) % player_count];
}

struct Coord {
    int row{};
    int col{};

    bool operator==(const Coord&) const = default;
    [[nodiscard]] std::string algebraic() const;
};

constexpr bool is_valid_square(Coord square)
{
    const auto [row, col] = square;
    if (row < 0 || row >= board_size || col < 0 || col >= board_size) {
        return false;
    }
    const bool center_rows = row >= corner_size && row < board_size - corner_size;
    const bool center_cols = col >= corner_size && col < board_size - corner_size;
    return center_rows || center_cols;
}

struct Piece {
    PieceType type{};
    Player owner{};
    bool promoted{};

    bool operator==(const Piece&) const = default;
    [[nodiscard]] constexpr bool empty() const { return type == PieceType::Empty; }
    [[nodiscard]] int point_value() const;
};

struct Move {
    Coord from;
    Coord to;
    PieceType promotion{};

    bool operator==(const Move&) const = default;
    [[nodiscard]] std::string algebraic() const;
};

struct EnPassantTarget {
    Coord target;
    Coord pawn_square;
};

struct ScoreBreakdown {
    int captures{};
    int checkmate{};
    int stalemate{};
};

enum class MoveResult { Played, Illegal, GameOver };

class Game {
public:
    using Attackers = std::bitset<player_count>;

    Mode mode{};
    Player turn{};
    int ply{};
    std::array<std::array<Piece, board_size>, board_size> board{};
    std::array<int, player_count> scores{};
    std::array<ScoreBreakdown, player_count> score_breakdown{};
    std::array<bool, player_count> eliminated{};
    std::array<bool, player_count> resigned{};
    // Castling rights are indexed by seat and then by kingside, queenside.
    std::array<std::array<bool, 2>, player_count> castling{};
    std::array<std::optional<EnPassantTarget>, player_count> en_passant{};
    int half_move_clock{};
    std::unordered_map<std::uint64_t, int> position_counts;
    bool disable_auto_draw{};
    bool game_over{};
    bool is_draw{};
    bool has_winner{};
    Player winner{};
    int winner_team{-1};

    // A default game is an empty position for fixtures and custom boards.
    [[nodiscard]] static Game starting(Mode mode);
    // The square must be within the board array bounds.
    [[nodiscard]] Piece& piece_at(Coord square) { return board[square.row][square.col]; }
    [[nodiscard]] const Piece& piece_at(Coord square) const { return board[square.row][square.col]; }
    [[nodiscard]] std::uint64_t state_hash() const;
    [[nodiscard]] bool are_allies(Player first, Player second) const;
    [[nodiscard]] bool is_gray(Player player) const;
    [[nodiscard]] int active_player_count() const;
    [[nodiscard]] int non_resigned_active_count() const;
    [[nodiscard]] bool can_resign_to_win(Player player) const;
    [[nodiscard]] std::optional<Coord> find_king(Player player) const;
    [[nodiscard]] Attackers king_attackers(Player player) const;
    [[nodiscard]] bool is_square_attacked(Coord square, Player defender) const;
    [[nodiscard]] bool in_check(Player player) const;
    [[nodiscard]] std::vector<Move> legal_moves() const;
    [[nodiscard]] std::vector<Move> legal_moves_for(Player player) const;
    [[nodiscard]] bool has_insufficient_material() const;
    [[nodiscard]] MoveResult make_move(Move move);
    void resign(Player player);
    void handle_timeout(Player player);
    void adjudicate();

private:
    [[nodiscard]] Attackers square_attackers(Coord square, Player defender) const;
    [[nodiscard]] std::vector<Move> pseudo_legal_moves(Player player) const;
    [[nodiscard]] bool can_capture(Player mover, Piece target) const;
    void append_pawn_moves(Player player, Coord from, std::vector<Move>& moves) const;
    void append_piece_moves(Player player, Coord from, std::span<const Coord> directions,
                            int distance, std::vector<Move>& moves) const;
    void append_castling_moves(Player player, Coord from, std::vector<Move>& moves) const;
    [[nodiscard]] bool leaves_king_in_check(Player player, Move move) const;
    int apply_move_unchecked(Player player, Move move);
    void advance_turn_and_check_end(Player last_mover);
    void skip_eliminated_turn();
    void award_checkmate(Player player, int points = checkmate_bonus);
    void split_checkmate_bonus(Attackers attackers);
    void award_last_non_resigned_player();
    void finish_teams_win(Player loser);
    void finish_ffa();
};

} // namespace fourpchess
