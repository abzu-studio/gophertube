package main

import (
	"context"
	"fmt"
	"os"

	"github.com/krishnassh/gophertube/internal/cli"
	"github.com/krishnassh/gophertube/internal/services"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "__thumbnail" {
		fmt.Print(services.PreviewThumbnail(os.Args[2]))
		return
	}
	if cli.RunSuggest(os.Args) {
		return
	}
	gophertube := cli.New()
	if err := gophertube.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
