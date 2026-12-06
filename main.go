package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"

	"github.com/cs2browser-net/discord-bot/bot"
	"github.com/cs2browser-net/discord-bot/logger"
	"github.com/cs2browser-net/discord-bot/suggestions"
	"github.com/cs2browser-net/discord-bot/tickets"
)

func main() {
	_ = godotenv.Load()

	token, guildID := os.Getenv("DISCORD_TOKEN"), os.Getenv("GUILD_ID")
	t := tickets.Config{
		NotifyChannelID: os.Getenv("NOTIFY_CHANNEL_ID"),
		CategoryID:      os.Getenv("TICKET_CATEGORY_ID"),
		StaffRoleIDs:    ids("ALLOWED_ROLE_IDS"),
	}
	sg := suggestions.Config{
		ChannelID:      os.Getenv("SUGGESTIONS_CHANNEL_ID"),
		AdminChannelID: os.Getenv("ADMIN_REPORTS_CHANNEL_ID"),
		AdminRoleIDs:   ids("ADMIN_ROLE_IDS"),
	}
	if token == "" || guildID == "" || t.NotifyChannelID == "" || t.CategoryID == "" {
		logger.Fatalf("Missing one or more required env vars: DISCORD_TOKEN, GUILD_ID, NOTIFY_CHANNEL_ID, TICKET_CATEGORY_ID")
	}
	if sg.AdminChannelID == "" {
		logger.Printf("WARNING: ADMIN_REPORTS_CHANNEL_ID not set. Suggestions will not be forwarded to admins.")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s, err := discordgo.New("Bot " + token)
	if err != nil {
		logger.Fatalf("Discord: %v", err)
	}
	s.Identify.Intents = discordgo.IntentsGuilds
	if err := s.Open(); err != nil {
		logger.Fatalf("Discord: %v", err)
	}
	defer s.Close()
	logger.Printf("Logged in as %s", s.State.User.Username)

	if err := tickets.Setup(s, t); err != nil {
		logger.Printf("[Tickets] Cannot post the entry message: %v", err)
	}
	if err := suggestions.Setup(s, sg); err != nil {
		logger.Printf("[Suggestions] Cannot post the entry message: %v", err)
	}
	if err := bot.Register(s, guildID, []bot.Command{tickets.Close(t)}); err != nil {
		logger.Printf("[Commands] Failed to register commands: %v", err)
	}

	logger.Printf("Bot is running.")
	<-ctx.Done()
	logger.Printf("Shutting down.")
}

func ids(env string) []string {
	var out []string
	for _, id := range strings.Split(os.Getenv(env), ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}
