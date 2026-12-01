package main

import (
	"context"
	"fmt"
	"os"

	"github.com/alvin999/cliptonum/internal/app"
	"github.com/alvin999/cliptonum/internal/clipboard"
)

func main() {
	provider, err := clipboard.NewProvider()
	if err != nil {
		fmt.Fprintf(os.Stderr, "剪貼簿功能無法使用或初始化失敗: %v\n", err)
		os.Exit(1)
	}

	if err := app.Run(context.Background(), os.Args[1:], provider, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}
