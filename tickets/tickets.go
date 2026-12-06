package tickets

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/cs2browser-net/discord-bot/bot"
)

type Config struct {
	NotifyChannelID string
	CategoryID      string
	StaffRoleIDs    []string
}

const staffPerms = discordgo.PermissionViewChannel | discordgo.PermissionSendMessages | discordgo.PermissionReadMessageHistory |
	discordgo.PermissionAttachFiles | discordgo.PermissionEmbedLinks

var games = map[string]string{"csgo": "CS:GO", "cs2": "CS2"}

func Setup(s *discordgo.Session, c Config) error {
	bot.Handle(s, "Tickets", func(s *discordgo.Session, i *discordgo.InteractionCreate) error { return handle(s, i, c) })
	return bot.Entry(s, c.NotifyChannelID, &discordgo.MessageEmbed{
		Title:       "Server not appearing?",
		Description: "Make a ticket here.",
		Footer:      &discordgo.MessageEmbedFooter{Text: "Click the button below to open a private ticket."},
	}, discordgo.Button{CustomID: "openTicket", Label: "Open Ticket", Style: discordgo.PrimaryButton})
}

func handle(s *discordgo.Session, i *discordgo.InteractionCreate, c Config) error {
	switch i.Type {
	case discordgo.InteractionMessageComponent:
		id := i.MessageComponentData().CustomID
		switch {
		case id == "openTicket":
			return bot.Ephemeral(s, i, "Select the game your server is running, then click Continue.", gameRows("")...)
		case id == "gameSelect":
			return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseUpdateMessage,
				Data: &discordgo.InteractionResponseData{Components: gameRows(i.MessageComponentData().Values[0])},
			})
		case strings.HasPrefix(id, "ticketContinue|"):
			game := strings.TrimPrefix(id, "ticketContinue|")
			err := bot.Modal(s, i, "ticketModal|"+game, "Open a Ticket — "+games[game],
				discordgo.TextInput{CustomID: "server_ip", Label: "What is your Server IP?", Style: discordgo.TextInputShort,
					Placeholder: "e.g. 203.0.113.10 or example.com", MaxLength: 255},
				discordgo.TextInput{CustomID: "server_port", Label: "What is your Server Port?", Style: discordgo.TextInputShort,
					Placeholder: "e.g. 27015", MaxLength: 10},
			)
			if err == nil {
				s.InteractionResponseDelete(i.Interaction)
			}
			return err
		}
	case discordgo.InteractionModalSubmit:
		if game, ok := strings.CutPrefix(i.ModalSubmitData().CustomID, "ticketModal|"); ok {
			return open(s, i, c, game)
		}
	}
	return nil
}

func gameRows(game string) []discordgo.MessageComponent {
	options := []discordgo.SelectMenuOption{{Label: "CS:GO", Value: "csgo"}, {Label: "CS2", Value: "cs2"}}
	for n := range options {
		options[n].Default = options[n].Value == game
	}
	next := "ticketContinue"
	if game != "" {
		next += "|" + game
	}
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{discordgo.SelectMenu{
			MenuType: discordgo.StringSelectMenu, CustomID: "gameSelect", Placeholder: "Select your game", Options: options,
		}}},
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{discordgo.Button{
			CustomID: next, Label: "Continue", Style: discordgo.PrimaryButton, Disabled: game == "",
		}}},
	}
}

func open(s *discordgo.Session, i *discordgo.InteractionCreate, c Config, game string) error {
	if i.GuildID == "" {
		return bot.Ephemeral(s, i, "This can only be used in a server.")
	}
	user := bot.User(i)
	existing, err := s.GuildChannels(i.GuildID)
	if err != nil {
		return err
	}
	name := uniqueName(sanitize("ticket-"+user.Username), existing)

	overwrites := []*discordgo.PermissionOverwrite{
		{ID: i.GuildID, Type: discordgo.PermissionOverwriteTypeRole, Deny: discordgo.PermissionViewChannel},
		{ID: user.ID, Type: discordgo.PermissionOverwriteTypeMember, Allow: staffPerms},
		{ID: s.State.User.ID, Type: discordgo.PermissionOverwriteTypeMember, Allow: discordgo.PermissionViewChannel |
			discordgo.PermissionSendMessages | discordgo.PermissionManageChannels | discordgo.PermissionReadMessageHistory | discordgo.PermissionEmbedLinks},
	}
	pings := ""
	for _, id := range c.StaffRoleIDs {
		overwrites = append(overwrites, &discordgo.PermissionOverwrite{ID: id, Type: discordgo.PermissionOverwriteTypeRole, Allow: staffPerms})
		pings += "<@&" + id + "> "
	}
	ch, err := s.GuildChannelCreateComplex(i.GuildID, discordgo.GuildChannelCreateData{
		Name: name, Type: discordgo.ChannelTypeGuildText, ParentID: c.CategoryID,
		PermissionOverwrites: overwrites, Topic: "ticket_opener:" + user.ID,
	})
	if err != nil {
		return err
	}

	field := func(name, value string) *discordgo.MessageEmbedField {
		if value = strings.TrimSpace(value); value == "" {
			value = "N/A"
		}
		return &discordgo.MessageEmbedField{Name: name, Value: value, Inline: true}
	}
	_, err = s.ChannelMessageSendComplex(ch.ID, &discordgo.MessageSend{
		Content: pings + "New ticket from <@" + user.ID + ">",
		Embeds: []*discordgo.MessageEmbed{{
			Title:       "New Ticket",
			Description: "A new ticket has been opened. Our team will be with you shortly!",
			Fields: []*discordgo.MessageEmbedField{
				field("User", "<@"+user.ID+">"),
				field("Game", games[game]),
				field("Server IP", bot.ModalValue(i, "server_ip")),
				field("Server Port", bot.ModalValue(i, "server_port")),
			},
			Timestamp: time.Now().Format(time.RFC3339),
		}},
	})
	if err != nil {
		return err
	}
	return bot.Ephemeral(s, i, "Your ticket has been created: <#"+ch.ID+">")
}

var (
	unsafeChars = regexp.MustCompile(`[^a-z0-9_-]`)
	dashes      = regexp.MustCompile(`-+`)
	openerTopic = regexp.MustCompile(`ticket_opener:(\d{17,20})`)
)

func sanitize(s string) string {
	s = dashes.ReplaceAllString(unsafeChars.ReplaceAllString(strings.ToLower(s), "-"), "-")
	return s[:min(len(s), 90)]
}

func uniqueName(base string, existing []*discordgo.Channel) string {
	taken := func(name string) bool {
		return slices.ContainsFunc(existing, func(c *discordgo.Channel) bool { return c.Name == name })
	}
	name := base
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return name
}

func opener(topic string) string {
	if m := openerTopic.FindStringSubmatch(topic); m != nil {
		return m[1]
	}
	return ""
}

func Close(c Config) bot.Command {
	return bot.Command{
		Def: &discordgo.ApplicationCommand{
			Name:        "close",
			Description: "Close and delete this ticket.",
			Contexts:    &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild},
			Options: []*discordgo.ApplicationCommandOption{{
				Type: discordgo.ApplicationCommandOptionString, Name: "reason", Description: "Optional reason for closing",
			}},
		},
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			reason := "No reason provided"
			if o := i.ApplicationCommandData().Options; len(o) > 0 {
				reason = o[0].StringValue()
			}
			ch, err := bot.Channel(s, i.ChannelID)
			if err != nil || ch.Type != discordgo.ChannelTypeGuildText || i.Member == nil {
				return bot.Ephemeral(s, i, "This command can only be used in a ticket text channel.")
			}
			if ch.ParentID != c.CategoryID && !strings.HasPrefix(ch.Name, "ticket-") {
				return bot.Ephemeral(s, i, "This command can only be used inside a ticket channel.")
			}
			user := bot.User(i)
			if !bot.HasRole(i.Member, c.StaffRoleIDs) && i.Member.Permissions&discordgo.PermissionManageChannels == 0 && opener(ch.Topic) != user.ID {
				return bot.Ephemeral(s, i, "You need to be the ticket opener or have a staff role to close this ticket.")
			}
			if err := bot.Ephemeral(s, i, "Closing this ticket…"); err != nil {
				return err
			}
			s.ChannelMessageSend(ch.ID, fmt.Sprintf("Ticket closed by <@%s>. Reason: %s", user.ID, reason))
			_, err = s.ChannelDelete(ch.ID, discordgo.WithAuditLogReason(fmt.Sprintf("Closed by %s: %s", user.Username, reason)))
			return err
		},
	}
}
