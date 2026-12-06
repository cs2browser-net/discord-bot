package suggestions

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/cs2browser-net/discord-bot/bot"
	"github.com/cs2browser-net/discord-bot/logger"
)

type Config struct {
	ChannelID      string
	AdminChannelID string
	AdminRoleIDs   []string
}

func Setup(s *discordgo.Session, c Config) error {
	bot.Handle(s, "Suggestions", func(s *discordgo.Session, i *discordgo.InteractionCreate) error { return handle(s, i, c) })
	if c.ChannelID == "" {
		return nil
	}
	return bot.Entry(s, c.ChannelID, &discordgo.MessageEmbed{
		Title:       "Got a suggestion?",
		Description: "Share your idea to improve the site or experience.",
		Footer:      &discordgo.MessageEmbedFooter{Text: "Click SUGGEST to send your idea."},
	}, discordgo.Button{CustomID: "openSuggestion", Label: "SUGGEST", Style: discordgo.PrimaryButton})
}

func handle(s *discordgo.Session, i *discordgo.InteractionCreate, c Config) error {
	switch i.Type {
	case discordgo.InteractionMessageComponent:
		id := i.MessageComponentData().CustomID
		if id == "openSuggestion" {
			return bot.Modal(s, i, "suggestionModal", "Send a Suggestion", discordgo.TextInput{
				CustomID: "suggestion_text", Label: "What’s your idea?", Style: discordgo.TextInputParagraph,
				Placeholder: "Example: Add dark mode toggle on the header.", Required: true, MaxLength: 1000,
			})
		}
		if requester, ok := strings.CutPrefix(id, "resolve|"); ok {
			return resolve(s, i, c, requester)
		}
	case discordgo.InteractionModalSubmit:
		if i.ModalSubmitData().CustomID == "suggestionModal" {
			return submit(s, i, c)
		}
	}
	return nil
}

func submit(s *discordgo.Session, i *discordgo.InteractionCreate, c Config) error {
	if c.AdminChannelID == "" {
		return bot.Ephemeral(s, i, "Suggestions are not configured. Please contact an admin.")
	}
	summary := strings.TrimSpace(bot.ModalValue(i, "suggestion_text"))
	if summary == "" {
		summary = "—"
	}
	user := bot.User(i)
	_, err := s.ChannelMessageSendComplex(c.AdminChannelID, &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{{
			Title: "New Suggestion",
			Fields: []*discordgo.MessageEmbedField{
				{Name: "From", Value: "<@" + user.ID + ">", Inline: true},
				{Name: "Details", Value: summary},
			},
			Timestamp: time.Now().Format(time.RFC3339),
		}},
		Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{CustomID: "resolve|" + user.ID, Label: "Resolve", Style: discordgo.SuccessButton},
		}}},
	})
	if err != nil {
		logger.Printf("[Suggestions] Cannot reach the admin channel: %v", err)
		return bot.Ephemeral(s, i, "Cannot reach the admin channel.")
	}
	return bot.Ephemeral(s, i, "Thanks! Your suggestion was sent to the admins.")
}

func resolve(s *discordgo.Session, i *discordgo.InteractionCreate, c Config, requesterID string) error {
	if i.Member == nil || (!bot.HasRole(i.Member, c.AdminRoleIDs) && i.Member.Permissions&discordgo.PermissionManageGuild == 0) {
		return bot.Ephemeral(s, i, "Only admins can resolve.")
	}
	summary := "your report"
	if len(i.Message.Embeds) > 0 {
		for _, f := range i.Message.Embeds[0].Fields {
			if f.Name == "Details" && f.Value != "" {
				summary = f.Value
			}
		}
	}
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseDeferredMessageUpdate})

	if err := dm(s, requesterID, summary); err != nil {
		logger.Printf("[Suggestions] Cannot DM %s: %v", requesterID, err)
	}
	if err := s.ChannelMessageDelete(i.ChannelID, i.Message.ID); err != nil {
		logger.Printf("[Suggestions] Cannot delete card %s: %v", i.Message.ID, err)
	}
	return nil
}

func dm(s *discordgo.Session, userID, summary string) error {
	u, err := s.User(userID)
	if err != nil {
		return err
	}
	ch, err := s.UserChannelCreate(userID)
	if err != nil {
		return err
	}
	_, err = s.ChannelMessageSend(ch.ID, fmt.Sprintf("Hi %s,\n\nWe’re happy to say we resolved your report:\n“%s”.\n\n"+
		"Thanks a ton for helping us improve! If anything still looks off, just reply here or open a new report.", u.Username, summary))
	return err
}
