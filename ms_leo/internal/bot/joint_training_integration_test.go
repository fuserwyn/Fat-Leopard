package bot

import (
	"errors"
	"strings"
	"testing"

	"leo-bot/internal/game/leopardmoney"
	"leo-bot/internal/utils"

	initdata "github.com/telegram-mini-apps/init-data-golang"
)

func joinedTexts(texts []string) string { return strings.Join(texts, "\n---\n") }

// Отметка в отчёте: участник стаи получает «совместную тренировку», знакомый боту
// не-участник — инвайт с личной ссылкой отметившего, незнакомый — ссылку получает
// сам отметивший. Повторная отметка инвайт не дублирует.
func TestJointTrainingMentionsNotifyAndInvite(t *testing.T) {
	b, tg, db := newIntegrationBot(t, nil)
	seedMember(t, db, itUser, "leopard", false)
	const (
		packmate = int64(555002)
		visitor  = int64(555003)
		kicked   = int64(555004)
	)
	seedMember(t, db, packmate, "vasya", false)
	seedMember(t, db, kicked, "olga_run", true)
	if err := b.db.RecordBotVisit(visitor, "Petya_Fit", "Петя", ""); err != nil {
		t.Fatal(err)
	}

	logWorkout(b, itUser, "#training_done пробежка с @Vasya, @petya_fit, @olga_run и @unknown_guy @leopard")

	if got := joinedTexts(tg.textsTo(packmate)); !strings.Contains(got, "tagged you on a joint workout") {
		t.Fatalf("участнику стаи: %q", got)
	}
	if got := joinedTexts(tg.textsTo(visitor)); !strings.Contains(got, "joint workout in the Fat Leopard pack") {
		t.Fatalf("инвайт знакомому боту: %q", got)
	}
	var markup string
	for _, c := range tg.sent("sendMessage") {
		if c.Form.Get("chat_id") == itoa(visitor) {
			markup = c.Form.Get("reply_markup")
		}
	}
	if !strings.Contains(markup, "https://t.me/leo_it_bot?start=ref-555001") {
		t.Fatalf("кнопка инвайта без ссылки: %q", markup)
	}
	if got := joinedTexts(tg.textsTo(kicked)); !strings.Contains(got, "Join the pack") {
		t.Fatalf("инвайт выбывшему: %q", got)
	}
	author := joinedTexts(tg.textsTo(itUser))
	if !strings.Contains(author, "Sent @petya_fit a pack invite") ||
		!strings.Contains(author, "@unknown_guy isn't in the pack yet") ||
		!strings.Contains(author, "https://t.me/leo_it_bot?start=ref-555001") {
		t.Fatalf("отметившему: %q", author)
	}
	if strings.Contains(author, "tagged you on a joint workout") {
		t.Fatalf("себе уведомление о совместной тренировке не шлём: %q", author)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM joint_training_invites WHERE inviter_user_id = $1`, itUser); n != 3 {
		t.Fatalf("инвайтов %d, ждали 3", n)
	}
	eventually(t, "событие joint_training_invite_sent", func() bool {
		return count(t, db, `SELECT COUNT(*) FROM events WHERE event_name = 'joint_training_invite_sent' AND telegram_id = $1`, itUser) == 3
	})

	// Повторная совместная тренировка: участнику снова уведомление, инвайты не дублируются.
	tg.reset()
	logWorkout(b, itUser, "#training_done ещё раз с @vasya и @petya_fit @unknown_guy")
	if len(tg.textsTo(packmate)) != 1 {
		t.Fatalf("участнику повторно: %v", tg.textsTo(packmate))
	}
	if len(tg.textsTo(visitor)) != 0 || len(tg.textsTo(itUser)) != 0 {
		t.Fatalf("инвайт продублирован: %v / %v", tg.textsTo(visitor), tg.textsTo(itUser))
	}

	// Друг пришёл по ссылке из инвайта — засчитан приглашением отметившего.
	startWith(b, visitor, "ref-555001")
	if v, _ := b.GetReferralForAPI(itUser); v.Joined != 1 {
		t.Fatalf("приглашение не засчитано: %+v", v)
	}
}

// Бот не смог доставить инвайт — ссылку получает отметивший.
// Отметка @Имя кириллицей: выбывший из стаи с display_name получает инвайт;
// неизвестное имя — ссылку для пересылки отметившему.
func TestJointTrainingCyrillicDisplayOutsidePack(t *testing.T) {
	b, tg, db := newIntegrationBot(t, nil)
	seedMember(t, db, itUser, "leopard", false)
	const guest = int64(555020)
	seedMember(t, db, guest, "guest_tg", true)
	if _, err := db.Exec(
		`UPDATE miniapp_user_profile SET display_name = 'Аня', updated_at = NOW() WHERE user_id = $1 AND pack_chat_id = $2`,
		guest, itPack,
	); err != nil {
		t.Fatal(err)
	}

	b.notifyJointTrainingMentions(itPack, itUser, "@leopard", "бег, 30 мин, интенсивность 3/5\n\nс @Аня")
	if got := joinedTexts(tg.textsTo(guest)); !strings.Contains(got, "joint workout in the Fat Leopard pack") {
		t.Fatalf("инвайт по display_name: %q", got)
	}

	tg.reset()
	logWorkout(b, itUser, "бег, 30 мин, интенсивность 3/5\n\nс @Маша")
	author := joinedTexts(tg.textsTo(itUser))
	if strings.Contains(author, "@@") || !strings.Contains(author, "@маша isn't in the pack yet") {
		t.Fatalf("неизвестное кириллическое имя — ссылка отметившему: %q", author)
	}
}

func TestJointTrainingInviteFallbackWhenDMFails(t *testing.T) {
	b, tg, db := newIntegrationBot(t, nil)
	seedMember(t, db, itUser, "leopard", false)
	const visitor = int64(555013)
	if err := b.db.RecordBotVisit(visitor, "blocked_bot", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE training_state SET username = '@leopard' WHERE user_id = $1`, itUser); err != nil {
		t.Fatal(err)
	}
	tg.fail["sendMessage"] = true
	b.notifyJointTrainingMentions(itPack, itUser, "@leopard", "#training_done зал с @blocked_bot")
	tg.fail["sendMessage"] = false
	if n := count(t, db, `SELECT COUNT(*) FROM joint_training_invites WHERE invitee_user_id = $1`, visitor); n != 1 {
		t.Fatalf("инвайт не записан: %d", n)
	}
	var toAuthor int
	for _, c := range tg.sent("sendMessage") {
		if c.Form.Get("chat_id") == itoa(itUser) && strings.Contains(c.Form.Get("text"), "@blocked_bot isn't in the pack yet") {
			toAuthor++
		}
	}
	if toAuthor != 1 {
		t.Fatalf("отметившему ссылка для пересылки: %d", toAuthor)
	}
}

// Подсказка «@» в мини-аппе: только активные участники стаи, без самого автора,
// по началу ника или имени; без ника вставляется имя, если его можно отметить.
func TestSearchJointTrainingMentionsForViewer(t *testing.T) {
	b, _, db := newIntegrationBot(t, nil)
	const (
		vasya  = int64(556002)
		anya   = int64(556003)
		anna   = int64(556004)
		kicked = int64(556005)
	)
	seedMember(t, db, itUser, "leopard", false)
	seedMember(t, db, vasya, "@Vasya_Run", false)
	seedMember(t, db, anya, "", false)
	seedMember(t, db, anna, "", false)
	seedMember(t, db, kicked, "vasilisa", true)
	for uid, name := range map[int64]string{anya: "Аня", anna: "Анна Петрова"} {
		if _, err := db.Exec(
			`UPDATE miniapp_user_profile SET display_name = $3, updated_at = NOW() WHERE user_id = $1 AND pack_chat_id = $2`,
			uid, itPack, name,
		); err != nil {
			t.Fatal(err)
		}
	}

	got, err := b.SearchJointTrainingMentionsForViewer(itUser, initdata.InitData{}, "@VAS")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].UserID != vasya || got[0].Mention != "vasya_run" {
		t.Fatalf("поиск @vas: %+v", got)
	}

	got, err = b.SearchJointTrainingMentionsForViewer(itUser, initdata.InitData{}, "ан")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].UserID != anya || got[0].Mention != "Аня" || got[0].Name != "Аня" {
		t.Fatalf("поиск «ан» (Анну Петрову без ника отметить нельзя): %+v", got)
	}

	got, err = b.SearchJointTrainingMentionsForViewer(itUser, initdata.InitData{}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range got {
		if m.UserID == itUser || m.UserID == kicked {
			t.Fatalf("в подсказке автор или выбывший: %+v", got)
		}
	}
	if len(got) != 2 {
		t.Fatalf("пустой запрос: %+v", got)
	}

	got, err = b.SearchJointTrainingMentionsForViewer(itUser, initdata.InitData{}, "%")
	if err != nil || len(got) != 0 {
		t.Fatalf("«%%» не шаблон: %+v %v", got, err)
	}

	if _, err := b.SearchJointTrainingMentionsForViewer(777777, initdata.InitData{}, ""); !errors.Is(err, ErrTrainingFeedSocialForbidden) {
		t.Fatalf("не участник стаи: %v", err)
	}
}

// Отмеченному участнику стаи совместная тренировка засчитывается: стрик, кубки,
// запись в истории — не чаще раза в день. Выбывшему из стаи не засчитывается.
func TestJointTrainingCreditsTaggedMember(t *testing.T) {
	b, tg, db := newIntegrationBot(t, nil)
	seedMember(t, db, itUser, "leopard", false)
	const (
		partner = int64(557002)
		kicked  = int64(557003)
	)
	seedMember(t, db, partner, "vasya", false)
	seedMember(t, db, kicked, "olga_run", true)
	setTrainingHistory(t, db, partner, 4, 4, 1)

	const report = "бег, 30 мин, интенсивность 3/5\n\nс @vasya и @olga_run"
	logWorkout(b, itUser, report)

	today := utils.GetMoscowTime().Format("2006-01-02")
	wantCups := leopardmoney.TrainingCupsFromReportText(report)
	st := memberStateOf(t, db, partner)
	if st.Streak != 5 || st.Cups != wantCups || st.LastTraining != today {
		t.Fatalf("напарнику не засчитано: %+v (cups ждали %d)", st, wantCups)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM training_sessions WHERE user_id = $1 AND session_date = $2`, partner, today); n != 1 {
		t.Fatalf("сессий напарника: %d", n)
	}
	if got := joinedTexts(tg.textsTo(partner)); !strings.Contains(got, "counts for you too") {
		t.Fatalf("напарнику о зачёте: %q", got)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM training_sessions WHERE user_id = $1`, kicked); n != 0 {
		t.Fatalf("выбывшему засчитано: %d", n)
	}

	// Повторная отметка в тот же день: уведомление есть, второго зачёта нет.
	tg.reset()
	logWorkout(b, itUser, report)
	if st2 := memberStateOf(t, db, partner); st2 != st {
		t.Fatalf("повторный зачёт за день: %+v → %+v", st, st2)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM training_sessions WHERE user_id = $1`, partner); n != 1 {
		t.Fatalf("сессий напарника после повтора: %d", n)
	}
	got := joinedTexts(tg.textsTo(partner))
	if !strings.Contains(got, "joint workout") || strings.Contains(got, "counts for you too") {
		t.Fatalf("повторное уведомление: %q", got)
	}
}
