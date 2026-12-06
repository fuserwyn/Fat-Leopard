package bot

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"leo-bot/internal/database"
	"leo-bot/internal/i18n"
)

// Команды профиля в личном чате с Лео: обычной фразой (ru/en) можно взять или
// закрыть больничный, спросить свою статистику, сменить язык и включить/выключить
// напоминание о тренировке с выбором часа. Хэштеги #sick_leave / #healthy работают как раньше.

type leoChatCommandKind int

const (
	leoCmdNone leoChatCommandKind = iota
	leoCmdSickOn
	leoCmdSickOff
	leoCmdStats
	leoCmdLang
	leoCmdReminderOn
	leoCmdReminderOff
)

type leoChatCommand struct {
	Kind leoChatCommandKind
	Lang i18n.Lang // для leoCmdLang
	Hour int       // для leoCmdReminderOn: 0..23, -1 — час не назван
}

// leoChatCommandMaxRunes — длинные сообщения считаем разговором, а не командой.
const leoChatCommandMaxRunes = 240

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if x != "" && strings.Contains(s, x) {
			return true
		}
	}
	return false
}

func normalizeLeoCommandText(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	t = strings.ReplaceAll(t, "ё", "е")
	t = strings.ReplaceAll(t, "’", "'")
	return t
}

var leoCmdNegations = []string{"не хочу", "не надо", "не нужн", "не включ", "не выключ", "не отключ", "не бери", "не меняй", "don't", "dont ", "do not", "not now"}

// parseLeoChatCommand распознаёт команду профиля во фразе пользователя.
func parseLeoChatCommand(text string) leoChatCommand {
	none := leoChatCommand{Kind: leoCmdNone, Hour: -1}
	t := normalizeLeoCommandText(text)
	if t == "" || utf8.RuneCountInString(t) > leoChatCommandMaxRunes || strings.HasPrefix(t, "#") {
		return none
	}
	// «Как взять больничный?» — вопрос о функции, отвечает Лео, а не действие.
	if containsAny(t, "как взять", "как включить", "как выключить", "как сменить", "как поменять", "как отключить", "how do i", "how to ", "how can i") {
		return none
	}
	negated := containsAny(t, leoCmdNegations...)

	if cmd, ok := parseReminderCommand(t, negated); ok {
		return cmd
	}
	if !negated {
		if lang, ok := parseLangCommand(t); ok {
			return leoChatCommand{Kind: leoCmdLang, Lang: lang, Hour: -1}
		}
	}
	if kind, ok := parseSickCommand(t, negated); ok {
		return leoChatCommand{Kind: kind, Hour: -1}
	}
	if isStatsQuestion(t) {
		return leoChatCommand{Kind: leoCmdStats, Hour: -1}
	}
	return none
}

func parseSickCommand(t string, negated bool) (leoChatCommandKind, bool) {
	recovered := containsAny(t, "я выздоровел", "я выздоровела", "я поправился", "я поправилась", "я уже здоров", "я здоров",
		"i'm healthy", "i am healthy", "i recovered", "i've recovered", "i'm recovered", "i'm better now", "i am better now")
	sickNoun := containsAny(t, "больничн", "sick leave", "sick-leave", "sickleave", "sick day")
	if !sickNoun {
		if recovered && !negated {
			return leoCmdSickOff, true
		}
		return leoCmdNone, false
	}
	off := recovered || containsAny(t, "выключ", "отключ", "закр", "сними", "снять", "выйти", "выйд", "выхож", "отмен", "заверш", "законч", "убери", "убрать", "хватит",
		"с больничного", "turn off", "switch off", "end ", "end my", "stop", "cancel", "finish", "close", "disable", "back from", "get off", "come off", "out of")
	if off {
		if negated {
			return leoCmdNone, false
		}
		return leoCmdSickOff, true
	}
	if negated {
		return leoCmdNone, false
	}
	on := containsAny(t, "возьм", "взять", "беру", "оформ", "включ", "открой", "открыть", "открыв", "хочу", "нужен", "нужно", "уйти", "ухожу", "уйду",
		"поставь", "активир", "дай", "пойду", "на больничный", "отправь",
		"take", "start", "need", "want", "go on", "put me on", "turn on", "switch on", "enable", "request", "begin", "i'm on", "i am on")
	if on {
		return leoCmdSickOn, true
	}
	return leoCmdNone, false
}

func parseLangCommand(t string) (i18n.Lang, bool) {
	enMarked := containsAny(t, "на англ", "по-англ", "по англ", "to english", "in english", "english please")
	ruMarked := containsAny(t, "на русск", "по-русск", "по русск", "to russian", "in russian", "russian please")
	if enMarked == ruMarked {
		// Нет цели или обе (например «с русского на английский» — «на англ» маркирует цель).
		if enMarked && ruMarked {
			switch {
			case containsAny(t, "на англ", "to english") && !containsAny(t, "на русск", "to russian"):
				enMarked, ruMarked = true, false
			case containsAny(t, "на русск", "to russian") && !containsAny(t, "на англ", "to english"):
				enMarked, ruMarked = false, true
			default:
				return "", false
			}
		} else {
			return "", false
		}
	}
	langWord := containsAny(t, "язык", "language", "lang ")
	verb := containsAny(t, "смени", "сменить", "поменя", "переключ", "перейд", "перейти", "говори", "разговаривай", "общайся", "отвечай",
		"switch", "change", "speak", "talk", "reply", "respond", "answer", "set ")
	if !langWord && !verb {
		return "", false
	}
	if enMarked {
		return i18n.EN, true
	}
	return i18n.RU, true
}

func isStatsQuestion(t string) bool {
	return containsAny(t, "статистик", "стата", "стату", "мой прогресс", "мои результаты", "мои успехи", "мой стрик", "мои кубки", "мой уровень",
		"сколько у меня", "сколько я ", "сколько тренировок", "мои тренировки", "мой опыт",
		"my stats", "statistics", "stats", "my progress", "my streak", "my cups", "my level", "my results", "how many workouts", "how many cups", "how am i doing")
}

var reminderHourRe = regexp.MustCompile(`(?:(?:^|[\s,])(в|к|на|at|for|around)\s+)?(\d{1,2})(?:[:.](\d{2}))?\s*(утра|вечера|дня|ночи|a\.m\.|p\.m\.|am|pm|часов|часа|час|ч|h)?`)

// parseReminderHour — час напоминания из фразы («в 19», «в 7 вечера», «at 8am», «19:00»); -1 — не найден.
func parseReminderHour(t string) int {
	for _, m := range reminderHourRe.FindAllStringSubmatch(t, -1) {
		prep, hStr, minStr, suffix := m[1], m[2], m[3], m[4]
		// «через 2 часа» / «2 раза» — не время: нужен предлог, минуты или «утра/вечера/am/pm».
		dayPart := suffix != "" && suffix != "часов" && suffix != "часа" && suffix != "час" && suffix != "ч" && suffix != "h" && suffix != "дня" // «каждые 2 дня»
		if prep == "" && minStr == "" && !dayPart {
			continue
		}
		h, err := strconv.Atoi(hStr)
		if err != nil {
			continue
		}
		switch suffix {
		case "вечера", "pm", "p.m.":
			if h >= 1 && h < 12 {
				h += 12
			}
		case "дня":
			if h >= 1 && h <= 6 {
				h += 12
			}
		case "утра", "am", "a.m.", "ночи":
			if h == 12 {
				h = 0
			}
		}
		if h == 24 {
			h = 0
		}
		if h < 0 || h > 23 {
			continue
		}
		return h
	}
	return -1
}

func parseReminderCommand(t string, negated bool) (leoChatCommand, bool) {
	if !containsAny(t, "напомина", "напомни", "remind") {
		return leoChatCommand{}, false
	}
	if containsAny(t, "не напоминай", "перестань напоминать", "хватит напоминать", "don't remind", "dont remind", "do not remind", "stop remind", "no more remind") ||
		(!negated && containsAny(t, "выключ", "отключ", "убери", "убрать", "отмен", "turn off", "switch off", "disable", "cancel", "remove")) {
		return leoChatCommand{Kind: leoCmdReminderOff, Hour: -1}, true
	}
	if negated {
		return leoChatCommand{}, false
	}
	hour := parseReminderHour(t)
	explicitOn := containsAny(t, "включ", "поставь", "установ", "настрой", "turn on", "switch on", "enable", "set up", "set a remind", "set remind", "set my remind", "start remind")
	if explicitOn || (hour >= 0 && containsAny(t, "напоминай", "напомни", "напоминан", "remind")) {
		return leoChatCommand{Kind: leoCmdReminderOn, Hour: hour}, true
	}
	return leoChatCommand{}, false
}

// isPrivateLeoChat — личка с ботом (TG или мини-апп).
func isPrivateLeoChat(msg *tgbotapi.Message) bool {
	return msg != nil && msg.Chat != nil && msg.From != nil && (msg.Chat.IsPrivate() || msg.Chat.ID == msg.From.ID)
}

// leoSettingsCommandReply применяет смену языка / напоминания и возвращает ответ пользователю.
// handled=false — команда не из этой группы.
func (b *Bot) leoSettingsCommandReply(userID int64, cmd leoChatCommand) (reply string, handled bool) {
	if b == nil || b.db == nil || b.config == nil {
		return "", false
	}
	packID := b.config.MonetizedChatID
	switch cmd.Kind {
	case leoCmdLang:
		if packID == 0 {
			return "", false
		}
		if err := b.SaveMiniappUILangFromMiniapp(userID, packID, string(cmd.Lang)); err != nil {
			b.logger.Errorf("leo chat: save ui_lang user=%d: %v", userID, err)
			return pickLang(b.EffectiveUILang(userID), "❌ Не получилось сменить язык, попробуй в профиле.", "❌ Couldn't change the language, try it in your profile."), true
		}
		return pickLang(cmd.Lang,
			"🌐 Готово! Теперь говорю с тобой по-русски — и приложение тоже на русском.",
			"🌐 Done! I'll talk to you in English from now on — the app is in English too."), true
	case leoCmdReminderOn, leoCmdReminderOff:
		if packID == 0 {
			return "", false
		}
		lang := b.EffectiveUILang(userID)
		cur, err := b.db.GetWorkoutReminderSettings(userID, packID)
		if err != nil {
			b.logger.Errorf("leo chat: load reminder user=%d: %v", userID, err)
		}
		next := database.WorkoutReminderSettings{Enabled: cmd.Kind == leoCmdReminderOn, RemindHour: cur.RemindHour}
		if cmd.Kind == leoCmdReminderOn && cmd.Hour >= 0 {
			next.RemindHour = cmd.Hour
		}
		if err := b.db.SaveWorkoutReminderSettings(userID, packID, next); err != nil {
			b.logger.Errorf("leo chat: save reminder user=%d: %v", userID, err)
			return pickLang(lang, "❌ Не получилось сохранить напоминание, попробуй в профиле.", "❌ Couldn't save the reminder, try it in your profile."), true
		}
		if !next.Enabled {
			return pickLang(lang,
				"🔕 Напоминания о тренировке выключены. Захочешь вернуть — напиши «включи напоминания в 19:00».",
				"🔕 Workout reminders are off. Want them back — write «turn on reminders at 7pm»."), true
		}
		hh := fmt.Sprintf("%02d:00", next.RemindHour)
		if cmd.Hour < 0 {
			return fmt.Sprintf(pickLang(lang,
				"🔔 Напоминания включены: напомню в %s по твоему времени, если за день не будет тренировки. Другое время — напиши, например, «напоминай в 8 утра».",
				"🔔 Reminders are on: I'll ping you at %s your time if there's no workout that day. Different time — write e.g. «remind me at 8am»."), hh), true
		}
		return fmt.Sprintf(pickLang(lang,
			"🔔 Готово! Напомню о тренировке в %s по твоему времени, если за день её ещё не будет.",
			"🔔 Done! I'll remind you about your workout at %s your time if you haven't logged one that day."), hh), true
	}
	return "", false
}

// tryHandleLeoChatSettingsCommand — смена языка / напоминаний фразой в личке. true — ответ отправлен, ИИ не нужен.
func (b *Bot) tryHandleLeoChatSettingsCommand(msg *tgbotapi.Message, cmd leoChatCommand, personalReplyCh chan<- string) bool {
	if !isPrivateLeoChat(msg) {
		return false
	}
	reply, ok := b.leoSettingsCommandReply(msg.From.ID, cmd)
	if !ok || strings.TrimSpace(reply) == "" {
		return false
	}
	if personalReplyCh != nil {
		select {
		case personalReplyCh <- reply:
		default:
		}
	} else {
		b.savePersonalChatMessage(msg.From.ID, "user", msg.Text)
		b.savePersonalChatMessage(msg.From.ID, "leo", reply)
		if b.api != nil {
			if _, err := b.api.Send(tgbotapi.NewMessage(msg.Chat.ID, reply)); err != nil {
				b.logger.Errorf("leo chat command reply: %v", err)
			}
		}
	}
	return true
}

// leoStatsFactsLine — статистика профиля (как на экране профиля) для ответа Лео на вопрос о прогрессе.
func leoStatsFactsLine(s MiniappProfileStats, cups int) string {
	var sb strings.Builder
	sb.WriteString("📊 Profile stats (same as the user's profile screen): ")
	fmt.Fprintf(&sb, "level %d", s.Level)
	if strings.TrimSpace(s.LevelName) != "" {
		fmt.Fprintf(&sb, " (%s)", strings.TrimSpace(s.LevelName))
	}
	fmt.Fprintf(&sb, " | XP %d | cups %d | streak %d (best %d) | workouts total %d, this week %d | best cups per workout %d | achievements %d/%d | days in pack %d",
		s.XP, cups, s.StreakDays, s.MaxStreakDays, s.WorkoutsTotal, s.WorkoutsWeek, s.MaxCupsPerTraining, s.AchievementCount, s.AchievementsMax, s.DaysInPack)
	if s.LastTrainingDate != "" {
		fmt.Fprintf(&sb, " | last workout %s", s.LastTrainingDate)
	}
	if s.DaysSinceLastTraining >= 0 {
		fmt.Fprintf(&sb, " (%d days ago)", s.DaysSinceLastTraining)
	}
	fmt.Fprintf(&sb, " | streak saves left %d/%d", s.StreakSaveAttemptsAvail, s.StreakSaveAttemptsMax)
	return sb.String()
}

// leoStatsPlainReply — статистика без ИИ (когда модель недоступна).
func leoStatsPlainReply(lang i18n.Lang, s MiniappProfileStats, cups int) string {
	return fmt.Sprintf(pickLang(lang,
		"📊 Твоя статистика:\n• Уровень: %d\n• Кубки: %d\n• Стрик: %d (рекорд %d)\n• Тренировок: %d, за неделю: %d\n• Достижения: %d/%d\n• Дней в стае: %d",
		"📊 Your stats:\n• Level: %d\n• Cups: %d\n• Streak: %d (best %d)\n• Workouts: %d, this week: %d\n• Achievements: %d/%d\n• Days in pack: %d"),
		s.Level, cups, s.StreakDays, s.MaxStreakDays, s.WorkoutsTotal, s.WorkoutsWeek, s.AchievementCount, s.AchievementsMax, s.DaysInPack)
}

// leoUserStats — статистика профиля и кубки пользователя; ok=false — стаи нет.
func (b *Bot) leoUserStats(userID int64) (MiniappProfileStats, int, bool) {
	if b == nil || b.db == nil || b.config == nil || b.config.MonetizedChatID == 0 || userID == 0 {
		return MiniappProfileStats{}, 0, false
	}
	packID := b.config.MonetizedChatID
	s := b.GetMiniappProfileStatsForAPI(userID, packID)
	cups, _ := b.db.GetUserCups(userID, packID)
	return s, cups, true
}
