// Discord Ticket Bot – Single-file implementation (Node.js + discord.js v14)
// --------------------------------------------------------------
// Features
// 1) Ticket system:
//    • Startup message with "Open Ticket" button and modal (IP/Port).
//    • Creates private channel ticket-{username} under TICKET_CATEGORY_ID.
//    • /close command deletes the ticket channel (opener, staff roles, or ManageChannels).
// 2) Suggestions:
//    • Entry message with a button that opens a modal.
//    • Submissions go to ADMIN_REPORTS_CHANNEL_ID with a "Resolve" button.
//    • Resolve deletes the admin card & DMs the submitter with a friendly message.
// --------------------------------------------------------------
// ENV (.env):
//   DISCORD_TOKEN=
//   GUILD_ID=
//   NOTIFY_CHANNEL_ID=
//   TICKET_CATEGORY_ID=
//   ALLOWED_ROLE_IDS=roleId1,roleId2
//   ADMIN_ROLE_IDS=adminRoleId1,adminRoleId2
//   SUGGESTIONS_CHANNEL_ID=
//   ADMIN_REPORTS_CHANNEL_ID=
// --------------------------------------------------------------
// Run:
//   npm i discord.js dotenv
//   node index.js
// --------------------------------------------------------------

import 'dotenv/config';
import {
    ActionRowBuilder,
    ButtonBuilder,
    ButtonStyle,
    ChannelType,
    Client,
    EmbedBuilder,
    GatewayIntentBits,
    ModalBuilder,
    Partials,
    PermissionFlagsBits,
    REST,
    Routes,
    SlashCommandBuilder,
    TextInputBuilder,
    TextInputStyle,
    StringSelectMenuBuilder,
    ComponentType,
} from 'discord.js';
import fs from 'node:fs';
import path from 'node:path';

// --- ENV ---
const TOKEN = process.env.DISCORD_TOKEN;
const GUILD_ID = process.env.GUILD_ID;
const NOTIFY_CHANNEL_ID = process.env.NOTIFY_CHANNEL_ID;
const TICKET_CATEGORY_ID = process.env.TICKET_CATEGORY_ID;
const ALLOWED_ROLE_IDS = (process.env.ALLOWED_ROLE_IDS || '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);

const ADMIN_ROLE_IDS = (process.env.ADMIN_ROLE_IDS || '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);

const SUGGESTIONS_CHANNEL_ID = process.env.SUGGESTIONS_CHANNEL_ID;
const ADMIN_REPORTS_CHANNEL_ID = process.env.ADMIN_REPORTS_CHANNEL_ID;

if (!TOKEN || !GUILD_ID || !NOTIFY_CHANNEL_ID || !TICKET_CATEGORY_ID) {
    console.error('Missing one or more required env vars: DISCORD_TOKEN, GUILD_ID, NOTIFY_CHANNEL_ID, TICKET_CATEGORY_ID');
    process.exit(1);
}
if (!ADMIN_REPORTS_CHANNEL_ID) {
    console.warn('WARNING: ADMIN_REPORTS_CHANNEL_ID not set. Reporting systems will not forward to admins.');
}

// --- Persistence for entry messages ---
const DATA_FILE = path.join(process.cwd(), 'data.json');
function loadData() {
    try {
        const raw = fs.readFileSync(DATA_FILE, 'utf8');
        return JSON.parse(raw);
    } catch {
        return {};
    }
}
function saveData(obj) {
    fs.writeFileSync(DATA_FILE, JSON.stringify(obj, null, 2));
}
const data = loadData();

// --- Discord client ---
const client = new Client({
    intents: [
        GatewayIntentBits.Guilds,
        GatewayIntentBits.GuildMembers,
        GatewayIntentBits.GuildMessages,
        GatewayIntentBits.MessageContent,
    ],
    partials: [Partials.Channel],
});

// --- Slash commands ---
const closeCmd = new SlashCommandBuilder()
    .setName('close')
    .setDescription('Close and delete this ticket.')
    .addStringOption((opt) =>
        opt.setName('reason').setDescription('Optional reason for closing').setRequired(false)
    );

async function registerCommands() {
    const rest = new REST({ version: '10' }).setToken(TOKEN);
    const app = await client.application.fetch();
    await rest.put(
        Routes.applicationGuildCommands(app.id, GUILD_ID),
        { body: [closeCmd].map((c) => c.toJSON()) }
    );
    console.log('Slash commands registered.');
}

// --- Utility helpers ---
function sanitizeName(str) {
    return str.toLowerCase().replace(/[^a-z0-9-_]/g, '-').replace(/-+/g, '-').slice(0, 90);
}

function makeTicketEmbed(member, ip, port, game) {
    return new EmbedBuilder()
        .setTitle('New Ticket')
        .setDescription('A new ticket has been opened. Our team will be with you shortly!')
        .addFields(
            { name: 'User', value: `${member}`, inline: true },
            { name: 'Game', value: game || 'N/A', inline: true },
            { name: 'Server IP', value: ip || 'N/A', inline: true },
            { name: 'Server Port', value: port || 'N/A', inline: true },
        )
        .setTimestamp();
}

async function ensureUniqueChannelName(guild, base) {
    let name = base;
    let i = 2;
    while (guild.channels.cache.find((c) => c.name === name)) name = `${base}-${i++}`;
    return name;
}

function userIsAdmin(member) {
    if (!member) return false;
    const manage = member.permissions.has(PermissionFlagsBits.ManageGuild);
    const hasAdminRole = ADMIN_ROLE_IDS.some((id) => member.roles.cache.has(id));
    return hasAdminRole || manage;
}

async function upsertEntryMessage(channelId, dataKey, embed, row) {
    const chan = await client.channels.fetch(channelId).catch(() => null);
    if (!chan || !chan.isTextBased()) return;
    const prevId = data[dataKey];
    if (prevId) {
        try { const prev = await chan.messages.fetch(prevId); await prev.delete().catch(() => { }); } catch { }
    }
    const msg = await chan.send({ embeds: [embed], components: [row] });
    data[dataKey] = msg.id; saveData(data);
}

// --- Startup logic ---
client.once('ready', async () => {
    console.log(`Logged in as ${client.user.tag}`);
    try { await registerCommands(); } catch (err) { console.error('Failed to register commands:', err); }

    // Ticket entrypoint
    try {
        const channel = await client.channels.fetch(NOTIFY_CHANNEL_ID).catch(() => null);
        if (channel && channel.isTextBased()) {
            if (data.notifyMessageId) { try { const prevMsg = await channel.messages.fetch(data.notifyMessageId); await prevMsg.delete().catch(() => { }); } catch { } }
            const embed = new EmbedBuilder().setTitle('Server not appearing?').setDescription('Make a ticket here.').setFooter({ text: 'Click the button below to open a private ticket.' });
            const row = new ActionRowBuilder().addComponents(new ButtonBuilder().setCustomId('openTicket').setLabel('Open Ticket').setStyle(ButtonStyle.Primary));
            const newMsg = await channel.send({ embeds: [embed], components: [row] });
            data.notifyMessageId = newMsg.id; saveData(data);
        } else { console.error('NOTIFY_CHANNEL_ID is not a text channel I can access.'); }
    } catch (e) { console.error('Error posting ticket entry message:', e); }

    // Suggestions entrypoint
    if (SUGGESTIONS_CHANNEL_ID) {
        const sugEmbed = new EmbedBuilder().setTitle('Got a suggestion?').setDescription('Share your idea to improve the site or experience.').setFooter({ text: 'Click SUGGEST to send your idea.' });
        const sugRow = new ActionRowBuilder().addComponents(new ButtonBuilder().setCustomId('openSuggestion').setLabel('SUGGEST').setStyle(ButtonStyle.Primary));
        await upsertEntryMessage(SUGGESTIONS_CHANNEL_ID, 'suggEntryMsgId', sugEmbed, sugRow);
    }
});

// --- Interaction handling ---
client.on('interactionCreate', async (interaction) => {
    try {
        // Button: openTicket -> show game select then modal
        if (interaction.isButton() && interaction.customId === 'openTicket') {
            const gameRow = new ActionRowBuilder().addComponents(
                new StringSelectMenuBuilder()
                    .setCustomId('gameSelect')
                    .setPlaceholder('Select your game')
                    .addOptions(
                        { label: 'CS:GO', value: 'csgo' },
                        { label: 'CS2', value: 'cs2' },
                    )
            );
            const continueRow = new ActionRowBuilder().addComponents(
                new ButtonBuilder().setCustomId('ticketContinue').setLabel('Continue').setStyle(ButtonStyle.Primary).setDisabled(true)
            );
            await interaction.reply({ content: 'Select the game your server is running, then click Continue.', components: [gameRow, continueRow], ephemeral: true });
            return;
        }

        // Select: game chosen -> enable Continue with game in customId
        if (interaction.isStringSelectMenu() && interaction.customId === 'gameSelect') {
            const game = interaction.values[0];
            const rows = interaction.message.components.map((r) => ActionRowBuilder.from(r));
            const btn = ButtonBuilder.from(rows[1].components[0]).setDisabled(false).setCustomId(`ticketContinue|${game}`);
            rows[1].setComponents(btn);
            await interaction.update({ components: rows });
            return;
        }

        // Button: ticketContinue -> show ticket modal
        if (interaction.isButton() && interaction.customId.startsWith('ticketContinue|')) {
            const game = interaction.customId.split('|')[1];
            const gameLabel = game === 'csgo' ? 'CS:GO' : 'CS2';
            const modal = new ModalBuilder().setCustomId(`ticketModal|${game}`).setTitle(`Open a Ticket — ${gameLabel}`);
            const ipInput = new TextInputBuilder().setCustomId('server_ip').setLabel('What is your Server IP?').setStyle(TextInputStyle.Short).setPlaceholder('e.g. 203.0.113.10 or example.com').setRequired(false);
            const portInput = new TextInputBuilder().setCustomId('server_port').setLabel('What is your Server Port?').setStyle(TextInputStyle.Short).setPlaceholder('e.g. 27015').setRequired(false);
            modal.addComponents(new ActionRowBuilder().addComponents(ipInput), new ActionRowBuilder().addComponents(portInput));
            await interaction.showModal(modal);
            await interaction.deleteReply().catch(() => {});
            return;
        }
        // Button: suggestion modal
        if (interaction.isButton() && interaction.customId === 'openSuggestion') {
                const modal = new ModalBuilder().setCustomId('suggestionModal').setTitle('Send a Suggestion');
                const idea = new TextInputBuilder().setCustomId('suggestion_text').setLabel('What’s your idea?').setStyle(TextInputStyle.Paragraph).setPlaceholder('Example: Add dark mode toggle on the header.').setRequired(true);
                modal.addComponents(new ActionRowBuilder().addComponents(idea));
                await interaction.showModal(modal);
                return;
        }

        // Modal submission -> create ticket channel
        if (interaction.isModalSubmit() && interaction.customId.startsWith('ticketModal')) {
            const ip = interaction.fields.getTextInputValue('server_ip')?.trim();
            const port = interaction.fields.getTextInputValue('server_port')?.trim();
            const gameKey = interaction.customId.split('|')[1] || '';
            const gameLabel = gameKey === 'csgo' ? 'CS:GO' : gameKey === 'cs2' ? 'CS2' : 'N/A';
            const guild = interaction.guild;
            if (!guild) { await interaction.reply({ content: 'This can only be used in a server.', ephemeral: true }); return; }

            const base = sanitizeName(`ticket-${interaction.user.username}`);
            const name = await ensureUniqueChannelName(guild, base);
            const everyone = guild.roles.everyone;
            const overwrites = [
                { id: everyone.id, deny: [PermissionFlagsBits.ViewChannel] },
                { id: interaction.user.id, allow: [PermissionFlagsBits.ViewChannel, PermissionFlagsBits.SendMessages, PermissionFlagsBits.ReadMessageHistory, PermissionFlagsBits.AttachFiles, PermissionFlagsBits.EmbedLinks] },
                { id: client.user.id, allow: [PermissionFlagsBits.ViewChannel, PermissionFlagsBits.SendMessages, PermissionFlagsBits.ManageChannels, PermissionFlagsBits.ReadMessageHistory, PermissionFlagsBits.EmbedLinks] },
                ...ALLOWED_ROLE_IDS.map((id) => ({ id, allow: [PermissionFlagsBits.ViewChannel, PermissionFlagsBits.SendMessages, PermissionFlagsBits.ReadMessageHistory, PermissionFlagsBits.AttachFiles, PermissionFlagsBits.EmbedLinks] })),
            ];

            const channel = await guild.channels.create({ name, type: ChannelType.GuildText, parent: TICKET_CATEGORY_ID, permissionOverwrites: overwrites, topic: `ticket_opener:${interaction.user.id}` });
            const embed = makeTicketEmbed(interaction.user, ip, port, gameLabel);
            const allowedRoleMentions = ALLOWED_ROLE_IDS.map((id) => `<@&${id}>`).join(' ');
            const pingLine = allowedRoleMentions ? `${allowedRoleMentions} ` : '';
            await channel.send({ content: `${pingLine}New ticket from <@${interaction.user.id}>`, embeds: [embed] });
            await interaction.reply({ content: `Your ticket has been created: ${channel}`, ephemeral: true });
            return;
        }

        // Suggestion modal submit -> admin channel card with Resolve
        if (interaction.isModalSubmit() && interaction.customId === 'suggestionModal') {
            if (!ADMIN_REPORTS_CHANNEL_ID) { await interaction.reply({ content: 'Suggestions are not configured. Please contact an admin.', ephemeral: true }); return; }
            const adminChan = await client.channels.fetch(ADMIN_REPORTS_CHANNEL_ID).catch(() => null);
            if (!adminChan || !adminChan.isTextBased()) { await interaction.reply({ content: 'Cannot reach the admin channel.', ephemeral: true }); return; }

            const summary = (interaction.fields.getTextInputValue('suggestion_text') || '').trim().slice(0, 1000);
            const embed = new EmbedBuilder()
                .setTitle('New Suggestion')
                .addFields(
                    { name: 'From', value: `<@${interaction.user.id}>`, inline: true },
                    { name: 'Details', value: summary || '—' }
                )
                .setTimestamp();
            const row = new ActionRowBuilder().addComponents(
                new ButtonBuilder().setCustomId(`resolve|${interaction.user.id}`).setLabel('Resolve').setStyle(ButtonStyle.Success)
            );
            await adminChan.send({ embeds: [embed], components: [row] });
            await interaction.reply({ content: 'Thanks! Your suggestion was sent to the admins.', ephemeral: true });
            return;
        }

        // Slash command: /close
        if (interaction.isChatInputCommand() && interaction.commandName === 'close') {
            const reason = interaction.options.getString('reason') || 'No reason provided';
            const channel = interaction.channel;
            if (!channel || channel.type !== ChannelType.GuildText) { await interaction.reply({ content: 'This command can only be used in a ticket text channel.', ephemeral: true }); return; }
            const isTicketish = (channel.parentId === TICKET_CATEGORY_ID) || channel.name.startsWith('ticket-');
            if (!isTicketish) { await interaction.reply({ content: 'This command can only be used inside a ticket channel.', ephemeral: true }); return; }
            const openerId = channel.topic?.match(/ticket_opener:(\d{17,20})/)?.[1];
            const member = await interaction.guild.members.fetch(interaction.user.id);
            const hasStaffRole = ALLOWED_ROLE_IDS.some((id) => member.roles.cache.has(id));
            const canManage = member.permissions.has(PermissionFlagsBits.ManageChannels);
            const isOpener = openerId === interaction.user.id;
            if (!(hasStaffRole || canManage || isOpener)) { await interaction.reply({ content: 'You need to be the ticket opener or have a staff role to close this ticket.', ephemeral: true }); return; }
            await interaction.reply({ content: 'Closing this ticket…', ephemeral: true });
            await channel.send(`Ticket closed by <@${interaction.user.id}>. Reason: ${reason}`);
            await channel.delete(`Closed by ${interaction.user.tag}: ${reason}`).catch(() => { });
            return;
        }

        // Reporting: Resolve button (admins only)
        if (interaction.isButton() && interaction.customId.startsWith('resolve|')) {
            const [_, requesterId] = interaction.customId.split('|');
            const member = interaction.guild ? await interaction.guild.members.fetch(interaction.user.id) : null;
            if (!member || !userIsAdmin(member)) { await interaction.reply({ content: 'Only admins can resolve.', ephemeral: true }); return; }
            const summary = interaction.message.embeds[0]?.fields?.find(f => f.name === 'Details')?.value || '';
            await interaction.deferUpdate().catch(() => { });
            try {
                const user = await client.users.fetch(requesterId);
                await user.send(`Hi ${user.username},\n\nWe’re happy to say we resolved your report:\n“${summary || 'your report'}”.\n\nThanks a ton for helping us improve! If anything still looks off, just reply here or open a new report.`).catch(() => { });
            } catch { }
            await interaction.message.delete().catch(() => { });
            return;
        }

    } catch (err) {
        console.error('Interaction error:', err);
        if (interaction.isRepliable()) {
            await interaction.reply({ content: 'Something went wrong. Please try again or contact an admin.', ephemeral: true }).catch(() => { });
        }
    }
});

client.login(TOKEN);
