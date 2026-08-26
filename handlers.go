package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const helpText = `
<b>Daftar perintah:</b>

/start - Mulai bot
/stop - Hentikan bot
/list [err] - Daftar router/AP yang bermasalah
/list work - Daftar router/AP yang normal
/list all - Daftar semua router/AP
/status &lt;nama&gt; - Lihat status router/AP
/add - Tambah router/AP
/del &lt;nama&gt; - Hapus router/AP
/import - Impor router/AP dari file CSV
/export - Ekspor router/AP ke file CSV
`

type addStep int

const (
	stepName addStep = iota
	stepAddr
	stepType
)

type addFlow struct {
	step addStep
	name string
	addr string
}

var (
	stateMx       sync.Mutex
	addPending    = map[int64]*addFlow{}
	importPending = map[int64]bool{}
)

func reply(ctx context.Context, b *bot.Bot, chatID int64, text string) {
	if _, err := b.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: text}); err != nil {
		log.Printf("[REPLY] send to %d: %v", chatID, err)
	}
}

func argAfter(prefix, text string) string {
	return strings.TrimSpace(strings.TrimPrefix(text, prefix))
}

// handlerHelp is the default handler: runs any pending /add or /import flow,
// otherwise it shows the list of commands.
func handlerHelp(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.Message == nil {
		return
	}
	chatID := update.Message.Chat.ID

	stateMx.Lock()
	flow := addPending[chatID]
	waitingImport := importPending[chatID]
	stateMx.Unlock()

	if flow != nil && update.Message.Text != "" {
		handleAddStep(ctx, b, update, flow)
		return
	}

	if waitingImport && update.Message.Document != nil {
		handlerImportFile(ctx, b, update)
		return
	}

	if _, err := b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:    chatID,
		Text:      helpText,
		ParseMode: models.ParseModeHTML,
	}); err != nil {
		log.Printf("[REPLY] send to %d: %v", chatID, err)
	}
}

func handlerCancel(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID

	stateMx.Lock()
	delete(addPending, chatID)
	delete(importPending, chatID)
	stateMx.Unlock()

	reply(ctx, b, chatID, "Proses dibatalkan.")
}

func handlerList(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID
	arg := strings.ToLower(argAfter("/list", update.Message.Text))

	var (
		hosts []Host
		title string
	)
	switch arg {
	case "":
		hosts, _ = getHostsByWorking(false)
		title = "⚠️ Router & AP yang bermasalah:"
	case "work":
		hosts, _ = getHostsByWorking(true)
		title = "✅ Router & AP yang normal:"
	case "all":
		hosts, _ = getHosts()
		title = "📋 Semua Router & AP:"
	default:
		reply(ctx, b, chatID, "Gunakan: /list, /list work, atau /list all")
		return
	}
	reply(ctx, b, chatID, hostsMessage(title, hosts))
}

func handlerStatus(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID
	name := argAfter("/status", update.Message.Text)
	if name == "" {
		reply(ctx, b, chatID, "Gunakan: /status <nama router/AP>")
		return
	}

	h, err := getHostByName(name)
	if err != nil {
		reply(ctx, b, chatID, fmt.Sprintf("Router/AP \"%s\" tidak ditemukan.", name))
		return
	}

	state := "✅ Normal"
	if !h.Working {
		state = "⚠️ Bermasalah"
	}
	reply(ctx, b, chatID, fmt.Sprintf(
		"Nama: %s\nAlamat: %s\nTipe: %s\nStatus: %s",
		h.Name, h.Addr, strings.ToUpper(h.Type), state,
	))
}

func handlerAdd(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID

	stateMx.Lock()
	addPending[chatID] = &addFlow{step: stepName}
	delete(importPending, chatID)
	stateMx.Unlock()

	reply(ctx, b, chatID, "Masukkan nama router/AP:\n(ketik /cancel untuk membatalkan)")
}

func handleAddStep(ctx context.Context, b *bot.Bot, update *models.Update, flow *addFlow) {
	chatID := update.Message.Chat.ID
	text := strings.TrimSpace(update.Message.Text)

	switch flow.step {
	case stepName:
		flow.name = text
		flow.step = stepAddr
		reply(ctx, b, chatID, "Masukkan alamat (IP atau domain):")
	case stepAddr:
		flow.addr = text
		flow.step = stepType
		reply(ctx, b, chatID, "Masukkan tipe (router atau ap):")
	case stepType:
		typ := strings.ToLower(text)
		if typ != "router" && typ != "ap" {
			reply(ctx, b, chatID, "Tipe harus \"router\" atau \"ap\". Coba lagi:")
			return
		}
		if _, err := getHostByName(flow.name); err == nil {
			stateMx.Lock()
			delete(addPending, chatID)
			stateMx.Unlock()
			reply(ctx, b, chatID, fmt.Sprintf("Router/AP \"%s\" sudah ada di daftar.", flow.name))
			return
		}
		if _, err := addHost(flow.addr, flow.name, typ); err != nil {
			reply(ctx, b, chatID, "Gagal menambah router/AP: "+err.Error())
			return
		}
		stateMx.Lock()
		delete(addPending, chatID)
		stateMx.Unlock()
		reply(ctx, b, chatID, fmt.Sprintf("✅ %s (%s) ditambahkan sebagai %s.", flow.name, flow.addr, strings.ToUpper(typ)))
		log.Printf("[ADD] %s (%s) as %s", flow.name, flow.addr, typ)
	}
}

func handlerDel(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID
	name := argAfter("/del", update.Message.Text)
	if name == "" {
		reply(ctx, b, chatID, "Gunakan: /del <nama router/AP>")
		return
	}

	n, err := delHostByName(name)
	if err != nil {
		reply(ctx, b, chatID, "Gagal menghapus: "+err.Error())
		return
	}
	if n == 0 {
		reply(ctx, b, chatID, fmt.Sprintf("Router/AP \"%s\" tidak ditemukan.", name))
		return
	}
	reply(ctx, b, chatID, fmt.Sprintf("🗑️ %s dihapus dari daftar.", name))
	log.Printf("[DEL] removed %s", name)
}

func handlerImport(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID

	stateMx.Lock()
	importPending[chatID] = true
	delete(addPending, chatID)
	stateMx.Unlock()

	reply(ctx, b, chatID, "Kirim file CSV dengan kolom address,name,type:\n(ketik /cancel untuk membatalkan)")
}

func handlerImportFile(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID

	file, err := b.GetFile(ctx, &bot.GetFileParams{FileID: update.Message.Document.FileID})
	if err != nil {
		reply(ctx, b, chatID, "Gagal mengunduh file: "+err.Error())
		return
	}

	resp, err := http.Get(b.FileDownloadLink(file))
	if err != nil {
		reply(ctx, b, chatID, "Gagal mengunduh file: "+err.Error())
		return
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		reply(ctx, b, chatID, "Gagal membaca file: "+err.Error())
		return
	}

	added, skipped, err := importHostsCSV(data)
	if err != nil {
		reply(ctx, b, chatID, "Gagal mengimpor CSV: "+err.Error())
		return
	}

	stateMx.Lock()
	delete(importPending, chatID)
	stateMx.Unlock()

	reply(ctx, b, chatID, fmt.Sprintf("📥 Impor selesai.\nDitambahkan: %d\nDilewati (duplikat/tidak valid): %d", added, skipped))
	log.Printf("[IMPORT] added=%d skipped=%d", added, skipped)
}

func importHostsCSV(data []byte) (added, skipped int, err error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true

	records, err := r.ReadAll()
	if err != nil {
		return 0, 0, err
	}

	existing, err := getHosts()
	if err != nil {
		return 0, 0, err
	}
	names := map[string]bool{}
	for _, h := range existing {
		names[h.Name] = true
	}

	for i, rec := range records {
		if len(rec) < 3 {
			skipped++
			continue
		}
		addr := strings.TrimSpace(rec[0])
		name := strings.TrimSpace(rec[1])
		typ := strings.ToLower(strings.TrimSpace(rec[2]))
		if i == 0 && strings.EqualFold(addr, "address") {
			continue
		}
		if addr == "" || name == "" || (typ != "router" && typ != "ap") || names[name] {
			skipped++
			continue
		}
		if _, err := addHost(addr, name, typ); err != nil {
			return added, skipped, err
		}
		names[name] = true
		added++
	}
	return added, skipped, nil
}

func handlerExport(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID

	hosts, err := getHosts()
	if err != nil {
		reply(ctx, b, chatID, "Gagal membaca daftar: "+err.Error())
		return
	}

	var buf bytes.Buffer
	if err := writeHostsCSV(&buf, hosts); err != nil {
		reply(ctx, b, chatID, "Gagal membuat CSV: "+err.Error())
		return
	}

	_, err = b.SendDocument(ctx, &bot.SendDocumentParams{
		ChatID:   chatID,
		Document: &models.InputFileUpload{Filename: "hosts.csv", Data: bytes.NewReader(buf.Bytes())},
	})
	if err != nil {
		log.Printf("[EXPORT] send to %d: %v", chatID, err)
	}
}

func writeHostsCSV(w io.Writer, hosts []Host) error {
	cw := csv.NewWriter(w)
	cw.Write([]string{"address", "name", "type"})
	for _, h := range hosts {
		cw.Write([]string{h.Addr, h.Name, strings.ToLower(h.Type)})
	}
	cw.Flush()
	return cw.Error()
}
