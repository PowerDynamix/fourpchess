# LAN and direct-IP multiplayer

One copy of the game hosts a TCP lobby. Everyone else connects to the host's address and port. The host runs the game clock, validates moves, and plays the bot seats. Use the same build on each machine for a match. [Host and client implementation](../internal/netplay/netplay.go)

## Host a match

1. Select a time control in the main lobby. The host uses that control and the host's **Disable Timers** setting, if enabled.
2. Select **LAN / Online** and enter a display name. Under **Host a Match**, choose **Free-for-All** or **Teams (2v2)** and leave **Listen Port** at `4444` or choose another available TCP port.
3. Click **Host Lobby**. Share the address and port displayed in the host lobby with the group. Keep the host window open throughout the match.
4. Use **Set Bot** to fill a seat with Greedy Capture or **Make Open** to free a bot seat for a human. Once players have joined, click **Start Online Match**. Any seats still open at startup become Greedy Capture bots.

![LAN setup screen with the host port, mode selection, and join address field](screenshots/lan-setup.png)

## Join, choose a seat, or spectate

1. In **LAN / Online**, enter a display name. Under **Join a Match**, enter the host's `address:port` in **Host IP:Port** and click **Join Lobby**. For example, if the host shares `192.168.1.20` and port `4444`, enter `192.168.1.20:4444`. Use `127.0.0.1:4444` when running a second window on the host computer with that port.
2. Before the game starts, the lobby initially gives you the first open seat. Click **Claim** beside another open seat to switch. Click **Spectate** to release your seat and stay in the lobby as a viewer.
3. Joining after the match has started opens the current game as a spectator. Ask the host to open a fresh lobby if you want to take a seat in the next game.

![Connected lobby showing two human seats, two bot seats, and one spectator](screenshots/lan-lobby.png)

## During and after the match

- The match opens with your seat at the bottom when you have a seat. Use **Change View** to rotate it. Click or drag pieces on your turn, or queue a premove while waiting for another seat. [Premove controls](player-guide.md#queue-a-premove)
- Use **Send** or `Enter` to post a chat message. The buttons above the chat feed send quick pings to the lobby.
- At the result screen, select **Rematch** to vote. A fresh game starts when every seated human has voted. Bots and spectators are outside the vote count. Choose **Review Game** to leave the match and analyze it locally, or **Lobby** to leave the connection.

![LAN match with the move list, quick pings, live chat, and the host-synchronized clocks](screenshots/lan-match.png)

## Connection problems

| What you see | What to check |
| --- | --- |
| **Host error** immediately after clicking Host Lobby | Confirm the port is a valid unused TCP port. For example, try `4445` and share the new port with everyone. |
| **Join error**, connection refused, or a timeout | Confirm the host has opened the lobby and the address and port match. On another computer use the host's reachable LAN address. On the same computer use `127.0.0.1`. |
| Loopback works but another device cannot connect | Check that both devices can reach one another on the same network. Try the same Wi-Fi or wired network and check whether host firewall rules allow inbound connections on the game's TCP port. |
| A disconnected player cannot get their seat back | A seat can be reclaimed while the lobby is open. After a match starts, a new connection arrives as a spectator. Start a new lobby if players need to claim seats again. |
| A rematch vote stalls after a player leaves | Rematch votes count the human seats assigned to the current match. Return to the lobby and host a new game with the players who are still present. |

If hosting stops, reopen the lobby on the host and reconnect from each client. [Hosting controls](../internal/ui/netplay.go) · [Seat assignment and rematches](../internal/netplay/netplay.go)
