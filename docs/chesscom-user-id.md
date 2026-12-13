# Fetching Chess.com User IDs (`playerId`)

To download 4-player chess archive games for a specific player in [`chesscomfetchreplays.js`](../chesscomfetchreplays.js), update the `playerId` field in the `search-archive` payload:

```js
origSend.call(this, JSON.stringify({
  action: 'search-archive',
  data: {
    days: '0-9999',
    playerId: 113746074, // <-- replace with target user's numeric player_id
    gameType: 'ffa',
    gameNr: '',
    ratingType: '4player',
    queryId: Date.now()
  },
  windowId
}));
```

## Method 1: Chess.com Public API (Fastest)

Query the public player endpoint with the player's username (lowercase):

```bash
curl -s https://api.chess.com/pub/player/<username> | jq .player_id
```

Or open `https://api.chess.com/pub/player/<username>` directly in your browser and copy the `"player_id"` value from the JSON response.

## Method 2: From `archive_game` Payloads

If you already have a game JSON from `chess.com/variants/4-player-chess` (for example, from an `archive_game` WebSocket message), each seat's numeric ID is included alongside their username:

- `uid1` / `username1` (Red)
- `uid2` / `username2` (Blue)
- `uid3` / `username3` (Yellow)
- `uid4` / `username4` (Green)
