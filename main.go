package main

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/hangone/WeBan/internal/app"
	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/server"
)

//go:embed config.example.toml
var configExample string

//go:embed answer/answer.json
var bundledAnswers string

func init() {
	assets.ConfigExample = configExample
	assets.Answers = bundledAnswers
}

func main() {
	switch os.Getenv("WB_IMAGE_MODE") {
	case "server":
		if !wantsHelp(os.Args[1:]) {
			if err := server.StartObscura(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		os.Exit(server.Main(os.Args[1:]))
	case "all":
		if !wantsHelp(os.Args[1:]) {
			if err := server.StartObscura(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		app.Main()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "server" {
		os.Exit(server.Main(os.Args[2:]))
	}
	app.Main()
}

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}
