package gameconfig

import commonconfig "bd2server/internal/common/config"

var (
	rateMin, rateMax         = commonconfig.Range(1, 1_000_000_000)
	portMin, portMax         = commonconfig.Range(1, 65535)
	timeoutMin, timeoutMax   = commonconfig.Range(10, 30000)
	severityMin, severityMax = commonconfig.Range(0, 7)
)

var realtimeEnabled = &commonconfig.Condition{Path: "realtime.enabled", In: []any{true}}
var providerActive = &commonconfig.Condition{Path: "text_moderation.provider.type", In: []any{"off"}, Not: true}

var schema = commonconfig.Schema{
	Title:   "config.game.title",
	Summary: "config.game.summary",
	Sections: []commonconfig.Section{
		{ID: "spine_recording", Title: "config.game.section.spine_recording.title", Help: "config.game.section.spine_recording.help", Fields: []commonconfig.Field{
			{Path: "spine_recording.download_base_url", Kind: commonconfig.KindString, Label: "config.game.field.spine_recording.download_base_url.label", Format: "url", Placeholder: "https://game.example.com/client/spine-recordings",
				Help: "config.game.field.spine_recording.download_base_url.help"},
		}},
		{ID: "story", Title: "config.game.section.story.title", Help: "config.game.section.story.help", Fields: []commonconfig.Field{
			{Path: "story.start_pack_id", Kind: commonconfig.KindInteger, Label: "config.game.field.story.start_pack_id.label", Options: []commonconfig.Option{
				{Value: 21, Label: "config.game.field.story.start_pack_id.option.21.label", Help: "config.game.field.story.start_pack_id.option.21.help"},
				{Value: 1, Label: "config.game.field.story.start_pack_id.option.1.label", Help: "config.game.field.story.start_pack_id.option.1.help"},
			}},
		}},
		{ID: "gacha", Title: "config.game.section.gacha.title", Fields: []commonconfig.Field{
			{Path: "gacha.include_collaboration_ur_weapons", Kind: commonconfig.KindBool, Label: "config.game.field.gacha.include_collaboration_ur_weapons.label",
				Help: "config.game.field.gacha.include_collaboration_ur_weapons.help"},
		}},
		{ID: "purchases", Title: "config.game.section.purchases.title", Help: "config.game.section.purchases.help", Fields: []commonconfig.Field{
			{Path: "purchases.diamond_recharge.currency", Kind: commonconfig.KindString, Label: "config.game.field.purchases.diamond_recharge.currency.label", Options: []commonconfig.Option{
				{Value: "free", Label: "config.game.field.purchases.diamond_recharge.currency.option.free.label", Help: "config.game.field.purchases.diamond_recharge.currency.option.free.help"},
				{Value: "gold", Label: "config.game.field.purchases.diamond_recharge.currency.option.gold.label", Help: "config.game.field.purchases.diamond_recharge.currency.option.gold.help"},
				{Value: "diamonds", Label: "config.game.field.purchases.diamond_recharge.currency.option.diamonds.label", Help: "config.game.field.purchases.diamond_recharge.currency.option.diamonds.help"},
				{Value: "ban", Label: "config.game.field.purchases.diamond_recharge.currency.option.ban.label", Help: "config.game.field.purchases.diamond_recharge.currency.option.ban.help"},
				{Value: "", Label: "config.game.field.purchases.diamond_recharge.currency.option..label", Help: "config.game.field.purchases.diamond_recharge.currency.option..help"},
			}},
			{Path: "purchases.diamond_recharge.gold_per_paid_diamond", Kind: commonconfig.KindInteger, Label: "config.game.field.purchases.diamond_recharge.gold_per_paid_diamond.label", Min: rateMin, Max: rateMax,
				Help: "config.game.field.purchases.diamond_recharge.gold_per_paid_diamond.help"},
			{Path: "purchases.diamond_recharge.diamonds_per_paid_diamond", Kind: commonconfig.KindInteger, Label: "config.game.field.purchases.diamond_recharge.diamonds_per_paid_diamond.label", Min: rateMin, Max: rateMax,
				Help: "config.game.field.purchases.diamond_recharge.diamonds_per_paid_diamond.help"},
		}},
		{ID: "realtime", Title: "config.game.section.realtime.title", Help: "config.game.section.realtime.help", Fields: []commonconfig.Field{
			{Path: "realtime.enabled", Kind: commonconfig.KindBool, Label: "config.game.field.realtime.enabled.label"},
			{Path: "realtime.public_host", Kind: commonconfig.KindString, Label: "config.game.field.realtime.public_host.label", Format: "host", Placeholder: "game.example.com", When: realtimeEnabled,
				Help: "config.game.field.realtime.public_host.help"},
			{Path: "realtime.tcp_port", Kind: commonconfig.KindInteger, Label: "config.game.field.realtime.tcp_port.label", Min: portMin, Max: portMax, When: realtimeEnabled},
			{Path: "realtime.udp_port", Kind: commonconfig.KindInteger, Label: "config.game.field.realtime.udp_port.label", Min: portMin, Max: portMax, When: realtimeEnabled},
			{Path: "realtime.tcp_listen", Kind: commonconfig.KindString, Label: "config.game.field.realtime.tcp_listen.label", Format: "listen", Placeholder: "0.0.0.0:8444", When: realtimeEnabled,
				Help: "config.game.field.realtime.tcp_listen.help"},
			{Path: "realtime.udp_listen", Kind: commonconfig.KindString, Label: "config.game.field.realtime.udp_listen.label", Format: "listen", Placeholder: "0.0.0.0:8444", When: realtimeEnabled},
			{Path: "realtime.tls_cert_file", Kind: commonconfig.KindString, Label: "config.game.field.realtime.tls_cert_file.label", Format: "path", When: realtimeEnabled,
				Help: "config.game.field.realtime.tls_cert_file.help"},
			{Path: "realtime.tls_key_file", Kind: commonconfig.KindString, Label: "config.game.field.realtime.tls_key_file.label", Format: "path", When: realtimeEnabled,
				Help: "config.game.field.realtime.tls_key_file.help"},
			{Path: "realtime.development_plain_loopback", Kind: commonconfig.KindBool, Label: "config.game.field.realtime.development_plain_loopback.label", Advanced: true, When: realtimeEnabled,
				Help: "config.game.field.realtime.development_plain_loopback.help"},
		}},
		{ID: "text_moderation", Title: "config.game.section.text_moderation.title", Help: "config.game.section.text_moderation.help", Fields: []commonconfig.Field{
			{Path: "text_moderation.rule_files", Kind: commonconfig.KindList, Label: "config.game.field.text_moderation.rule_files.label", Format: "path",
				Help: "config.game.field.text_moderation.rule_files.help"},
			{Path: "text_moderation.provider.type", Kind: commonconfig.KindString, Label: "config.game.field.text_moderation.provider.type.label", Options: []commonconfig.Option{
				{Value: "off", Label: "config.game.field.text_moderation.provider.type.option.off.label"},
				{Value: "http_json", Label: "config.game.field.text_moderation.provider.type.option.http_json.label", Help: "config.game.field.text_moderation.provider.type.option.http_json.help"},
				{Value: "azure_content_safety", Label: "config.game.field.text_moderation.provider.type.option.azure_content_safety.label"},
			}},
			{Path: "text_moderation.provider.endpoint", Kind: commonconfig.KindString, Label: "config.game.field.text_moderation.provider.endpoint.label", Format: "url", When: providerActive,
				Help: "config.game.field.text_moderation.provider.endpoint.help"},
			{Path: "text_moderation.provider.api_key_env", Kind: commonconfig.KindString, Label: "config.game.field.text_moderation.provider.api_key_env.label", Format: "env", When: providerActive,
				Help: "config.game.field.text_moderation.provider.api_key_env.help"},
			{Path: "text_moderation.provider.api_key_header", Kind: commonconfig.KindString, Label: "config.game.field.text_moderation.provider.api_key_header.label", Advanced: true,
				When: &commonconfig.Condition{Path: "text_moderation.provider.type", In: []any{"http_json"}},
				Help: "config.game.field.text_moderation.provider.api_key_header.help"},
			{Path: "text_moderation.provider.scopes", Kind: commonconfig.KindList, Label: "config.game.field.text_moderation.provider.scopes.label", Unique: true, OpenOptions: true,
				Help: "config.game.field.text_moderation.provider.scopes.help", Options: []commonconfig.Option{
					{Value: "nickname", Label: "config.game.field.text_moderation.provider.scopes.option.nickname.label"}, {Value: "greeting", Label: "config.game.field.text_moderation.provider.scopes.option.greeting.label"}, {Value: "master_title", Label: "config.game.field.text_moderation.provider.scopes.option.master_title.label"},
					{Value: "preset_name", Label: "config.game.field.text_moderation.provider.scopes.option.preset_name.label"}, {Value: "equipment_preset_name", Label: "config.game.field.text_moderation.provider.scopes.option.equipment_preset_name.label"}, {Value: "equipment_mark", Label: "config.game.field.text_moderation.provider.scopes.option.equipment_mark.label"},
					{Value: "monster_hunt_preset_name", Label: "config.game.field.text_moderation.provider.scopes.option.monster_hunt_preset_name.label"}, {Value: "guild_raid_preset_name", Label: "config.game.field.text_moderation.provider.scopes.option.guild_raid_preset_name.label"},
					{Value: "colosseum_preset_name", Label: "config.game.field.text_moderation.provider.scopes.option.colosseum_preset_name.label"}, {Value: "guild_name", Label: "config.game.field.text_moderation.provider.scopes.option.guild_name.label"}, {Value: "guild_message", Label: "config.game.field.text_moderation.provider.scopes.option.guild_message.label"},
					{Value: "guild_notice", Label: "config.game.field.text_moderation.provider.scopes.option.guild_notice.label"}, {Value: "room_name", Label: "config.game.field.text_moderation.provider.scopes.option.room_name.label"}, {Value: "chat", Label: "config.game.field.text_moderation.provider.scopes.option.chat.label"},
				}},
			{Path: "text_moderation.provider.timeout_ms", Kind: commonconfig.KindInteger, Label: "config.game.field.text_moderation.provider.timeout_ms.label", Min: timeoutMin, Max: timeoutMax, Advanced: true},
			{Path: "text_moderation.provider.failure_policy", Kind: commonconfig.KindString, Label: "config.game.field.text_moderation.provider.failure_policy.label", Advanced: true, Options: []commonconfig.Option{
				{Value: "deny", Label: "config.game.field.text_moderation.provider.failure_policy.option.deny.label", Help: "config.game.field.text_moderation.provider.failure_policy.option.deny.help"},
				{Value: "allow", Label: "config.game.field.text_moderation.provider.failure_policy.option.allow.label", Help: "config.game.field.text_moderation.provider.failure_policy.option.allow.help"},
			}},
			{Path: "text_moderation.provider.severity_threshold", Kind: commonconfig.KindInteger, Label: "config.game.field.text_moderation.provider.severity_threshold.label", Min: severityMin, Max: severityMax, Advanced: true,
				Help: "config.game.field.text_moderation.provider.severity_threshold.help"},
		}},
		{ID: "format", Title: "config.game.section.format.title", Fields: []commonconfig.Field{
			{Path: "schema_version", Kind: commonconfig.KindInteger, Label: "config.game.field.schema_version.label", Advanced: true, Options: []commonconfig.Option{{Value: 1, Label: "1"}}},
		}},
	},
}
