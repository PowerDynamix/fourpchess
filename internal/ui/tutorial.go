package ui

import (
	"fmt"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/game"
)

type tutorialPage int

const (
	tutorialSeats tutorialPage = iota
	tutorialMove
	tutorialPawns
	tutorialCheck
	tutorialFFA
	tutorialTeams
	tutorialPractice
	tutorialPieces
	tutorialSpecial
)

var tutorialLessons = [...]struct {
	title      string
	paragraphs []string
}{
	tutorialSeats: {
		"Find your seat",
		[]string{
			"Each player starts on one arm of a 14 by 14 board. The four 3 by 3 corners are cut out.",
			"Red moves first, followed clockwise by Blue, Yellow, and Green. Then play returns to Red. Eliminated seats are skipped.",
			"In a match, the sidebar names the active seat and outlines its card. Each card shows its own clock. In a timed match, the active player loses their seat in Free-for-All or the match in Teams if their time runs out.",
		},
	},
	tutorialMove: {
		"Make your first move",
		[]string{
			"In a match, click one of your pieces and then its destination. You can also drag the piece there.",
			"A dot marks an empty square you can move to. A ring marks a piece you can capture.",
			"Try the example. Click the highlighted red pawn, then click either dot. Use Undo Move to try the other one.",
		},
	},
	tutorialPawns: {
		"Follow your pawns",
		[]string{
			"In the Red view shown here, Red moves up, Blue right, Yellow down, and Green left. Pawns move straight into empty squares and capture one square diagonally forward.",
			"A pawn can move two squares from its starting row or column if both squares are empty.",
			"Cross the middle of the board to promote. When the promotion picker opens, choose a queen, rook, bishop, or knight.",
		},
	},
	tutorialCheck: {
		"Protect your king",
		[]string{
			"The blue rook attacks the red king along the highlighted line. On Red's turn, the king can step to a dotted square. You can also escape check by blocking the attack or taking the attacker when a legal move allows it.",
			"Checkmate means you are in check with no legal escape. Stalemate means you have no legal move and your king is safe.",
			"Other players may move before the checked player. An opponent can capture an exposed king in that gap, and the game treats it like checkmate.",
		},
	},
	tutorialFFA: {
		"Play Free-for-All",
		[]string{
			"Captures earn 1 point for a pawn or promoted piece, 3 for a knight, 5 for a bishop or rook, and 9 for a queen.",
			fmt.Sprintf("Checkmate and stalemate eliminate a seat. Checkmate gives %d points to the attacker, shared if several give check. Stalemate gives %d to the last mover.", game.CheckmateBonus, game.StalemateBonus),
			"Eliminated pieces turn gray, block paths, and are worth zero points.",
			"Highest score wins. Active players beat eliminated players on tied scores. A remaining tie is a draw.",
		},
	},
	tutorialTeams: {
		"Play Teams",
		[]string{
			"Partners sit opposite each other. Red and Yellow face Blue and Green. Turns still go clockwise.",
			"You can defend your partner's pieces and block an attack on their king. Your moves use your own pieces, and you can only capture opposing pieces.",
			"Checkmating either opponent wins the match for both partners. A stalemate ends the match in a draw.",
		},
	},
	tutorialPractice: {
		"Try a first match",
		[]string{
			"1. In the lobby, choose Free-for-All and select Untimed under Time Control.",
			"2. Set Red to Human (Local) and the other three seats to Bot. Click a seat's button to cycle through the available choices.",
			"3. Select Start Match. Move a red pawn and watch Blue, Yellow, and Green take their turns.",
			"Undo Move takes back one move, including a bot's move. You can rehearse undoing and retrying your own move in the Make your first move lesson.",
			"Open How to Play or press F1 anytime during the match to pause play while you read.",
		},
	},
	tutorialPieces: {
		"Piece movement",
		[]string{
			"Pawn. Moves forward into an empty square and captures diagonally forward. See Follow your pawns for each seat's direction.",
			"Knight. Moves two squares in one direction and one at a right angle. It can jump over pieces.",
			"Bishop. Slides along a diagonal until blocked.",
			"Rook. Slides along a row or column until blocked.",
			"Queen. Slides along rows, columns, and diagonals until blocked.",
			"King. Moves one square in any direction to a square where it is safe.",
		},
	},
	tutorialSpecial: {
		"Special moves",
		[]string{
			"Castling moves the king two squares toward a rook and brings the rook to the other side of the king. The king and that rook must still be on their original squares and have never moved. The path between them must be clear. The king must start, cross, and finish on safe squares.",
			"En passant is a pawn capture. If an opposing pawn moves two squares and the square it skipped is diagonally forward from your pawn, you can move to that skipped square and take the pawn. The opportunity expires when the opposing pawn's owner gets another turn.",
		},
	},
}

type tutorialState struct {
	open     bool
	page     tutorialPage
	practice *game.Session
	selected bool
}

var tutorialFirstPawn = game.Coord{Row: 12, Col: 7}

func (a *App) openTutorial() {
	a.tutorial.open = true
	a.dragging = false
	a.rightDragging = false
	if a.tutorial.practice == nil {
		a.tutorial.practice = game.NewSession(game.ModeFFA, game.TimeUntimed())
	}
	rl.SetExitKey(rl.KeyNull)
}

func (a *App) closeTutorial() {
	a.tutorial.open = false
	rl.SetExitKey(rl.KeyEscape)
}

func (a *App) updateAndDrawTutorial() {
	t := &a.tutorial
	if rl.IsKeyPressed(rl.KeyEscape) {
		a.closeTutorial()
		return
	}
	if rl.IsKeyPressed(rl.KeyUp) && t.page > tutorialSeats {
		t.page--
	}
	if rl.IsKeyPressed(rl.KeyDown) && int(t.page)+1 < len(tutorialLessons) {
		t.page++
	}

	rl.BeginDrawing()
	defer rl.EndDrawing()
	rl.ClearBackground(rl.Color{R: 24, G: 26, B: 32, A: 255})

	const panelW, panelH = 1120, 702
	x, y := (a.width-panelW)/2, (a.height-panelH)/2
	panel := rl.Rectangle{X: float32(x), Y: float32(y), Width: panelW, Height: panelH}
	rl.DrawRectangleRounded(panel, 0.05, 8, rl.Color{R: 34, G: 38, B: 46, A: 255})
	rl.DrawText("How to Play", x+30, y+26, 32, rl.RayWhite)
	rl.DrawRectangle(x+30, y+78, panelW-60, 1, rl.Color{R: 65, G: 73, B: 89, A: 255})

	button := rl.Color{R: 49, G: 56, B: 68, A: 255}
	hover := rl.Color{R: 66, G: 76, B: 92, A: 255}
	active := rl.Color{R: 49, G: 93, B: 147, A: 255}
	muted := rl.Color{R: 198, G: 207, B: 220, A: 255}

	closeLabel := "Back to Lobby"
	if a.screen == screenPlay {
		closeLabel = "Resume Match"
	}
	if drawButton(rl.Rectangle{X: float32(x + panelW - 192), Y: float32(y + 24), Width: 162, Height: 38}, closeLabel, button, hover, rl.RayWhite, 17) {
		a.closeTutorial()
		return
	}

	navY := y + 102
	for page, lesson := range tutorialLessons {
		if tutorialPage(page) == tutorialPieces {
			rl.DrawText("Reference", x+32, navY+5, 15, muted)
			navY += 28
		}
		bg := button
		if t.page == tutorialPage(page) {
			bg = active
		}
		if drawButton(rl.Rectangle{X: float32(x + 30), Y: float32(navY), Width: 208, Height: 40}, lesson.title, bg, hover, rl.RayWhite, 17) {
			t.page = tutorialPage(page)
		}
		navY += 48
	}

	contentX := x + 276
	rl.DrawText(tutorialLessons[t.page].title, contentX, y+104, 30, rl.RayWhite)
	bodyWidth := int32(700)
	if t.page <= tutorialTeams {
		bodyWidth = 354
	}
	textY := y + 158
	for _, paragraph := range tutorialLessons[t.page].paragraphs {
		textY = drawTutorialParagraph(paragraph, contentX, textY, bodyWidth, muted) + 17
	}

	diagram := boardLayout{startX: float32(x + 676), startY: float32(y + 157), cell: 28}
	switch t.page {
	case tutorialSeats, tutorialTeams:
		a.drawTutorialSeats(diagram)
	case tutorialMove:
		a.drawTutorialPractice(diagram, button, hover, muted)
	case tutorialPawns:
		a.drawTutorialPawns(diagram, muted)
	case tutorialCheck:
		a.drawTutorialCheck(diagram, muted)
	case tutorialFFA:
		a.drawTutorialCaptures(diagram, muted)
	}
	if a.screen == screenPlay {
		rl.DrawText("Match paused", x+30, y+654, 16, muted)
	}
}

func drawTutorialParagraph(paragraph string, x, y, width int32, color rl.Color) int32 {
	const fontSize, lineHeight = 20, 28
	line := ""
	for _, word := range strings.Fields(paragraph) {
		candidate := word
		if line != "" {
			candidate = line + " " + word
			if rl.MeasureText(candidate, fontSize) > width {
				rl.DrawText(line, x, y, fontSize, color)
				y += lineHeight
				candidate = word
			}
		}
		line = candidate
	}
	rl.DrawText(line, x, y, fontSize, color)
	return y + lineHeight
}
