package main

import (
	"fourpchess/internal/game"
	"fourpchess/internal/ui"
)

func main() {
	g := game.NewGame(game.ModeFFA)
	app := ui.NewApp(g)
	app.Run()
}
