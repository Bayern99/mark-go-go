package main

import (
	"fmt"
	"os"

	"github.com/Bayern99/mark-go-go/internal/appsign"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: sign-macos <app bundle>")
		os.Exit(2)
	}
	if err := appsign.SignApp(os.Args[1], appsign.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
