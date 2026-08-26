package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	"github.com/go-telegram/bot"
)

func main() {
	if err := loadEnv(".env"); err != nil {
		log.Fatalln(err)
	}
	if os.Getenv("TOKEN") == "" {
		log.Fatalln("no TOKEN (set it in .env)")
	}

	if err := sqlInit(); err != nil {
		log.Fatalln(err)
	}
	defer sqlClose()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	b, err := bot.New(os.Getenv("TOKEN"), bot.WithDefaultHandler(handlerHelp))
	if err != nil {
		log.Fatalln(err)
	}

	b.RegisterHandler(bot.HandlerTypeMessageText, "start", bot.MatchTypeCommandStartOnly, handlerStart)
	b.RegisterHandler(bot.HandlerTypeMessageText, "stop", bot.MatchTypeCommandStartOnly, handlerStop)
	b.RegisterHandler(bot.HandlerTypeMessageText, "list", bot.MatchTypeCommandStartOnly, handlerList)
	b.RegisterHandler(bot.HandlerTypeMessageText, "status", bot.MatchTypeCommandStartOnly, handlerStatus)
	b.RegisterHandler(bot.HandlerTypeMessageText, "add", bot.MatchTypeCommandStartOnly, handlerAdd)
	b.RegisterHandler(bot.HandlerTypeMessageText, "del", bot.MatchTypeCommandStartOnly, handlerDel)
	b.RegisterHandler(bot.HandlerTypeMessageText, "import", bot.MatchTypeCommandStartOnly, handlerImport)
	b.RegisterHandler(bot.HandlerTypeMessageText, "export", bot.MatchTypeCommandStartOnly, handlerExport)
	b.RegisterHandler(bot.HandlerTypeMessageText, "cancel", bot.MatchTypeCommandStartOnly, handlerCancel)

	startMonitor(ctx, b)
	startScheduler(ctx, b)

	log.Println("[APP] bot served")

	b.Start(ctx)
}
