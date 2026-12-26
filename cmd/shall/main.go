package main

import (
	"os"

	"github.com/hgn/shall-go/internal/cli"
)

func main() {
	app := cli.NewApp()
	os.Exit(app.Run(os.Args[1:]))
}
