package main

import (
	"fmt"
	"os"
)

const help = `CloudLeak — read-only AWS resource review

Usage: cloudleak --help

Scanning is not yet available.`

func main() {
	if len(os.Args) == 1 || (len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "-h")) {
		fmt.Println(help)
		return
	}
	fmt.Fprintln(os.Stderr, "Unsupported arguments. Run cloudleak --help.")
	os.Exit(1)
}
