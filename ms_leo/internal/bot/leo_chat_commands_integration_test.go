package bot

import (
	"strings"
	"testing"
)

// Команды профиля фразой в личке с Лео: больничный, язык, напоминания, статистика.
func TestLeoChatCommandsFromPrivateChat(t *testing.T) {
	b, tg, db := newIntegrationBot(t, nil)
	seedMember(t, db, itUser, "leopard", false)
	setTimerStarted(t, db, itUser, 3)

	// Больничный обычной фразой — тот же путь, что #sick_leave из профиля.
	b.handleMessage(privateMsg(itUser, "Возьми мне больничный, у меня температура"), nil, "")
	if sick, _ := sickState(t, db, itUser); !sick {
		t.Fatal("больничный фразой не включился")
	}
	if text := lastTextTo(tg, itUser); !strings.Contains(text, "Sick leave accepted") {
		t.Errorf("ответ на больничный: %q", text)
	}

	tg.reset()
	b.handleMessage(privateMsg(itUser, "I'm healthy again, end my sick leave"), nil, "")
	if sick, healthy := sickState(t, db, itUser); sick || !healthy {
		t.Fatalf("выход с больничного фразой: sick=%v healthy=%v", sick, healthy)
	}
	if text := lastTextTo(tg, itUser); !strings.Contains(text, "Recovery accepted") {
		t.Errorf("ответ на выздоровление: %q", text)
	}

	// Напоминание с выбором часа.
	tg.reset()
	b.handleMessage(privateMsg(itUser, "remind me at 7pm"), nil, "")
	var enabled bool
	var hour int
	readReminder := func() {
		t.Helper()
		if err := db.QueryRow(`SELECT enabled, remind_hour FROM miniapp_workout_reminders WHERE user_id = $1 AND pack_chat_id = $2`, itUser, itPack).Scan(&enabled, &hour); err != nil {
			t.Fatal(err)
		}
	}
	readReminder()
	if !enabled || hour != 19 {
		t.Fatalf("напоминание: enabled=%v hour=%d", enabled, hour)
	}
	if text := lastTextTo(tg, itUser); !strings.Contains(text, "19:00") {
		t.Errorf("ответ на напоминание: %q", text)
	}

	tg.reset()
	b.handleMessage(privateMsg(itUser, "turn off reminders"), nil, "")
	readReminder()
	if enabled || hour != 19 {
		t.Fatalf("выключение напоминаний: enabled=%v hour=%d", enabled, hour)
	}
	if text := lastTextTo(tg, itUser); !strings.Contains(text, "reminders are off") {
		t.Errorf("ответ на выключение: %q", text)
	}

	// Включение без часа сохраняет прежний час.
	tg.reset()
	b.handleMessage(privateMsg(itUser, "turn on reminders"), nil, "")
	readReminder()
	if !enabled || hour != 19 {
		t.Fatalf("включение без часа: enabled=%v hour=%d", enabled, hour)
	}

	// Смена языка: ответ уже на новом языке, ui_lang в профиле поменялся.
	tg.reset()
	b.handleMessage(privateMsg(itUser, "Switch to Russian please"), nil, "")
	if got := b.GetMiniappUILangForAPI(itUser, itPack); got != "ru" {
		t.Fatalf("ui_lang после смены: %q", got)
	}
	if text := lastTextTo(tg, itUser); !strings.Contains(text, "по-русски") {
		t.Errorf("ответ на смену языка: %q", text)
	}

	// Из мини-аппа ответ идёт в канал, а не в Telegram.
	tg.reset()
	ch := make(chan string, 4)
	b.handleMessage(privateMsg(itUser, "выключи напоминания"), ch, "")
	select {
	case reply := <-ch:
		if !strings.Contains(reply, "выключены") {
			t.Errorf("ответ в мини-апп: %q", reply)
		}
	default:
		t.Fatal("мини-апп не получил ответ на команду")
	}
	if n := len(tg.textsTo(itUser)); n != 0 {
		t.Errorf("из мини-аппа в Telegram ушло %d сообщений", n)
	}

	// Статистика: без модели Лео отвечает цифрами профиля.
	tg.reset()
	b.handleMessage(privateMsg(itUser, "Какая у меня статистика?"), nil, "")
	if text := lastTextTo(tg, itUser); !strings.Contains(text, "Твоя статистика") || !strings.Contains(text, "Кубки:") {
		t.Errorf("ответ на статистику: %q", text)
	}

	// В группе фразы не становятся командами.
	tg.reset()
	group := privateMsg(itUser, "turn on reminders at 8am")
	group.Chat.ID, group.Chat.Type = itPack, "supergroup"
	b.handleMessage(group, nil, "")
	readReminder()
	if enabled {
		t.Error("команда из группы применилась")
	}
}
