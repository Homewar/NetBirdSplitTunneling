import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import "./style.css";

type Rule = { id: string; name: string; path: string; enabled: boolean };
type Profile = {
  applications: Rule[] | null;
  network?: { vpnInterfaceGuid?: string; physicalInterfaceGuid?: string };
};
type Family = {
  exitRouteConfirmed: boolean;
  exclusionAvailable: boolean;
  driverPolicy: string;
  reason?: string;
  tunnelAddress?: string;
  physicalAddress?: string;
};
type Plan = { ipv4: Family; ipv6: Family };
type Entry = { Name: string; Path: string; PID?: number };
type Adapter = {
  Name: string;
  GUID: string;
  Index: number;
  Up: boolean;
  Physical: boolean;
  Addresses: string[] | null;
};
type Route = { Index: number; Prefix: string; Gateway: string; Metric: number };
type Table = { Adapters: Adapter[] | null; Routes: Route[] | null };
type Snapshot = {
  NetBird: { Connection: string; Version: string; Error?: string };
  Driver: {
    Service: string;
    VerifiedVersion: string;
    Conflict?: string;
    Error?: string;
    Win32ExitCode?: number;
  };
  Plan: Plan;
  Profile: Profile;
  Session: {
    Active: boolean;
    RecoveryRequired: boolean;
    LastError?: string;
    Plan?: Plan;
  };
  Manager: string;
  NetworkError: string;
  SessionError: string;
  ProfileError: string;
};
interface Backend {
  Status(): Promise<Snapshot>;
  Choose(): Promise<void>;
  Add(paths: string[]): Promise<void>;
  Remove(id: string): Promise<void>;
  SetRule(id: string, on: boolean): Promise<void>;
  Browse(kind: string): Promise<Entry[]>;
  Adapters(): Promise<Table>;
  SelectAdapters(vpn: string, physical: string): Promise<void>;
  Control(command: string): Promise<void>;
  Export(): Promise<void>;
}
declare global {
  interface Window {
    go?: { main: { App: Backend } };
    runtime?: {
      OnFileDrop(
        cb: (x: number, y: number, p: string[]) => void,
        target: boolean,
      ): void;
      OnFileDropOff(): void;
    };
  }
}
const api = () => {
  const b = window.go?.main.App;
  if (!b)
    throw new Error(
      "Подключитесь через приложение NetBird Split Tunnel для Windows.",
    );
  return b;
};
const format = (e: unknown) => (e instanceof Error ? e.message : String(e));
const pages = ["Обзор", "Приложения", "Настройки", "Диагностика"] as const;
type Page = (typeof pages)[number];
type Theme = "system" | "dark" | "light";
const displayState = (s?: string) =>
  ({ running: "Запущена", stopped: "Остановлена", absent: "Отсутствует" })[
    s ?? ""
  ] ??
  (s || "—");

function App() {
  const [page, setPage] = useState<Page>("Обзор");
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [table, setTable] = useState<Table>();
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [query, setQuery] = useState("");
  const [picker, setPicker] = useState<{ kind: string; entries: Entry[] }>();
  const [pickQuery, setPickQuery] = useState("");
  const [theme, setTheme] = useState<Theme>(
    () => (localStorage.getItem("theme") as Theme) || "system",
  );
  const refreshing = useRef(false);
  const actionRunning = useRef(false);

  async function refresh() {
    if (refreshing.current) return;
    refreshing.current = true;
    try {
      setSnapshot(await api().Status());
    } catch (e) {
      setError(format(e));
    } finally {
      refreshing.current = false;
    }
  }
  async function readTable() {
    try {
      setTable(await api().Adapters());
    } catch (e) {
      setError(format(e));
    }
  }
  async function act(label: string, work: () => Promise<void>, message = "") {
    if (actionRunning.current) return;
    actionRunning.current = true;
    setBusy(label);
    setError("");
    setNotice("");
    try {
      await work();
      setNotice(message);
    } catch (e) {
      setError(format(e));
    } finally {
      actionRunning.current = false;
      setBusy("");
      await refresh();
    }
  }
  useEffect(() => {
    void refresh();
    const timer = setInterval(() => {
      if (!actionRunning.current) void refresh();
    }, 7000);
    window.runtime?.OnFileDrop((_x, _y, paths) => {
      void act("Добавление", () => api().Add(paths));
    }, true);
    return () => {
      clearInterval(timer);
      window.runtime?.OnFileDropOff();
    };
  }, []);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    localStorage.setItem("theme", theme);
  }, [theme]);
  useEffect(() => {
    if (page === "Настройки" || page === "Диагностика") void readTable();
  }, [page]);
  useEffect(() => {
    if (!picker) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setPicker(undefined);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [picker]);

  const rules = snapshot?.Profile?.applications ?? [];
  const active = snapshot?.Session.Active ?? false;
  const enabledCount = rules.filter((r) => r.enabled).length;
  const driverOK = Boolean(
    snapshot?.Driver.VerifiedVersion &&
    !snapshot.Driver.Conflict &&
    !snapshot.Driver.Error,
  );
  const ipv4 = snapshot?.Plan.ipv4;
  const ipv6 = snapshot?.Plan.ipv6;
  const canStart =
    driverOK &&
    snapshot?.Manager === "running" &&
    !snapshot.SessionError &&
    !snapshot.Session.RecoveryRequired &&
    enabledCount > 0 &&
    (ipv4?.exclusionAvailable || ipv6?.exclusionAvailable);
  const toggleReason = !snapshot
    ? "Получаем состояние системы"
    : snapshot.Manager !== "running"
      ? "Запустите службу NetBirdSplitTunnel"
      : snapshot.SessionError
        ? "Нет связи со службой"
        : snapshot.Session.RecoveryRequired
          ? "Выполните сброс в диагностике"
          : !driverOK
            ? "Проверьте драйвер в диагностике"
            : !enabledCount
              ? "Добавьте и включите хотя бы одно правило"
              : !(ipv4?.exclusionAvailable || ipv6?.exclusionAvailable)
                ? "Требуется Exit Node и физический выход"
                : "";
  const filtered = rules.filter((r) =>
    (r.name + " " + r.path).toLowerCase().includes(query.trim().toLowerCase()),
  );
  const editNote = active
    ? "Изменения вступят в силу после повторного включения."
    : "Приложения с включённым правилом выходят напрямую при активном Exclude.";

  function browse(kind: string) {
    void act("Поиск приложений", async () => {
      setPickQuery("");
      setPicker({ kind, entries: (await api().Browse(kind)) ?? [] });
    });
  }
  function saveAdapter(kind: "vpn" | "physical", value: string) {
    const selected = snapshot?.Profile.network;
    void act(
      "Сохранение",
      () =>
        api().SelectAdapters(
          kind === "vpn" ? value : (selected?.vpnInterfaceGuid ?? ""),
          kind === "physical" ? value : (selected?.physicalInterfaceGuid ?? ""),
        ),
      "Интерфейсы сохранены",
    );
  }
  const errors = [
    snapshot?.ProfileError,
    snapshot?.SessionError,
    snapshot?.Session.LastError,
  ].filter(Boolean);
  return (
    <div className="shell">
      <aside>
        <div className="brand">
          <span className="brand-mark" aria-hidden="true">
            ⇄
          </span>
          <div>
            <strong>NetBird</strong>
            <small>Split Tunnel</small>
          </div>
        </div>
        <nav aria-label="Разделы">
          {pages.map((p, i) => (
            <button
              key={p}
              className={page === p ? "nav selected" : "nav"}
              aria-current={page === p ? "page" : undefined}
              onClick={() => setPage(p)}
            >
              <span aria-hidden="true">{["◫", "▦", "⚙", "≋"][i]}</span>
              {p}
            </button>
          ))}
        </nav>
        <div className="sidebar-end">
          <span
            className={
              "dot " +
              (snapshot?.NetBird.Connection === "Connected" ? "good" : "")
            }
          ></span>
          {snapshot?.NetBird.Connection === "Connected"
            ? "NetBird подключён"
            : "NetBird"}
          <small>{snapshot?.NetBird.Version ?? ""}</small>
        </div>
      </aside>
      <main>
        <header>
          <div>
            <h1>{page}</h1>
            <p>
              {page === "Обзор"
                ? "Маршруты и состояние разделения трафика"
                : page === "Приложения"
                  ? "Управление исключениями по пути EXE"
                  : page === "Настройки"
                    ? "Оформление и выбор сетевых интерфейсов"
                    : "Драйвер, служба и таблица маршрутов"}
            </p>
          </div>
          <button
            className="secondary"
            disabled={!!busy}
            onClick={() =>
              void act("Обновление", async () => {
                if (page === "Диагностика" || page === "Настройки")
                  await readTable();
              })
            }
          >
            ↻ Обновить
          </button>
        </header>
        <div aria-live="polite">
          {(busy || notice) && <div className="banner">{busy || notice}</div>}
        </div>
        {(error || errors.length > 0) && (
          <div className="banner error" role="alert">
            {[error, ...errors].filter(Boolean).join(" · ")}
          </div>
        )}
        {page === "Обзор" && (
          <>
            <section className="hero">
              <div className="hero-content">
                <span className={"pill " + (active ? "positive" : "")}>
                  {active ? "Активно" : "Выключено"}
                </span>
                <h2>Разделение трафика</h2>
                <p>
                  Правила Exclude направляют выбранные приложения напрямую.
                  Остальной трафик следует маршрутам NetBird и Windows.
                </p>
                <div className="hero-actions">
                  <button
                    className={active ? "secondary" : "primary"}
                    disabled={!!busy || (!active && !canStart)}
                    onClick={() =>
                      void act(
                        active ? "Отключение" : "Включение",
                        () => api().Control(active ? "disable" : "enable"),
                        active ? "Разделение отключено" : "Разделение включено",
                      )
                    }
                  >
                    {active ? "Отключить" : "Включить"}
                  </button>
                  <button
                    className="plain"
                    onClick={() => setPage("Приложения")}
                  >
                    Правила →
                  </button>
                </div>
                {!active && toggleReason && (
                  <small className="reason">{toggleReason}</small>
                )}
              </div>
              <div className="route-art" aria-hidden="true">
                <div className="tracks">
                  <i />
                  <i />
                  <i />
                  <i />
                </div>
                <span className="track-label vpn">NetBird</span>
                <span className="track-label direct">Напрямую</span>
                <span className="track-start">⇄</span>
              </div>
            </section>
            <div className="cards">
              <Metric
                label="NetBird"
                value={
                  snapshot?.NetBird.Connection === "Connected"
                    ? "Подключён"
                    : "Нет подключения"
                }
                detail={snapshot?.NetBird.Version}
              />
              <Metric
                label="Драйвер"
                value={
                  driverOK
                    ? "Готов"
                    : snapshot?.Driver.Conflict
                      ? "Конфликт"
                      : displayState(snapshot?.Driver.Service)
                }
                detail={snapshot?.Driver.VerifiedVersion}
              />
              <Metric
                label="Правила"
                value={String(enabledCount)}
                detail={`Всего ${rules.length}`}
              />
            </div>
            <section className="panel">
              <h2>Семейства IP</h2>
              <div className="family-grid">
                <FamilyCard
                  name="IPv4"
                  data={(active ? snapshot?.Session.Plan?.ipv4 : ipv4) ?? ipv4}
                />
                <FamilyCard
                  name="IPv6"
                  data={(active ? snapshot?.Session.Plan?.ipv6 : ipv6) ?? ipv6}
                />
              </div>
            </section>
          </>
        )}
        {page === "Приложения" && (
          <section
            className="panel drop-target"
            aria-label="Правила приложений"
          >
            <div className="section-head">
              <div>
                <h2>Исключения</h2>
                <p>{editNote}</p>
              </div>
              <button
                className="primary"
                disabled={!!busy}
                onClick={() => void act("Выбор файлов", () => api().Choose())}
              >
                ＋ Добавить EXE
              </button>
            </div>
            <div className="toolbar">
              <input
                aria-label="Поиск правил"
                placeholder="Найти по имени или пути"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              <button
                className="secondary"
                disabled={!!busy}
                onClick={() => browse("processes")}
              >
                Процессы
              </button>
              <button
                className="secondary"
                disabled={!!busy}
                onClick={() => browse("installed")}
              >
                Установленные
              </button>
            </div>
            {filtered.length === 0 ? (
              <div className="empty">
                {query.trim()
                  ? "Совпадений нет"
                  : "Выберите EXE или перетащите файлы сюда."}
              </div>
            ) : (
              <ul className="rules">
                {filtered.map((r) => (
                  <li key={r.id}>
                    <span className="app-mark" aria-hidden="true">
                      {r.name.slice(0, 1).toUpperCase()}
                    </span>
                    <div className="rule-text">
                      <strong>{r.name}</strong>
                      <small title={r.path}>{r.path}</small>
                    </div>
                    <label className="switch">
                      <input
                        type="checkbox"
                        checked={r.enabled}
                        disabled={!!busy}
                        aria-label={`Правило ${r.name}`}
                        onChange={(e) => {
                          const on = e.target.checked;
                          void act("Сохранение", () => api().SetRule(r.id, on));
                        }}
                      />
                      <span />
                    </label>
                    <button
                      className="secondary remove"
                      disabled={!!busy}
                      aria-label={`Удалить ${r.name}`}
                      title="Удалить правило"
                      onClick={() =>
                        void act("Удаление", () => api().Remove(r.id))
                      }
                    >
                      ×
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}
        {page === "Настройки" && (
          <>
            <section className="panel settings">
              <h2>Оформление</h2>
              <label>
                Тема
                <select
                  value={theme}
                  onChange={(e) => setTheme(e.target.value as Theme)}
                >
                  <option value="system">Системная</option>
                  <option value="dark">Тёмная</option>
                  <option value="light">Светлая</option>
                </select>
              </label>
            </section>
            <section className="panel settings">
              <h2>Интерфейсы</h2>
              {active && <p>{editNote}</p>}
              <AdapterSelect
                title="Интерфейс NetBird"
                value={snapshot?.Profile.network?.vpnInterfaceGuid ?? ""}
                choices={(table?.Adapters ?? []).filter((a) => !a.Physical)}
                disabled={!!busy || !table || !snapshot}
                onChange={(v) => saveAdapter("vpn", v)}
              />
              <AdapterSelect
                title="Физический интерфейс"
                value={snapshot?.Profile.network?.physicalInterfaceGuid ?? ""}
                choices={(table?.Adapters ?? []).filter((a) => a.Physical)}
                disabled={!!busy || !table || !snapshot}
                onChange={(v) => saveAdapter("physical", v)}
              />
            </section>
          </>
        )}
        {page === "Диагностика" && (
          <>
            <section className="panel">
              <div className="section-head">
                <div>
                  <h2>Служба и драйвер</h2>
                  <p>
                    Служба управления —{" "}
                    {displayState(snapshot?.Manager).toLowerCase()} · Драйвер —{" "}
                    {displayState(snapshot?.Driver.Service).toLowerCase()}
                  </p>
                </div>
                <button
                  className="secondary"
                  disabled={!!busy}
                  onClick={() => void act("Экспорт", () => api().Export())}
                >
                  Экспорт JSON
                </button>
              </div>
              {[
                snapshot?.NetworkError,
                snapshot?.NetBird.Error,
                snapshot?.Driver.Conflict,
                snapshot?.Driver.Error,
              ]
                .filter(Boolean)
                .map((x, i) => (
                  <p className="diagnostic-error" key={i}>
                    {x}
                  </p>
                ))}
              {snapshot?.Driver.Win32ExitCode ? (
                <p>Код SCM: {snapshot.Driver.Win32ExitCode}</p>
              ) : null}
              <button
                className="secondary"
                disabled={!!busy || snapshot?.Manager !== "running"}
                onClick={() => {
                  if (
                    !active ||
                    window.confirm(
                      "Завершить активную сессию и сбросить правила драйвера?",
                    )
                  )
                    void act(
                      "Сброс",
                      () => api().Control("reset"),
                      "Состояние драйвера сброшено",
                    );
                }}
              >
                Сбросить сессию
              </button>
            </section>
            <section className="panel">
              <h2>Сетевые адаптеры</h2>
              <div className="scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Интерфейс</th>
                      <th>Индекс</th>
                      <th>Состояние</th>
                      <th>Адреса</th>
                    </tr>
                  </thead>
                  <tbody>
                    {table?.Adapters?.map((a) => (
                      <tr key={a.GUID}>
                        <td>{a.Name}</td>
                        <td>{a.Index}</td>
                        <td>{a.Up ? "Подключён" : "Отключён"}</td>
                        <td>{a.Addresses?.join(", ") || "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
            <section className="panel">
              <h2>Таблица маршрутов</h2>
              <div className="scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Назначение</th>
                      <th>Шлюз</th>
                      <th>Интерфейс</th>
                      <th>Метрика</th>
                    </tr>
                  </thead>
                  <tbody>
                    {table?.Routes?.map((r, i) => (
                      <tr key={i}>
                        <td>{r.Prefix}</td>
                        <td>{r.Gateway}</td>
                        <td>{r.Index}</td>
                        <td>{r.Metric}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          </>
        )}
      </main>
      {picker && (
        <div className="modal-backdrop" onClick={() => setPicker(undefined)}>
          <section
            className="modal panel"
            role="dialog"
            aria-modal="true"
            aria-label={
              picker.kind === "processes"
                ? "Процессы"
                : "Установленные приложения"
            }
            onClick={(e) => e.stopPropagation()}
          >
            <div className="section-head">
              <h2>
                {picker.kind === "processes"
                  ? "Процессы"
                  : "Установленные приложения"}
              </h2>
              <button
                className="secondary"
                onClick={() => setPicker(undefined)}
                aria-label="Закрыть"
              >
                ×
              </button>
            </div>
            <input
              aria-label="Поиск приложений"
              autoFocus
              placeholder="Найти приложение"
              value={pickQuery}
              onChange={(e) => setPickQuery(e.target.value)}
            />
            <div className="picker-list">
              {picker.entries
                .filter(
                  (e) =>
                    e.Path &&
                    (e.Name + " " + e.Path)
                      .toLowerCase()
                      .includes(pickQuery.trim().toLowerCase()),
                )
                .map((e, i) => (
                  <button
                    key={e.Path + ":" + i}
                    className="pick-entry"
                    onClick={() => {
                      setPicker(undefined);
                      void act("Добавление", () => api().Add([e.Path]));
                    }}
                  >
                    <strong>{e.Name}</strong>
                    <small>{e.Path}</small>
                    <span aria-hidden="true">＋</span>
                  </button>
                ))}
            </div>
          </section>
        </div>
      )}
    </div>
  );
}
function Metric({
  label,
  value,
  detail,
}: {
  label: string;
  value: string;
  detail?: string;
}) {
  return (
    <section className="metric">
      <span>{label}</span>
      <strong>{value}</strong>
      {detail && <small>{detail}</small>}
    </section>
  );
}
function FamilyCard({ name, data }: { name: string; data?: Family }) {
  return (
    <div className="family">
      <div>
        <strong>{name}</strong>
        <span
          className={"pill " + (data?.exclusionAvailable ? "positive" : "")}
        >
          {data?.exclusionAvailable
            ? "Exclude доступен"
            : data?.driverPolicy === "block_tunnel"
              ? "Блокировка в туннеле"
              : "Обычный маршрут"}
        </span>
      </div>
      <small>
        {data?.reason ??
          (data?.physicalAddress
            ? `Прямой выход · ${data.physicalAddress}`
            : "—")}
      </small>
    </div>
  );
}
function AdapterSelect({
  title,
  value,
  choices,
  disabled,
  onChange,
}: {
  title: string;
  value: string;
  choices: Adapter[];
  disabled: boolean;
  onChange: (v: string) => void;
}) {
  return (
    <label>
      {title}
      <select
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      >
        <option value="">Автоматически</option>
        {value && !choices.some((a) => a.GUID === value) && (
          <option value={value}>{value} (недоступен)</option>
        )}
        {choices.map((a) => (
          <option key={a.GUID} value={a.GUID}>
            {a.Name} · {a.Index}
          </option>
        ))}
      </select>
    </label>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
