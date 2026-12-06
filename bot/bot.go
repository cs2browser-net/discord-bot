package bot

import (
	"slices"

	"github.com/bwmarrin/discordgo"

	"github.com/cs2browser-net/discord-bot/logger"
)

type Command struct {
	Def *discordgo.ApplicationCommand
	Run func(s *discordgo.Session, i *discordgo.InteractionCreate) error
}

func Register(s *discordgo.Session, guildID string, commands []Command) error {
	byName := map[string]Command{}
	defs := make([]*discordgo.ApplicationCommand, 0, len(commands))
	for _, c := range commands {
		byName[c.Def.Name] = c
		defs = append(defs, c.Def)
	}
	Handle(s, "Commands", func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
		if i.Type != discordgo.InteractionApplicationCommand {
			return nil
		}
		if c, ok := byName[i.ApplicationCommandData().Name]; ok {
			return c.Run(s, i)
		}
		return nil
	})
	_, err := s.ApplicationCommandBulkOverwrite(s.State.User.ID, guildID, defs)
	return err
}

func Handle(s *discordgo.Session, name string, fn func(s *discordgo.Session, i *discordgo.InteractionCreate) error) {
	s.AddHandler(func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		if err := fn(s, i); err != nil {
			logger.Printf("[%s] Interaction failed: %v", name, err)
			fail(s, i)
		}
	})
}

func fail(s *discordgo.Session, i *discordgo.InteractionCreate) {
	const text = "Something went wrong. Please try again or contact an admin."
	if err := Ephemeral(s, i, text); err != nil {
		content := text
		s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &content})
	}
}

func Ephemeral(s *discordgo.Session, i *discordgo.InteractionCreate, content string, components ...discordgo.MessageComponent) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: content, Components: components, Flags: discordgo.MessageFlagsEphemeral},
	})
}

func Modal(s *discordgo.Session, i *discordgo.InteractionCreate, customID, title string, inputs ...discordgo.TextInput) error {
	rows := make([]discordgo.MessageComponent, len(inputs))
	for n, in := range inputs {
		rows[n] = discordgo.ActionsRow{Components: []discordgo.MessageComponent{in}}
	}
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{CustomID: customID, Title: title, Components: rows},
	})
}

func ModalValue(i *discordgo.InteractionCreate, customID string) string {
	for _, c := range i.ModalSubmitData().Components {
		if row, ok := c.(*discordgo.ActionsRow); ok {
			for _, c := range row.Components {
				if in, ok := c.(*discordgo.TextInput); ok && in.CustomID == customID {
					return in.Value
				}
			}
		}
	}
	return ""
}

func User(i *discordgo.InteractionCreate) *discordgo.User {
	if i.Member != nil {
		return i.Member.User
	}
	return i.User
}

func HasRole(m *discordgo.Member, roleIDs []string) bool {
	return m != nil && slices.ContainsFunc(roleIDs, func(id string) bool { return slices.Contains(m.Roles, id) })
}

func Channel(s *discordgo.Session, id string) (*discordgo.Channel, error) {
	if c, err := s.State.Channel(id); err == nil {
		return c, nil
	}
	return s.Channel(id)
}

func Entry(s *discordgo.Session, channelID string, embed *discordgo.MessageEmbed, button discordgo.Button) error {
	var found []string
	before := ""
	for range 10 {
		msgs, err := s.ChannelMessages(channelID, 100, before, "", "")
		if err != nil {
			return err
		}
		for _, m := range msgs {
			if m.Author != nil && m.Author.ID == s.State.User.ID && firstButton(m) == button.CustomID {
				found = append(found, m.ID)
			}
		}
		if len(msgs) < 100 {
			break
		}
		before = msgs[len(msgs)-1].ID
	}

	embeds := []*discordgo.MessageEmbed{embed}
	components := []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{button}}}
	kept := false
	for _, id := range found {
		if !kept {
			_, err := s.ChannelMessageEditComplex(&discordgo.MessageEdit{ID: id, Channel: channelID, Embeds: &embeds, Components: &components})
			if kept = err == nil; kept {
				continue
			}
		}
		if err := s.ChannelMessageDelete(channelID, id); err != nil {
			logger.Printf("[Entry] Cannot delete old entry %s in %s: %v", id, channelID, err)
		}
	}
	if kept {
		return nil
	}
	_, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{Embeds: embeds, Components: components})
	return err
}

func firstButton(m *discordgo.Message) string {
	if len(m.Components) == 0 {
		return ""
	}
	if row, ok := m.Components[0].(*discordgo.ActionsRow); ok && len(row.Components) > 0 {
		if b, ok := row.Components[0].(*discordgo.Button); ok {
			return b.CustomID
		}
	}
	return ""
}
