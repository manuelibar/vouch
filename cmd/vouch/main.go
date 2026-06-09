package main

import (
	"os"

	"github.com/manuelibar/vouch/internal/cli"
)

func main() {
	if err := cli.New(os.Stdin, os.Stdout, os.Stderr).Execute(); err != nil {
		os.Exit(1)
	}
}
