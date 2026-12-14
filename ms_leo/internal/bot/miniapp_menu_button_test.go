package bot

import (
	"encoding/json"
	"testing"

	"leo-bot/internal/config"
)

func TestMenuButtonPayloadWebAppUsesMiniappURL(t *testing.T) {
	cfg := &config.Config{MiniappWebAppURL: "https://app.example.test"}
	b := &Bot{config: cfg}
	payload, err := menuButtonPayload(b, 42, miniappMenuButtonWebApp)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatal(err)
	}
	if got["type"] != "web_app" {
		t.Fatalf("type=%v want web_app", got["type"])
	}
	if got["text"] != "Open" {
		t.Fatalf("text=%v", got["text"])
	}
	web, _ := got["web_app"].(map[string]any)
	if web == nil || web["url"] != "https://app.example.test" {
		t.Fatalf("web_app.url=%v", web)
	}
}

func TestMenuButtonPayloadCommandsAndDefault(t *testing.T) {
	b := &Bot{config: &config.Config{}}
	if p, err := menuButtonPayload(b, 1, miniappMenuButtonCommands); err != nil || p != `{"type":"commands"}` {
		t.Fatalf("commands: %q %v", p, err)
	}
	if p, err := menuButtonPayload(b, 1, miniappMenuButtonDefault); err != nil || p != `{"type":"default"}` {
		t.Fatalf("default: %q %v", p, err)
	}
	if p, err := menuButtonPayload(b, 1, miniappMenuButtonWebApp); err != nil || p != `{"type":"default"}` {
		t.Fatalf("web_app without url: %q %v", p, err)
	}
}

func TestMiniappMenuButtonKindUsesWebAppWhenURLSet(t *testing.T) {
	b, _, db := newIntegrationBot(t, func(c *config.Config) {
		c.MiniappWebAppURL = "https://app.example.test"
	})
	seedMember(t, db, itUser, "active", false)
	seedMember(t, db, itUser+1, "kicked", true)
	if b.miniappMenuButtonKindForUser(itUser) != miniappMenuButtonWebApp {
		t.Fatalf("active: %s", b.miniappMenuButtonKindForUser(itUser))
	}
	if b.miniappMenuButtonKindForUser(itUser+1) != miniappMenuButtonCommands {
		t.Fatalf("kicked: %s", b.miniappMenuButtonKindForUser(itUser+1))
	}
}