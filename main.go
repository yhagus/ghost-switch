package main

import (
	"log"
	"os"

	"github.com/yhagus/ghost-switch/internal/cli"
)

var version = "dev"

func main() {
	log.SetFlags(0)
	if err := cli.Run(os.Args[1:], version); err != nil {
		log.Fatal(err)
	}
}
