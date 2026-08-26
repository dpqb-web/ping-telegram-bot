package main

import (
	"context"
	"log"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func handlerStart(ctx context.Context, b *bot.Bot, update *models.Update) {
	ID := update.Message.Chat.ID

	stateMx.Lock()
	delete(addPending, ID)
	delete(importPending, ID)
	stateMx.Unlock()

	if err := addSession(ID); err != nil {
		log.Printf("[SESSION] add %d: %v", ID, err)
	}
	log.Println("[SESSION]", ID, "registered")
	reply(ctx, b, ID, "hello, sesi dimulai.")
}

func handlerStop(ctx context.Context, b *bot.Bot, update *models.Update) {
	ID := update.Message.Chat.ID

	if err := delSession(ID); err != nil {
		log.Printf("[SESSION] del %d: %v", ID, err)
	}
	log.Println("[SESSION]", ID, "removed")
	reply(ctx, b, ID, "bye, sesi dihentikan.")
}
