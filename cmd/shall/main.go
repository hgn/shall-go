package main

import (
	"os"

	"github.com/hgn/shall-go/internal/cli"
	"github.com/hgn/shall-go/internal/gitx"
)

func main() {
	gitx.HandleSignals()
	app := cli.NewApp()
	code := app.Run(os.Args[1:])
	gitx.SettleSignals() // a Ctrl-C from before the end still ends the program as such
	os.Exit(code)
}
