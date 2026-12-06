import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { importWithApi, mockFetch } from "./testApi";

const uiLang = vi.hoisted(() => ({ current: "en" as "en" | "ru" }));
const setUILang = vi.hoisted(() => vi.fn());
vi.mock("./uiLang", () => ({ getStoredUILang: () => uiLang.current, setUILang }));

beforeEach(() => {
  uiLang.current = "en";
  setUILang.mockClear();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.useRealTimers();
});

const load = () => importWithApi(() => import("./miniappPrivateSend"));
const REPORT = "бег, 30 мин, интенсивность 3/5";

describe("sendMiniappPrivateText", () => {
  it("sends the workout report and returns the bot reply", async () => {
    const api = await load();
    const calls = mockFetch(() => ({ json: { ok: true, reply_text: " ✅ Отчёт принят! " } }));
    expect(await api.sendMiniappPrivateText("init", REPORT)).toEqual({ ok: true, replyParts: ["✅ Отчёт принят!"] });
    expect(calls[0]).toMatchObject({ path: "/api/miniapp/messages", method: "POST", body: { init_data: "init", text: REPORT } });
  });

  it("refuses to send without init data or API address", async () => {
    const api = await load();
    const calls = mockFetch(() => ({ json: { ok: true } }));
    expect(await api.sendMiniappPrivateText("  ", REPORT)).toMatchObject({ ok: false, error: expect.stringContaining("initData") });
    expect(calls).toHaveLength(0);
    const noApi = await importWithApi(() => import("./miniappPrivateSend"), "");
    expect(await noApi.sendMiniappPrivateText("init", REPORT)).toMatchObject({ ok: false, error: expect.stringContaining("VITE_MINIAPP_API_URL") });
  });

  it("reports network, server and moderation failures in words", async () => {
    const api = await load();
    mockFetch(() => ({ fail: true }));
    expect(await api.sendMiniappPrivateText("init", REPORT)).toMatchObject({ ok: false, error: expect.stringContaining("Network unavailable") });
    mockFetch(() => ({ status: 500, json: {} }));
    expect(await api.sendMiniappPrivateText("init", REPORT)).toEqual({ ok: false, error: "Error 500" });
    mockFetch(() => ({ status: 409, json: { error: "chat_mismatch" } }));
    expect(await api.sendMiniappPrivateText("init", REPORT)).toEqual({ ok: false, error: "chat_mismatch" });
    mockFetch(() => ({ status: 422, json: { error: "moderation_blocked", message: "Текст нарушает правила" } }));
    const blocked = await api.sendMiniappPrivateText("init", "плохой текст");
    expect(blocked.ok).toBe(false);
    expect(blocked.ok === false && blocked.error).not.toBe("moderation_blocked");
  });

  it("with a pending reply either returns at once or polls for Leo's answer", async () => {
    const api = await load();
    mockFetch(() => ({ json: { ok: true, pending: true } }));
    expect(await api.sendMiniappPrivateText("init", REPORT, { awaitReply: false })).toEqual({ ok: true, replyParts: [] });

    vi.useFakeTimers();
    const replies = ["", "Отличная пробежка!", "Так держать", "", ""];
    const calls = mockFetch((s) =>
      s.path.endsWith("/messages") ? { json: { ok: true, pending: true } } : { json: { ok: true, reply_text: replies.shift() ?? "" } },
    );
    const waiting = api.sendMiniappPrivateText("init", REPORT);
    await vi.advanceTimersByTimeAsync(1500 * 6);
    expect(await waiting).toEqual({ ok: true, replyParts: ["Отличная пробежка!", "Так держать"] });
    expect(calls.filter((c) => c.path.endsWith("/personal-reply/poll"))).toHaveLength(5);

    // Опрос упал — пользователю ошибка, а не вечное ожидание.
    mockFetch((s) => (s.path.endsWith("/messages") ? { json: { ok: true, pending: true } } : { status: 401, json: { error: "invalid_init_data" } }));
    const failing = api.sendMiniappPrivateText("init", REPORT);
    await vi.advanceTimersByTimeAsync(2000);
    expect(await failing).toEqual({ ok: false, error: "invalid_init_data" });
  });

  it("switches the app language when Leo changed it on request in chat", async () => {
    const api = await load();
    vi.useFakeTimers();
    const replies = [
      { ok: true, reply_text: "🌐 Готово! Теперь говорю с тобой по-русски", ui_lang: "ru" },
      { ok: true },
      { ok: true },
    ];
    mockFetch((s) => (s.path.endsWith("/messages") ? { json: { ok: true, pending: true } } : { json: replies.shift() ?? { ok: true } }));
    const waiting = api.sendMiniappPrivateText("init", "switch to Russian");
    await vi.advanceTimersByTimeAsync(1500 * 4);
    expect(await waiting).toEqual({ ok: true, replyParts: ["🌐 Готово! Теперь говорю с тобой по-русски"] });
    expect(setUILang).toHaveBeenCalledWith("ru");

    // Тот же язык или мусор — ничего не переключаем.
    setUILang.mockClear();
    replies.push({ ok: true, reply_text: "ok", ui_lang: "en" }, { ok: true }, { ok: true });
    const same = api.sendMiniappPrivateText("init", "hi");
    await vi.advanceTimersByTimeAsync(1500 * 4);
    await same;
    replies.push({ ok: true, reply_text: "ok", ui_lang: "de" }, { ok: true }, { ok: true });
    const junk = api.sendMiniappPrivateText("init", "hi");
    await vi.advanceTimersByTimeAsync(1500 * 4);
    await junk;
    expect(setUILang).not.toHaveBeenCalled();
  });

  it("says where to look when the server accepted the message without a reply", async () => {
    const api = await load();
    mockFetch(() => ({ json: { ok: true } }));
    const res = await api.sendMiniappPrivateText("init", "привет");
    expect(res.ok && res.replyParts[0]).toContain("Message sent to the bot");
  });
});

describe("sendMiniappTrainingWithPhoto", () => {
  const photo = new File([new Uint8Array([1, 2, 3])], "run.jpg", { type: "image/jpeg" });

  it("uploads the photo with the report and returns its public address", async () => {
    const api = await load();
    const calls = mockFetch(() => ({ json: { ok: true, reply_text: "✅ Отчёт принят!", photo_url: " https://cdn.test/run.jpg " } }));
    expect(await api.sendMiniappTrainingWithPhoto("init", REPORT, photo)).toEqual({
      ok: true,
      replyParts: ["✅ Отчёт принят!"],
      trainingPhotoUrl: "https://cdn.test/run.jpg",
    });
    expect(calls[0].path).toBe("/api/miniapp/workout");
    expect(calls[0].form?.get("init_data")).toBe("init");
    expect(calls[0].form?.get("text")).toBe(REPORT);
    expect((calls[0].form?.get("photo") as File).name).toBe("run.jpg");
  });

  it.each([
    ["media_not_configured", "aren't configured on the server"],
    ["unsupported_image", "Couldn't read the photo"],
    ["photo_too_large", "Maximum 6 MB"],
    ["invalid_multipart", "choosing the image again"],
  ])("explains %s to the user", async (code, text) => {
    const api = await load();
    mockFetch(() => ({ status: 400, json: { error: code } }));
    expect(await api.sendMiniappTrainingWithPhoto("init", REPORT, photo)).toMatchObject({ ok: false, error: expect.stringContaining(text) });
  });

  it("handles pending replies, network errors and missing init data", async () => {
    const api = await load();
    mockFetch(() => ({ json: { ok: true, pending: true, photo_url: "https://cdn.test/a.jpg" } }));
    expect(await api.sendMiniappTrainingWithPhoto("init", REPORT, photo, { awaitReply: false })).toEqual({
      ok: true,
      replyParts: [],
      trainingPhotoUrl: "https://cdn.test/a.jpg",
    });
    mockFetch(() => ({ fail: true }));
    expect(await api.sendMiniappTrainingWithPhoto("init", REPORT, photo)).toMatchObject({ ok: false, error: expect.stringContaining("Network unavailable") });
    expect(await api.sendMiniappTrainingWithPhoto("", REPORT, photo)).toMatchObject({ ok: false });
    mockFetch(() => ({ status: 503, json: {} }));
    expect(await api.sendMiniappTrainingWithPhoto("init", REPORT, photo)).toEqual({ ok: false, error: "Error 503" });
  });
});

describe("miniappPrivateSend in Russian", () => {
  it("explains failures in Russian when the user picked ru", async () => {
    uiLang.current = "ru";
    const api = await load();
    mockFetch(() => ({ fail: true }));
    expect(await api.sendMiniappPrivateText("init", REPORT)).toMatchObject({ ok: false, error: expect.stringContaining("Сеть недоступна") });
    mockFetch(() => ({ status: 500, json: {} }));
    expect(await api.sendMiniappPrivateText("init", REPORT)).toEqual({ ok: false, error: "Ошибка 500" });
    mockFetch(() => ({ json: { ok: true } }));
    const sent = await api.sendMiniappPrivateText("init", REPORT);
    expect(sent.ok && sent.replyParts[0]).toContain("Сообщение ушло боту");
  });
});
