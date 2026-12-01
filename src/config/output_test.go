package config

import "testing"

func TestOutputConfigAppliesDefaultsAndValidatesOverrides(t *testing.T) {
	tests := []struct {
		name      string
		color     string
		emoji     any
		wantColor string
		wantEmoji any
		wantWarns int
	}{
		{name: "unset uses automatic defaults", wantWarns: 1},
		{name: "valid overrides", color: "yes", emoji: true, wantColor: "yes", wantEmoji: true, wantWarns: 1},
		{name: "invalid color falls back", color: "purple", wantWarns: 2},
		{name: "invalid emoji is ignored", emoji: "yes", wantWarns: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configuration := DefaultServerConfig()
			configuration.Output.Color = test.color
			configuration.Output.Emoji = test.emoji
			warnings := configuration.ValidateAndApplyDefaults()
			if configuration.Output.Color != test.wantColor {
				t.Errorf("output.color = %q, want %q", configuration.Output.Color, test.wantColor)
			}
			if configuration.Output.Emoji != test.wantEmoji {
				t.Errorf("output.emoji = %#v, want %#v", configuration.Output.Emoji, test.wantEmoji)
			}
			if len(warnings) != test.wantWarns {
				t.Errorf("warnings = %#v, want %d warning(s)", warnings, test.wantWarns)
			}
		})
	}
}

func TestOutputConfigEmojiOverrideIsTriState(t *testing.T) {
	if got := (OutputConfig{}).EmojiOverride(); got != nil {
		t.Fatalf("unset emoji override = %v, want nil", *got)
	}
	configuration := OutputConfig{Emoji: true}
	got := configuration.EmojiOverride()
	if got == nil || !*got {
		t.Fatalf("true emoji override = %v, want true", got)
	}
	configuration.Emoji = false
	got = configuration.EmojiOverride()
	if got == nil || *got {
		t.Fatalf("false emoji override = %v, want false", got)
	}
}

func TestURLDetectionDefaultsAndInvalidSettings(t *testing.T) {
	configuration := DefaultServerConfig()
	if got := configuration.Server.URLDetection; got != (URLDetectionConfig{
		Learning: true, MinSamples: 3, SampleWindow: "5m", LogChanges: true, LiveReload: true,
	}) {
		t.Fatalf("URL detection defaults = %#v", got)
	}
	configuration.Server.URLDetection.MinSamples = 0
	configuration.Server.URLDetection.SampleWindow = "invalid"
	warnings := configuration.ValidateAndApplyDefaults()
	if configuration.Server.URLDetection.MinSamples != 3 || configuration.Server.URLDetection.SampleWindow != "5m" {
		t.Fatalf("URL detection after validation = %#v, want defaults", configuration.Server.URLDetection)
	}
	if len(warnings) != 3 {
		t.Fatalf("URL detection validation warnings = %d, want 3 including the invalid configured port", len(warnings))
	}
}
