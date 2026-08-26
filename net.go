package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/prometheus-community/pro-bing"
)

const (
	pingAttempts    = 4
	pingTimeout     = 2 * time.Second
	pingInterval    = 500 * time.Millisecond
	stateThreshold  = 4 // consecutive rounds before the state is considered changed
	monitorInterval = 60 * time.Second
)

var (
	pingFailCount = map[int64]int{}
	pingOKCount   = map[int64]int{}
)

// ping returns true when every pingAttempts round-trips succeeded.
func ping(addr string) bool {
	p, err := probing.NewPinger(addr)
	if err != nil {
		log.Printf("[PING] %s: resolve error: %v", addr, err)
		return false
	}
	p.Count = pingAttempts
	p.Timeout = pingTimeout
	p.Interval = pingInterval
	if err := p.Run(); err != nil {
		log.Printf("[PING] %s: %v", addr, err)
		return false
	}
	stats := p.Statistics()
	return stats.PacketsRecv == pingAttempts
}

// checkAllHosts pings every host once and notifies all sessions whenever a
// host flips between working and broken after stateThreshold rounds.
func checkAllHosts(ctx context.Context, b *bot.Bot) {
	hosts, err := getHosts()
	if err != nil {
		log.Printf("[MONITOR] getHosts: %v", err)
		return
	}

	for _, h := range hosts {
		ok := ping(h.Addr)

		if ok {
			pingFailCount[h.ID] = 0
			pingOKCount[h.ID]++
			if pingOKCount[h.ID] >= stateThreshold && !h.Working {
				pingOKCount[h.ID] = 0
				if err := setHostWorking(h.ID, true); err != nil {
					log.Printf("[MONITOR] setHostWorking(%d): %v", h.ID, err)
					continue
				}
				log.Printf("[MONITOR] %s (%s) back online", h.Name, h.Addr)
				notifyAll(ctx, b, fmt.Sprintf("✅ %s (%s) sudah normal kembali.", h.Name, h.Addr))
			}
			continue
		}

		pingOKCount[h.ID] = 0
		pingFailCount[h.ID]++
		if pingFailCount[h.ID] >= stateThreshold && h.Working {
			pingFailCount[h.ID] = 0
			if err := setHostWorking(h.ID, false); err != nil {
				log.Printf("[MONITOR] setHostWorking(%d): %v", h.ID, err)
				continue
			}
			log.Printf("[MONITOR] %s (%s) reported down", h.Name, h.Addr)
			notifyAll(ctx, b, fmt.Sprintf("⚠️ %s (%s) tidak merespons ping %d kali berturut-turut. Ada masalah!", h.Name, h.Addr, stateThreshold))
		}
	}
}

// notifyAll sends text to every registered session.
func notifyAll(ctx context.Context, b *bot.Bot, text string) {
	sessions, err := getSession()
	if err != nil {
		log.Printf("[NOTIFY] getSession: %v", err)
		return
	}
	for _, s := range sessions {
		if _, err := b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: s.ID,
			Text:   text,
		}); err != nil {
			log.Printf("[NOTIFY] send to %d: %v", s.ID, err)
		}
	}
}

func startMonitor(ctx context.Context, b *bot.Bot) {
	go func() {
		ticker := time.NewTicker(monitorInterval)
		defer ticker.Stop()

		log.Println("[MONITOR] started")
		checkAllHosts(ctx, b)
		for {
			select {
			case <-ctx.Done():
				log.Println("[MONITOR] stopped")
				return
			case <-ticker.C:
				checkAllHosts(ctx, b)
			}
		}
	}()
}

// startScheduler sends the faulty-host report at 08:00 and 16:00 every day.
func startScheduler(ctx context.Context, b *bot.Bot) {
	go func() {
		log.Println("[SCHEDULE] started")
		for {
			next := nextReportTime()
			select {
			case <-ctx.Done():
				log.Println("[SCHEDULE] stopped")
				return
			case <-time.After(time.Until(next)):
				reportFaulty(ctx, b)
			}
		}
	}()
}

func nextReportTime() time.Time {
	now := time.Now()
	for _, hh := range []int{8, 16} {
		next := time.Date(now.Year(), now.Month(), now.Day(), hh, 0, 0, 0, now.Location())
		if next.After(now) {
			return next
		}
	}
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 8, 0, 0, 0, now.Location())
	return next
}

// reportFaulty sends the list of faulty hosts to all sessions.
func reportFaulty(ctx context.Context, b *bot.Bot) {
	hosts, err := getHostsByWorking(false)
	if err != nil {
		log.Printf("[SCHEDULE] getHostsByWorking: %v", err)
		return
	}

	text := "📋 Laporan Router & AP\n\n"
	if len(hosts) == 0 {
		text += "✅ Tidak ada router atau AP yang bermasalah."
	} else {
		text += "⚠️ " + strings.TrimSpace(hostsMessage("Yang bermasalah:", hosts))
	}
	notifyAll(ctx, b, text)
}

func hostsMessage(title string, hosts []Host) string {
	if len(hosts) == 0 {
		return "Tidak ada."
	}
	var sb strings.Builder
	sb.WriteString(title)
	sb.WriteString("\n")
	for i, h := range hosts {
		sb.WriteString(fmt.Sprintf("%d. %s (%s) — %s\n", i+1, h.Name, h.Addr, strings.ToUpper(h.Type)))
	}
	return strings.TrimRight(sb.String(), "\n")
}
