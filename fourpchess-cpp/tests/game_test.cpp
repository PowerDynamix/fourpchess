#include "game.hpp"
#include "session.hpp"

#include <algorithm>
#include <iostream>
#include <stdexcept>

namespace {

using namespace fourpchess;
using enum Player;
using enum PieceType;
using namespace std::chrono_literals;

void expect(bool condition, std::string_view message)
{
    if (!condition) {
        throw std::runtime_error(std::string{message});
    }
}

void play(Game& game, Move move)
{
    expect(game.make_move(move) == MoveResult::Played, "expected legal move " + move.algebraic());
}

bool contains_move(const std::vector<Move>& moves, Move move)
{
    return std::ranges::find(moves, move) != moves.end();
}

Game kings_only(Mode mode = Mode::FFA)
{
    Game game;
    game.mode = mode;
    game.piece_at({13, 7}) = {King, Red};
    game.piece_at({7, 0}) = {King, Blue};
    game.piece_at({0, 6}) = {King, Yellow};
    game.piece_at({6, 13}) = {King, Green};
    return game;
}

void starting_position()
{
    auto game = Game::starting(Mode::FFA);
    std::array<int, player_count> pieces{};
    int squares = 0;
    for (int row = 0; row < board_size; ++row) {
        for (int col = 0; col < board_size; ++col) {
            const bool valid = is_valid_square({row, col});
            squares += valid;
            const auto piece = game.piece_at({row, col});
            if (!piece.empty()) {
                expect(valid, "starting piece outside cross board");
                ++pieces[seat(piece.owner)];
            }
        }
    }
    expect(squares == playable_squares, "expected 160 playable squares");
    for (auto player : players) {
        expect(pieces[seat(player)] == 16, "expected 16 starting pieces per seat");
        expect(game.legal_moves_for(player).size() == 20, "expected 20 opening moves per seat");
    }
    const auto hash = game.state_hash();
    expect(game.make_move({{-1, 3}, {11, 3}}) == MoveResult::Illegal, "off-board move accepted");
    expect(game.state_hash() == hash && game.ply == 0, "invalid move changed position");
    expect(Move{{7, 6}, {6, 6}, Queen}.algebraic() == "g7-g8=Q", "wrong coordinate notation");
}

void pawn_rules()
{
    constexpr std::array<Move, player_count> steps{{
        {{7, 6}, {6, 6}}, {{6, 6}, {6, 7}}, {{6, 7}, {7, 7}}, {{7, 7}, {7, 6}},
    }};
    for (auto player : players) {
        auto game = kings_only();
        game.turn = player;
        auto move = steps[seat(player)];
        game.piece_at(move.from) = {Pawn, player};
        const auto legal = game.legal_moves();
        expect(!contains_move(legal, move), "promotion needs a piece choice");
        for (auto piece : {Queen, Rook, Bishop, Knight}) {
            move.promotion = piece;
            expect(contains_move(legal, move), "promotion choice missing");
        }
        play(game, move);
        expect(game.piece_at(move.to) == Piece{Knight, player, true}, "underpromotion missing from board");
        expect(game.piece_at(move.to).point_value() == 1, "promoted piece should be worth one point");
    }

    auto game = Game::starting(Mode::FFA);
    game.piece_at({10, 4}) = {Pawn, Yellow};
    play(game, {{12, 3}, {10, 3}});
    play(game, {{5, 1}, {5, 3}});
    expect(game.en_passant[seat(Red)] && game.en_passant[seat(Blue)], "expected two simultaneous targets");
    play(game, {{10, 4}, {11, 3}, Queen});
    expect(game.piece_at({10, 3}).empty() && game.scores[seat(Yellow)] == 1, "en passant failed");
    expect(game.piece_at({11, 3}) == Piece{Queen, Yellow, true}, "en passant promotion failed");
    expect(!game.en_passant[seat(Red)] && game.en_passant[seat(Blue)], "wrong en passant target cleared");

    game = Game::starting(Mode::Teams);
    game.piece_at({10, 4}) = {Pawn, Yellow};
    play(game, {{12, 3}, {10, 3}});
    play(game, {{5, 1}, {5, 3}});
    expect(!contains_move(game.legal_moves(), {{10, 4}, {11, 3}, Queen}), "allied en passant should be illegal");
    play(game, {{1, 4}, {2, 4}});
    play(game, {{4, 12}, {4, 11}});
    expect(!game.en_passant[seat(Red)], "en passant must expire when the victim's turn returns");
}

void castling()
{
    constexpr std::array<std::array<Coord, 5>, player_count> clear{{
        {{{13, 4}, {13, 5}, {13, 6}, {13, 8}, {13, 9}}},
        {{{4, 0}, {5, 0}, {6, 0}, {8, 0}, {9, 0}}},
        {{{0, 9}, {0, 8}, {0, 7}, {0, 5}, {0, 4}}},
        {{{9, 13}, {8, 13}, {7, 13}, {5, 13}, {4, 13}}},
    }};
    for (auto player : players) {
        auto game = Game::starting(Mode::FFA);
        game.turn = player;
        const auto& squares = clear[seat(player)];
        for (auto square : squares) {
            game.piece_at(square) = {};
        }
        const auto king = *game.find_king(player);
        auto long_castle = game;
        play(long_castle, {king, squares[1]});
        expect(long_castle.piece_at(squares[2]) == Piece{Rook, player}, "queenside rook did not move");
        play(game, {king, squares[4]});
        expect(game.piece_at(squares[3]) == Piece{Rook, player}, "kingside rook did not move");
        expect(!game.castling[seat(player)][0] && !game.castling[seat(player)][1], "castling rights remained");
    }

    auto attacked = Game::starting(Mode::FFA);
    attacked.piece_at({13, 8}) = {};
    attacked.piece_at({13, 9}) = {};
    attacked.piece_at({11, 7}) = {Knight, Blue};
    expect(!attacked.in_check(Red), "castling test should begin outside check");
    expect(!contains_move(attacked.legal_moves(), {{13, 7}, {13, 9}}), "castled through an attacked square");
}

void outcomes()
{
    auto game = kings_only();
    game.piece_at({7, 0}) = {};
    game.piece_at({3, 0}) = {King, Blue};
    game.piece_at({4, 5}) = {Rook, Red};
    game.piece_at({5, 3}) = {Bishop, Red};
    game.piece_at({4, 1}) = {Rook, Red};
    game.piece_at({6, 3}) = {Bishop, Yellow};
    play(game, {{4, 1}, {3, 1}});
    expect(game.eliminated[seat(Blue)] && game.turn == Yellow, "FFA mate should eliminate and skip Blue");
    expect(game.score_breakdown[seat(Red)].checkmate == checkmate_bonus / 2, "Red should split the mate bonus");
    expect(game.score_breakdown[seat(Yellow)].checkmate == checkmate_bonus / 2, "Yellow should split the mate bonus");

    for (auto mode : {Mode::FFA, Mode::Teams}) {
        game = kings_only(mode);
        game.piece_at({7, 0}) = {};
        game.piece_at({0, 3}) = {King, Blue};
        game.piece_at({2, 5}) = {Queen, Red};
        game.piece_at({2, 4}) = {Rook, Blue};
        play(game, {{2, 5}, {2, 4}});
        if (mode == Mode::FFA) {
            expect(game.scores[seat(Red)] == 25, "capture and stalemate scores should combine");
            expect(game.score_breakdown[seat(Red)].captures == 5, "missing capture credit");
            expect(game.score_breakdown[seat(Red)].stalemate == 20, "missing stalemate credit");
        } else {
            expect(game.game_over && game.is_draw, "Teams stalemate should draw");
        }
    }

    game = kings_only(Mode::Teams);
    game.piece_at({7, 4}) = {Rook, Red};
    game.piece_at({7, 5}) = {Pawn, Yellow};
    expect(!contains_move(game.legal_moves(), {{7, 4}, {7, 5}}), "Teams friendly fire allowed");
    play(game, {{7, 4}, {7, 0}});
    expect(game.game_over && game.has_winner && game.winner_team == 0, "Teams king capture should end the match");

    game = Game::starting(Mode::FFA);
    game.resign(Red);
    expect(game.resigned[seat(Red)] && !game.eliminated[seat(Red)], "FFA resignation should keep the king active");
    play(game, {{13, 7}, {12, 7}});
    expect(game.scores[seat(Red)] == 0, "gray capture should award zero points");

    game = Game::starting(Mode::FFA);
    game.eliminated[seat(Yellow)] = game.eliminated[seat(Green)] = true;
    game.scores[seat(Red)] = 75;
    game.scores[seat(Blue)] = 40;
    expect(game.can_resign_to_win(Red), "Red should be able to claim by resigning");
    game.resign(Red);
    expect(game.game_over && game.has_winner && game.winner == Red, "FFA win claim should use points");
}

void draws()
{
    constexpr std::array<Move, player_count> cycle{{
        {{13, 4}, {11, 5}}, {{4, 0}, {5, 2}}, {{0, 9}, {2, 8}}, {{9, 13}, {8, 11}},
    }};
    auto game = Game::starting(Mode::FFA);
    for (int rep = 0; rep < 2; ++rep) {
        for (auto move : cycle) {
            play(game, move);
        }
        for (auto move : cycle) {
            play(game, {move.to, move.from});
        }
    }
    expect(game.game_over && game.is_draw && game.ply == 16, "threefold repetition should draw");

    game = Game::starting(Mode::Teams);
    game.half_move_clock = 199;
    play(game, cycle.front());
    expect(game.game_over && game.is_draw, "200-ply limit should draw in Teams");
    game = kings_only(Mode::Teams);
    play(game, {{13, 7}, {12, 7}});
    expect(game.game_over && game.is_draw, "insufficient material should draw in Teams");
    game = kings_only(Mode::Teams);
    game.disable_auto_draw = true;
    game.half_move_clock = 199;
    play(game, {{13, 7}, {12, 7}});
    expect(!game.game_over && game.turn == Blue, "legacy replay should bypass automatic draws");
}

void clocks_and_undo()
{
    const auto increment = TimeControl::parse(" 1+5 ");
    const auto delay = TimeControl::parse("1+5D");
    expect(increment && increment->initial == 1min && increment->increment == 5s, "wrong increment control");
    expect(delay && delay->delay == 5s && delay->to_string() == "1+5d", "wrong simple delay control");
    const auto untimed = TimeControl::parse(" UnTiMeD ");
    expect(untimed && untimed->untimed, "untimed control failed to parse");
    expect(!TimeControl::parse("1++5") && !TimeControl::parse("-1+5") && !TimeControl::parse("1+5ms"),
           "invalid time control accepted");

    Session session{Mode::FFA, *increment};
    const auto initial_hash = session.game.state_hash();
    expect(!session.clock.tick(3500ms, session.game), "Red should still have time");
    expect(session.play_move({{12, 6}, {10, 6}}) == MoveResult::Played, "first session move failed");
    expect(session.clock.remaining[seat(Red)] == 61500ms, "Red's increment was not applied");
    expect(session.play_move({{6, 1}, {6, 3}}) == MoveResult::Played, "second session move failed");
    expect(session.undo_turn(Red), "solo undo failed");
    expect(session.game.state_hash() == initial_hash && session.game.ply == 0 && session.history().empty(),
           "undo failed to restore game and history");
    expect(session.clock.remaining[seat(Red)] == 56500ms, "undo failed to restore pre-move clock");

    Session delayed{Mode::Teams, *delay};
    expect(!delayed.clock.tick(5200ms, delayed.game), "Red should survive the delay");
    expect(delayed.clock.remaining[seat(Red)] == 59800ms, "initial delay was charged to main clock");
    expect(delayed.play_move({{12, 6}, {10, 6}}) == MoveResult::Played, "delayed session move failed");
    expect(delayed.clock.delay_remaining == 5s, "delay did not reset for next player");
    expect(delayed.undo() && delayed.clock.delay_remaining == 0ns, "undo did not restore elapsed delay");
    delayed.resign(Red);
    expect(delayed.game.winner_team == 1 && !delayed.clock.running, "Teams resignation did not stop clock");
    expect(delayed.undo() && !delayed.game.game_over && delayed.clock.running, "undo resignation failed");
    expect(delayed.clock.tick(59800ms, delayed.game) == Red, "Red should flag at zero");
    expect(delayed.game.game_over && delayed.game.winner_team == 1, "Teams timeout should end the match");
}

std::uint64_t play_seeded_game(Mode mode, std::uint32_t rng)
{
    auto game = Game::starting(mode);
    std::uint64_t digest = 14695981039346656037ull;
    const auto mix = [&](std::uint64_t value) { digest = (digest ^ value) * 1099511628211ull; };
    const auto mix_state = [&] {
        mix(game.state_hash());
        mix(game.ply);
        mix(game.half_move_clock);
        mix(game.winner_team + 1);
        mix(seat(game.winner));
        mix(game.game_over);
        mix(game.is_draw);
        mix(game.has_winner);
        for (auto player : players) {
            const auto index = seat(player);
            mix(game.scores[index]);
            mix(game.score_breakdown[index].captures);
            mix(game.score_breakdown[index].checkmate);
            mix(game.score_breakdown[index].stalemate);
        }
    };

    mix_state();
    while (!game.game_over && game.ply < 240) {
        const auto moves = game.legal_moves();
        expect(!moves.empty(), "seeded game reached a turn without legal moves");
        mix(moves.size());
        for (const auto& move : moves) {
            mix(move.from.row);
            mix(move.from.col);
            mix(move.to.row);
            mix(move.to.col);
            mix(static_cast<std::uint64_t>(move.promotion));
        }
        rng = rng * 1664525u + 1013904223u;
        play(game, moves[rng % moves.size()]);
        mix_state();
    }
    if (!game.game_over) {
        game.adjudicate();
        mix_state();
    }
    return digest;
}

void go_parity()
{
    struct ReferenceGame {
        Mode mode;
        std::uint32_t seed;
        std::uint64_t digest;
    };
    // Generated with the Go rules engine using the same PRNG, move order, and ply limit.
    constexpr ReferenceGame reference[] = {
        {Mode::FFA, 1, 0x384c309ca9418f39ull},
        {Mode::FFA, 42, 0x7c6c7829b8931402ull},
        {Mode::FFA, 20261217, 0xaf164007569beb4aull},
        {Mode::Teams, 1, 0xeba87a721d25e8deull},
        {Mode::Teams, 42, 0x08846f70dfb29eecull},
        {Mode::Teams, 20261217, 0x46253d17b0c233e3ull},
    };
    for (const auto& game : reference) {
        const auto actual = play_seeded_game(game.mode, game.seed);
        if (actual != game.digest) {
            std::cerr << "seed " << game.seed << ", mode " << static_cast<int>(game.mode)
                      << ": expected " << std::hex << game.digest << ", got " << actual << '\n';
            throw std::runtime_error("seeded game differs from the Go reference");
        }
    }
}

} // namespace

int main()
{
    try {
        starting_position();
        pawn_rules();
        castling();
        outcomes();
        draws();
        clocks_and_undo();
        go_parity();
    } catch (const std::exception& error) {
        std::cerr << error.what() << '\n';
        return 1;
    }
    std::cout << "C++ game and session tests passed, including six Go parity games\n";
}
