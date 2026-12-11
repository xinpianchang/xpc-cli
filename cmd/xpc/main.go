// Command xpc 是新片场 CLI 入口。
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/xinpianchang/xpc-cli/internal/commands"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(commands.Run(ctx, os.Args[1:], &commands.App{}))
}
