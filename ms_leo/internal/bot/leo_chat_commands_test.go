package bot

import (
	"strings"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"leo-bot/internal/i18n"
)

func TestParseLeoChatCommand(t *testing.T) {
	cases := []struct {
		text string
		kind leoChatCommandKind
		lang i18n.Lang
		hour int
	}{
		// больничный
		{"Возьми мне больничный, у меня температура", leoCmdSickOn, "", -1},
		{"хочу на больничный", leoCmdSickOn, "", -1},
		{"I need sick leave, I have the flu", leoCmdSickOn, "", -1},
		{"выключи больничный", leoCmdSickOff, "", -1},
		{"хочу выйти с больничного", leoCmdSickOff, "", -1},
		{"Я выздоровел!", leoCmdSickOff, "", -1},
		{"end my sick leave please", leoCmdSickOff, "", -1},
		{"I'm healthy again", leoCmdSickOff, "", -1},
		{"не хочу на больничный", leoCmdNone, "", -1},
		{"как взять больничный?", leoCmdNone, "", -1},
		// язык
		{"Переключи язык на английский", leoCmdLang, i18n.EN, -1},
		{"switch to English please", leoCmdLang, i18n.EN, -1},
		{"Please change the language to Russian", leoCmdLang, i18n.RU, -1},
		{"отвечай по-русски", leoCmdLang, i18n.RU, -1},
		{"смени язык с русского на английский", leoCmdLang, i18n.EN, -1},
		{"как будет по-английски яблоко?", leoCmdNone, "", -1},
		{"не меняй язык на английский", leoCmdNone, "", -1},
		// напоминания
		{"включи напоминания", leoCmdReminderOn, "", -1},
		{"напоминай мне в 7 вечера", leoCmdReminderOn, "", 19},
		{"Поставь напоминание на 8 утра", leoCmdReminderOn, "", 8},
		{"включи напоминание в 21:30", leoCmdReminderOn, "", 21},
		{"remind me at 6pm", leoCmdReminderOn, "", 18},
		{"turn on reminders at 12am", leoCmdReminderOn, "", 0},
		{"выключи напоминания", leoCmdReminderOff, "", -1},
		{"не напоминай мне больше", leoCmdReminderOff, "", -1},
		{"stop reminding me", leoCmdReminderOff, "", -1},
		{"напомни, что я делал вчера", leoCmdNone, "", -1},
		{"напомни через 2 часа", leoCmdNone, "", -1},
		{"не включай напоминания", leoCmdNone, "", -1},
		// статистика
		{"Какая у меня статистика?", leoCmdStats, "", -1},
		{"how am I doing? show my stats", leoCmdStats, "", -1},
		// не команды
		{"Привет, как дела?", leoCmdNone, "", -1},
		{"#sick_leave простыл", leoCmdNone, "", -1},
		{"", leoCmdNone, "", -1},
		{strings.Repeat("больничный возьми ", 30), leoCmdNone, "", -1},
	}
	for _, c := range cases {
		got := parseLeoChatCommand(c.text)
		if got.Kind != c.kind || got.Lang != c.lang || got.Hour != c.hour {
			t.Errorf("%q: got kind=%d lang=%q hour=%d, want kind=%d lang=%q hour=%d", c.text, got.Kind, got.Lang, got.Hour, c.kind, c.lang, c.hour)
		}
	}
}

func TestParseReminderHour(t *testing.T) {
	cases := map[string]int{
		"в 19":          19,
		"к 9 утра":      9,
		"в 12 ночи":     0,
		"в 3 дня":       15,
		"at 7 p.m.":     19,
		"19:00":         19,
		"в 24":          0,
		"в 25":          -1,
		"каждые 2 дня":  -1,
		"2 раза в день": -1,
	}
	for in, want := range cases {
		if got := parseReminderHour(in); got != want {
			t.Errorf("parseReminderHour(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestLeoStatsTexts(t *testing.T) {
	s := MiniappProfileStats{Level: 3, LevelName: "Leopard", XP: 120, StreakDays: 4, MaxStreakDays: 9, WorkoutsTotal: 20, WorkoutsWeek: 2,
		AchievementCount: 5, AchievementsMax: 12, DaysInPack: 40, LastTrainingDate: "2026-12-01", DaysSinceLastTraining: 2,
		StreakSaveAttemptsAvail: 1, StreakSaveAttemptsMax: 3, MaxCupsPerTraining: 7}
	line := leoStatsFactsLine(s, 33)
	for _, want := range []string{"level 3 (Leopard)", "cups 33", "streak 4 (best 9)", "workouts total 20, this week 2", "achievements 5/12", "last workout 2026-12-01 (2 days ago)", "streak saves left 1/3"} {
		if !strings.Contains(line, want) {
			t.Errorf("facts line %q lacks %q", line, want)
		}
	}
	if l := leoStatsFactsLine(MiniappProfileStats{DaysSinceLastTraining: -1}, 0); strings.Contains(l, "last workout") || strings.Contains(l, "days ago") {
		t.Errorf("no workouts yet: %q", l)
	}
	ru := leoStatsPlainReply(i18n.RU, s, 33)
	if !strings.Contains(ru, "Кубки: 33") || !strings.Contains(ru, "Стрик: 4 (рекорд 9)") {
		t.Errorf("ru stats: %q", ru)
	}
	if en := leoStatsPlainReply(i18n.EN, s, 33); !strings.Contains(en, "Workouts: 20, this week: 2") {
		t.Errorf("en stats: %q", en)
	}
}

func TestLeoChatCommandsWithoutDB(t *testing.T) {
	var b *Bot
	if _, ok := b.leoSettingsCommandReply(1, leoChatCommand{Kind: leoCmdLang, Lang: i18n.EN}); ok {
		t.Error("nil bot must not handle commands")
	}
	if _, _, ok := b.leoUserStats(1); ok {
		t.Error("nil bot has no stats")
	}
	if isPrivateLeoChat(nil) || isPrivateLeoChat(&tgbotapi.Message{From: &tgbotapi.User{ID: 1}, Chat: &tgbotapi.Chat{ID: -5, Type: "group"}}) {
		t.Error("group chat is not a private Leo chat")
	}
	if b.tryHandleLeoChatSettingsCommand(&tgbotapi.Message{From: &tgbotapi.User{ID: 1}, Chat: &tgbotapi.Chat{ID: -5, Type: "group"}}, leoChatCommand{Kind: leoCmdLang}, nil) {
		t.Error("group messages are not settings commands")
	}
}
