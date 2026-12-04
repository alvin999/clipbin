package main

import (
	"context"
	"fmt"
	"os"

	"github.com/alvin999/clipbin/internal/app"
	"github.com/alvin999/clipbin/internal/clipboard"
	"github.com/alvin999/clipbin/internal/instance"
)

func main() {
	if app.ShouldFastFocus(os.Args[1:]) && instance.TryFocus("") {
		return
	}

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
