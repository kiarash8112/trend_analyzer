package mocks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"trend_analyzer/src/providers/telegram"
	"trend_analyzer/src/services"
)

const testToken = "123:secret"

// roundTrip fakes the Telegram API behind http.DefaultTransport.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func stubTransport(t *testing.T, f roundTrip) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = f
	t.Cleanup(func() { http.DefaultTransport = old })
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
}

// sent records sendMessage calls; refuse maps a chat ID to the API error it answers with.
type sent struct {
	texts  map[int64]string
	refuse map[int64]string
}

func stubSend(t *testing.T) *sent {
	t.Helper()
	s := &sent{texts: map[int64]string{}, refuse: map[int64]string{}}
	stubTransport(t, func(r *http.Request) (*http.Response, error) {
		var msg struct {
			ChatID int64  `json:"chat_id"`
			Text   string `json:"text"`
		}
		json.NewDecoder(r.Body).Decode(&msg)
		if body, ok := s.refuse[msg.ChatID]; ok {
			return jsonResponse(http.StatusBadRequest, body), nil
		}
		s.texts[msg.ChatID] = msg.Text
		return jsonResponse(http.StatusOK, `{"ok":true,"result":{}}`), nil
	})
	return s
}

func openSubs(t *testing.T, path string) *services.Subscribers {
	t.Helper()
	subs, err := services.OpenSubscribers(path)
	if err != nil {
		t.Fatal(err)
	}
	return subs
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func has(t *testing.T, subs *services.Subscribers, chat int64) bool {
	t.Helper()
	ok, err := subs.Has(chat)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func due(t *testing.T, subs *services.Subscribers, slot string) []int64 {
	t.Helper()
	chats, err := subs.Due(slot)
	if err != nil {
		t.Fatal(err)
	}
	return chats
}

func newBot(t *testing.T) (*services.TelegramBot, *services.Subscribers, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "data", "subs.json")
	subs := openSubs(t, path)
	return services.NewTelegramBot(telegram.New(testToken), subs, dir, "https://example.com"), subs, path
}

func at(day, hour int) time.Time { return time.Date(2026, 11, day, hour, 0, 0, 0, time.UTC) }

func start(chat int64, chatType, text string) telegram.Update {
	return telegram.Update{Message: &telegram.Message{Chat: telegram.Chat{ID: chat, Type: chatType}, Text: text}}
}

func TestStartThenRemindOncePerDay(t *testing.T) {
	sends := stubSend(t)
	bot, _, _ := newBot(t)
	ctx := context.Background()

	bot.HandleUpdate(ctx, start(1, telegram.ChatTypePrivate, "/start"), at(1, 12))
	delete(sends.texts, 1)

	bot.Remind(ctx, at(1, 13))
	if _, ok := sends.texts[1]; ok {
		t.Error("subscribing after the reminder hour should wait for the next day")
	}
	bot.Remind(ctx, at(2, 8))
	if _, ok := sends.texts[1]; ok {
		t.Error("reminded before the reminder hour")
	}
	bot.Remind(ctx, at(2, 9))
	if _, ok := sends.texts[1]; !ok {
		t.Fatal("expected a reminder at the reminder hour")
	}
	delete(sends.texts, 1)
	bot.Remind(ctx, at(2, 20))
	if _, ok := sends.texts[1]; ok {
		t.Error("reminded twice in one day")
	}
}

func TestStartIntroducesTheSite(t *testing.T) {
	sends := stubSend(t)
	bot, _, _ := newBot(t)

	bot.HandleUpdate(context.Background(), start(1, telegram.ChatTypePrivate, "/start"), at(1, 12))
	for _, want := range []string{"What problem does it solve?", "How did it get popular?", "Where was it introduced?", "09:00 UTC", "/stop"} {
		if !strings.Contains(sends.texts[1], want) {
			t.Errorf("intro misses %q:\n%s", want, sends.texts[1])
		}
	}
}

func TestRemindCatchesUpAfterDowntimeAndRestart(t *testing.T) {
	sends := stubSend(t)
	bot, subs, path := newBot(t)
	ctx := context.Background()
	if err := subs.Add(1, "2026-10-20"); err != nil {
		t.Fatal(err)
	}

	bot.Remind(ctx, at(2, 15))
	if _, ok := sends.texts[1]; !ok {
		t.Fatal("expected one reminder after downtime")
	}

	reopened := openSubs(t, path)
	if !has(t, reopened, 1) || len(due(t, reopened, "2026-11-02")) != 0 {
		t.Error("the sent slot should survive a restart")
	}
}

// The child process subscribes chats and dies by SIGKILL, with nothing left to flush.
func TestSubscribersSurviveACrash(t *testing.T) {
	const envPath = "TEST_CRASH_FILE"
	if path := os.Getenv(envPath); path != "" {
		subs, err := services.OpenSubscribers(path)
		if err != nil {
			t.Fatal(err)
		}
		for chat := int64(1); chat <= 10; chat++ {
			if err := subs.Add(chat, "2026-11-01"); err != nil {
				t.Fatal(err)
			}
		}
		if err := subs.MarkReminded(7, "2026-11-02"); err != nil {
			t.Fatal(err)
		}
		syscall.Kill(os.Getpid(), syscall.SIGKILL)
		select {}
	}

	path := filepath.Join(t.TempDir(), "subs.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestSubscribersSurviveACrash$")
	cmd.Env = append(os.Environ(), envPath+"="+path)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("child should die by SIGKILL, got %v:\n%s", err, out)
	}

	subs := openSubs(t, path)
	if n, err := subs.Count(); err != nil || n != 10 {
		t.Errorf("Count = %d, %v; want 10", n, err)
	}
	if chats := due(t, subs, "2026-11-02"); len(chats) != 9 || slices.Contains(chats, 7) {
		t.Errorf("the slot sent before the crash was lost: due = %v", chats)
	}
}

func TestSaveFailureIsToldToTheUser(t *testing.T) {
	sends := stubSend(t)
	bot, _, path := newBot(t)
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}

	bot.HandleUpdate(context.Background(), start(1, telegram.ChatTypePrivate, "/start"), at(1, 12))
	if !strings.Contains(sends.texts[1], "not on") {
		t.Errorf("reply = %q", sends.texts[1])
	}
}

func TestFileCanBeReadByPeople(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subs.json")
	subs := openSubs(t, path)
	if got := readFile(t, path); !strings.Contains(got, `"subscriber_count": 0`) {
		t.Errorf("a new file should exist and be empty:\n%s", got)
	}

	subs.Add(237452127, "2026-11-02")
	subs.Add(5, "2026-11-01")
	subs.Remove(5)

	got := readFile(t, path)
	for _, want := range []string{`"subscriber_count": 1`, `"chat_id": 237452127`, `"last_slot": "2026-11-02"`} {
		if !strings.Contains(got, want) {
			t.Errorf("file misses %q:\n%s", want, got)
		}
	}
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temporary file left behind: %v", err)
	}
}

// The file is the only copy, so what it says is what the bot does.
func TestBotFollowsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subs.json")
	subs := openSubs(t, path)
	subs.Add(1, "2026-11-01")

	body := `{"subscribers":[{"chat_id":2,"last_slot":"2026-11-01"}]}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if has(t, subs, 1) || !has(t, subs, 2) {
		t.Errorf("the bot ignored an edit:\n%s", readFile(t, path))
	}
}

func TestBrokenFileIsNeverOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subs.json")
	const broken = `{"subscribers":[{"chat_id":1,`
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := services.OpenSubscribers(path); err == nil {
		t.Error("opening a broken file should fail")
	}

	if got := readFile(t, path); got != broken {
		t.Errorf("file changed: %q", got)
	}
}

func TestConcurrentChangesAllLand(t *testing.T) {
	subs := openSubs(t, filepath.Join(t.TempDir(), "subs.json"))
	var wg sync.WaitGroup
	for chat := int64(1); chat <= 20; chat++ {
		wg.Go(func() {
			if err := subs.Add(chat, "2026-11-01"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n, err := subs.Count(); err != nil || n != 20 {
		t.Errorf("Count = %d, %v; want 20", n, err)
	}
}

func TestFileIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subs.json")
	openSubs(t, path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o", info.Mode().Perm())
	}
}

func TestStopAndBlockedChatsLeaveTheList(t *testing.T) {
	sends := stubSend(t)
	bot, subs, _ := newBot(t)
	ctx := context.Background()
	subs.Add(1, "")
	subs.Add(2, "")
	subs.Add(3, "")

	bot.HandleUpdate(ctx, start(1, telegram.ChatTypePrivate, "/stop"), at(1, 12))
	if has(t, subs, 1) {
		t.Error("/stop should unsubscribe")
	}

	sends.refuse[2] = `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`
	sends.refuse[3] = `{"ok":false,"error_code":500,"description":"Internal Server Error"}`
	bot.Remind(ctx, at(1, 12))
	if has(t, subs, 2) {
		t.Error("a blocked chat should be dropped")
	}
	if !has(t, subs, 3) || len(due(t, subs, "2026-11-01")) != 1 {
		t.Error("a temporary failure should keep the chat due for a retry")
	}
}

func TestLogsEventsButNotMessageText(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	sends := stubSend(t)
	bot, subs, _ := newBot(t)
	ctx := context.Background()
	subs.Add(1, "")
	subs.Add(2, "")
	sends.refuse[2] = `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`

	bot.HandleUpdate(ctx, start(1, telegram.ChatTypePrivate, "my private note"), at(1, 12))
	bot.Remind(ctx, at(1, 12))

	out := logs.String()
	for _, want := range []string{"chat 1: other message", "sending to 2 chats", "chat 2: removed", "sent 1 of 2"} {
		if !strings.Contains(out, want) {
			t.Errorf("logs miss %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "private note") || strings.Contains(out, "secret") {
		t.Errorf("logs leak message text or the token:\n%s", out)
	}
}

func TestIgnoresGroupChats(t *testing.T) {
	sends := stubSend(t)
	bot, subs, _ := newBot(t)

	bot.HandleUpdate(context.Background(), start(-5, "group", "/start"), at(1, 12))
	if has(t, subs, -5) || len(sends.texts) != 0 {
		t.Error("group chats should be ignored: Web App buttons only work in private chats")
	}
}

func TestReminderNamesTheLatestReport(t *testing.T) {
	sends := stubSend(t)
	dir := t.TempDir()
	subs := openSubs(t, filepath.Join(dir, "subs.json"))
	for name, body := range map[string]string{
		"2026-10-29-daily.json": `[{}]`,
		"2026-10-30-daily.json": `[{},{},{}]`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	subs.Add(1, "")

	services.NewTelegramBot(telegram.New(testToken), subs, dir, "https://example.com").Remind(context.Background(), at(1, 12))
	if !strings.Contains(sends.texts[1], "2026-10-30, 3 repos") {
		t.Errorf("reminder = %q", sends.texts[1])
	}
}

func TestProviderSendsWebAppButton(t *testing.T) {
	var path, body string
	stubTransport(t, func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(b)
		return jsonResponse(http.StatusOK, `{"ok":true,"result":{}}`), nil
	})

	err := telegram.New(testToken).SendWebAppMessage(context.Background(), 7, "hi", "Open", "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/bot"+testToken+"/sendMessage" {
		t.Errorf("path = %q", path)
	}
	want := `"reply_markup":{"inline_keyboard":[[{"text":"Open","web_app":{"url":"https://example.com"}}]]}`
	if !strings.Contains(body, want) {
		t.Errorf("body = %s", body)
	}
}

func TestProviderErrorsHideTheToken(t *testing.T) {
	stubTransport(t, func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})

	_, err := telegram.New(testToken).GetUpdates(context.Background(), 0)
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("error leaks the token: %v", err)
	}
}
