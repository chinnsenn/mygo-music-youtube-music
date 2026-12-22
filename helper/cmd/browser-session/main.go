package main

import (
	"os"

	browsersession "github.com/chinnsenn/mygo-music-youtube-music/helper"
)

func main() { os.Exit(browsersession.Run(os.Stdin, os.Stdout)) }
