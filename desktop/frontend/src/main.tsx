import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Activity,
  AudioLines,
  ChevronDown,
  CircleHelp,
  Cpu,
  Gauge,
  Layers3,
  Maximize,
  Minus,
  Monitor,
  Play,
  RefreshCw,
  SlidersHorizontal,
  Square,
  X,
  Zap,
  ScanLine,
  Circle,
  Check,
  ChevronRight,
} from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogDescription,
} from "./components/ui/dialog";
import { GlassIconReveal } from "./components/ui/liquid-glass-logo-reveal";
import {
  bridge,
  connect,
  loadProfile,
  order,
  profileKey,
  type Hello,
  type Profile,
  type Report,
  type Settings,
  type Source,
  type State,
  type Stats,
} from "./engine";
import "./style.css";

const logo =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 44 44"><path d="M3 38L22 5L41 38Z M14 38L27.5 14.5 M25 38L33 24" fill="none" stroke="white" stroke-width="3.1" stroke-linejoin="round"/></svg>';

const shortcuts: Record<string, string> = {
  toggle: "Start or stop with the focused window",
  frames: "Change frame generation",
  upscaling: "Change image processing",
  sharpness: "Change sharpness",
  record: "Start or stop a recording",
  quit: "Quit Prism",
};

function Brand() {
  return (
    <div className="brand">
      <GlassIconReveal
        logo={logo}
        className="mark"
        look="dark"
        background="#060616"
        plateColor="#292046"
        logoColor="#ffffff"
        iconPlate
        keepPlate
        tileSize={48}
        logoScale={0.84}
        finalScale={0.95}
        label="Prism"
        loop={false}
        speed={1.6}
      />
      Prism
    </div>
  );
}

function GaugeRing({
  name,
  value,
  portion,
  icon: Icon,
  color,
  tip,
}: {
  name: string;
  value: string;
  portion: number;
  icon: typeof Monitor;
  color: string;
  tip: string;
}) {
  return (
    <div className="meter" title={tip}>
      <div className="dial">
        <svg viewBox="0 0 48 48" aria-hidden="true">
          <circle cx="24" cy="24" r="21" stroke="#343447" />
          <circle
            cx="24"
            cy="24"
            r="21"
            stroke={color}
            pathLength="100"
            strokeDasharray={Math.max(0, Math.min(100, portion * 100)) + " 100"}
          />
        </svg>
        <Icon size={20} />
      </div>
      <strong>{value}</strong>
      <small>{name}</small>
    </div>
  );
}

function Meters({ stats }: { stats?: Stats }) {
  const gpu = Object.values(stats?.gpu ?? {}).reduce((a, b) => a + b, 0);
  const source = stats?.captured ?? 0,
    generated = stats?.created ?? 0,
    total = Math.max(1, source + generated);
  return (
    <aside aria-label="Last sample">
      <GaugeRing
        icon={Monitor}
        name="Captured/s"
        color="var(--ice)"
        value={source ? source.toFixed(0) : "—"}
        portion={stats ? source / total : 1}
        tip="Source images captured per second"
      />
      <GaugeRing
        icon={Zap}
        name="Generated/s"
        color="var(--violet)"
        value={stats ? generated.toFixed(0) : "—"}
        portion={stats ? generated / total : 1}
        tip="Images created per second"
      />
      <GaugeRing
        icon={Cpu}
        name="GPU · ms"
        color="var(--pink)"
        value={gpu ? gpu.toFixed(2) : "—"}
        portion={stats ? (source * gpu) / 1000 : 1}
        tip="GPU time per capture, relative to the capture interval"
      />
    </aside>
  );
}

function App() {
  const [hello, setHello] = useState<Hello>();
  const [windows, setWindows] = useState<Source[]>([]);
  const [target, setTarget] = useState(0);
  const [state, setState] = useState<State>({ state: "connecting" });
  const [stats, setStats] = useState<Stats>();
  const [profile, setProfile] = useState<Profile>({
    frames: "prism",
    upscaling: "spatial",
    sharpness: 25,
    images: 4,
    native: true,
    adaptive: true,
  });
  const [search, setSearch] = useState("");
  const [modal, setModal] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [recording, setRecording] = useState(false);
  const [results, setResults] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [report, setReport] = useState<Report>();
  const [files, setFiles] = useState<{ file: string; time: string }[]>([]);
  const selected = windows.find((w) => w.window === target);
  const following = ["waiting", "projecting"].includes(state.state);
  const running = ["test", "bench"].includes(state.state);
  const locked = following || busy || running || !hello || loading;
  const latest = useRef<Settings | null>(null);
  const fail = (reason: unknown) => setNote(String(reason));

  async function refresh() {
    try {
      const list = await order<Source[]>("windows");
      const filtered = list.filter(
        (w) =>
          !["prism.desktop.exe", "prism.panel.exe"].includes(
            w.program.toLowerCase(),
          ),
      );
      setWindows(filtered);
      setTarget((old) => (filtered.some((w) => w.window === old) ? old : 0));
    } catch (e) {
      fail(e);
    }
  }
  useEffect(
    () =>
      connect((event, data) => {
        switch (event) {
          case "hello": {
            const info = data as Hello;
            if (info.protocol !== 1) {
              fail(
                "Incompatible engine. Rebuild Prism Desktop and the engine.",
              );
              break;
            }
            setHello(info);
            setProfile((p) => ({ ...p, ...info.settings }));
            if (info.hotkeys.some((h) => h.do === "toggle" && !h.free))
              fail("Shortcuts are taken. Close other copies of Prism.");
            void refresh();
            break;
          }
          case "state": {
            const next = data as State;
            setState(next);
            if (next.window) setTarget(next.window);
            if (next.state === "idle" && latest.current) void refresh();
            break;
          }
          case "settings":
            latest.current = data as Settings;
            setProfile((p) => ({ ...p, ...latest.current }));
            break;
          case "stats":
            setStats(data as Stats);
            break;
          case "recording":
            setRecording((data as { active: boolean }).active);
            break;
          case "note":
            fail(data);
            break;
          case "check": {
            const check = data as {
              name: string;
              passed: boolean;
              note: string;
            };
            setResults((rows) => [
              ...rows,
              (check.passed ? "Pass · " : "Failed · ") +
                check.name +
                "  " +
                check.note,
            ]);
            break;
          }
          case "bench": {
            const test = data as {
              size: number[];
              target: number[];
              frames: string;
              upscaling: string;
              total: number;
            };
            setResults((rows) => [
              ...rows,
              [
                test.size.join(" × ") + " → " + test.target.join(" × "),
                test.upscaling,
                test.frames,
                test.total.toFixed(2) + " ms",
              ].join(" · "),
            ]);
            break;
          }
        }
      }),
    [],
  );
  useEffect(() => {
    let cancelled = false;
    if (!hello || !selected) {
      setLoading(false);
      return;
    }
    setLoading(true);
    loadProfile(selected.program, hello)
      .then((p) => {
        if (!cancelled)
          setProfile({ ...p, ...(following ? latest.current : null) });
      })
      .catch(fail)
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [hello, selected?.program, target]);
  function change(p: Partial<Profile>) {
    setProfile((old) => ({ ...old, ...p }));
  }
  async function launch() {
    setBusy(true);
    setNote("");
    try {
      if (following) {
        await order("stop");
        return;
      }
      if (!selected) return;
      const { native, adaptive, ...settings } = profile;
      const fresh = await order<Source[]>("windows");
      if (
        !fresh.some(
          (w) => w.window === target && w.program === selected.program,
        )
      )
        throw Error("Window closed. Refresh the list.");
      await order("set", { settings });
      if (selected.program)
        localStorage.setItem(
          profileKey(selected.program),
          JSON.stringify(profile),
        );
      setStats(undefined);
      await order("start", { window: target, native, adaptive });
      await bridge.Focus(target);
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }
  async function tool(action: string) {
    setNote("");
    try {
      if (action === "bench" || action === "test") {
        setResults([]);
        setReport(undefined);
      }
      if (action === "recordings") {
        setFiles((await order("recordings")) ?? []);
        setReport(undefined);
        return;
      }
      await order(action, action === "record" ? { window: target } : {});
    } catch (e) {
      fail(e);
    }
  }
  const input = profile.frames === "prism";
  const matching = windows.filter((w) =>
    (w.title + " " + w.program)
      .toLowerCase()
      .includes(search.trim().toLowerCase()),
  );
  const guide = modal === "Guide";
  return (
    <div className="app">
      <div className="art" />
      <header>
        <Brand />
        <div className="nav">
          <button onClick={() => setModal("Tools")}>
            <Activity size={17} />
            Tools{recording && <i />}
          </button>
          <button
            aria-label="Projection guide"
            title="Projection guide"
            onClick={() => setModal("Guide")}
          >
            <CircleHelp size={18} />
          </button>
        </div>
        <div className="caption">
          <button
            aria-label="Minimize"
            onClick={() => window.runtime.WindowMinimise()}
          >
            <Minus />
          </button>
          <button
            aria-label="Maximize or restore"
            onClick={() => window.runtime.WindowToggleMaximise()}
          >
            <Maximize />
          </button>
          <button aria-label="Close" onClick={() => window.runtime.Quit()}>
            <X />
          </button>
        </div>
      </header>
      <main>
        <section className="launch">
          <label htmlFor="source">Game window</label>
          <div className="source">
            <button
              type="button"
              className="select picker"
              id="source"
              disabled={locked || recording}
              aria-haspopup="dialog"
              onClick={() => {
                setSearch("");
                setModal("Windows");
                void refresh();
              }}
            >
              <Monitor size={18} />
              <span>{selected?.title ?? "Select a running window"}</span>
              <ChevronDown />
            </button>
            <button
              className="icon"
              aria-label="Refresh windows"
              title="Refresh windows"
              disabled={locked || recording}
              onClick={refresh}
            >
              <RefreshCw size={17} />
            </button>
          </div>
          <button
            className="primary"
            onClick={launch}
            disabled={following ? busy : locked || !selected}
          >
            {following ? (
              <Square size={15} fill="currentColor" />
            ) : (
              <Play size={16} fill="currentColor" />
            )}
            {following
              ? "Stop projection"
              : busy
                ? "Starting…"
                : "Start projection"}
          </button>
          <p className="status" role="status">
            {note ||
              (following
                ? state.state === "waiting"
                  ? "Paused · Return to the game to resume."
                  : "Projecting · Controls sleep during play."
                : !hello
                  ? "Connecting to Prism…"
                  : selected
                    ? profile.native && profile.frames === "off"
                      ? "Only sharpening is on. Choose frame generation or Fill display for more."
                      : "Profile saves on start. Alt+Tab brings controls back."
                    : "Choose a windowed or borderless game.")}
          </p>
        </section>
        <section className="panel">
          <div className="heading">
            <h1>Rendering</h1>
            <SlidersHorizontal size={19} />
          </div>
          <fieldset disabled={locked}>
            <label>Output</label>
            <div className="segments">
              {[true, false].map((native) => (
                <button
                  key={String(native)}
                  aria-pressed={profile.native === native}
                  onClick={() => change({ native })}
                >
                  {native ? <Monitor /> : <ScanLine />}
                  {native ? "Follow window" : "Fill display"}
                </button>
              ))}
            </div>
            <p>
              {profile.native
                ? "Keeps the game's size and the pointer aligned."
                : "Enlarges the game. Clicks stay in the original window."}
            </p>
            <label htmlFor="upscale">Image processing</label>
            <div className="select">
              <Layers3 />
              <select
                id="upscale"
                value={profile.upscaling}
                onChange={(e) => change({ upscaling: e.target.value })}
              >
                {hello?.upscaling.map((c) => (
                  <option key={c.name} value={c.name}>
                    {c.label}
                  </option>
                ))}
              </select>
              <ChevronDown />
            </div>
            <label htmlFor="frames">Frame generation</label>
            <div className="select">
              <Zap />
              <select
                id="frames"
                value={profile.frames}
                onChange={(e) => change({ frames: e.target.value })}
              >
                {hello?.frames.map((c) => (
                  <option key={c.name} value={c.name}>
                    {c.label}
                  </option>
                ))}
              </select>
              <ChevronDown />
            </div>
            <label>Multiplier limit</label>
            <div className="segments caps">
              {[0, 2, 3, 4].map((n) => (
                <button
                  key={n}
                  disabled={!input}
                  aria-pressed={
                    input && (profile.adaptive ? n === 0 : n === profile.images)
                  }
                  onClick={() => change({ adaptive: !n, images: n || 4 })}
                >
                  {n ? n + "×" : "Auto"}
                </button>
              ))}
            </div>
            <label htmlFor="sharp">
              Sharpness <output>{profile.sharpness}%</output>
            </label>
            <input
              id="sharp"
              type="range"
              min="0"
              max="100"
              step="1"
              value={profile.sharpness}
              onChange={(e) => change({ sharpness: +e.target.value })}
              style={{
                background:
                  "linear-gradient(to right,#64eaff,#ab87ff " +
                  profile.sharpness +
                  "%,#ffffff24 " +
                  profile.sharpness +
                  "%)",
              }}
            />
          </fieldset>
          <button className="device" onClick={() => setModal("Tools")}>
            <Cpu size={16} />
            <span>{hello?.gpu || "Detecting GPU…"}</span>
            <ChevronRight size={14} />
          </button>
        </section>
      </main>
      <Meters stats={stats} />
      <Dialog
        open={!!modal}
        onOpenChange={(open) => {
          if (!open) setModal("");
        }}
      >
        {modal === "Windows" ? (
          <DialogContent className="sheet">
            <DialogTitle>Game window</DialogTitle>
            <DialogDescription>
              Choose a windowed or borderless game.
            </DialogDescription>
            <input
              type="search"
              className="search"
              placeholder="Search by title or executable"
              aria-label="Search windows"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <div className="choices">
              {matching.map((w) => (
                <button
                  key={w.window}
                  aria-label={w.title + " · " + w.program}
                  aria-pressed={target === w.window}
                  onClick={() => {
                    setTarget(w.window);
                    setNote("");
                    setStats(undefined);
                    setModal("");
                  }}
                >
                  <Monitor size={18} />
                  <span>
                    {w.title}
                    <small>{w.program}</small>
                  </span>
                  <small>
                    {w.width ? w.width + " × " + w.height : "Minimized"}
                  </small>
                </button>
              ))}
              {!matching.length && <p>No matching windows.</p>}
            </div>
          </DialogContent>
        ) : (
          <DialogContent className="sheet">
            <DialogTitle>
              {guide ? "Projection guide" : "Engine tools"}
            </DialogTitle>
            <DialogDescription>
              {guide
                ? "Choose a game, adjust rendering and press Start projection."
                : "Prism " +
                  (hello?.version ?? "") +
                  " · " +
                  (hello?.gpu ?? "Connecting")}
            </DialogDescription>
            {guide ? (
              <>
                <p>
                  Follow window keeps the size of the game and the mouse aligned.
                  Fill display enlarges the picture. Use a controller if menu clicks appear offset.
                </p>
                <p>
                  Auto reduces generation under load. During play the panel
                  exits to free memory. Switch away from the game to restore it.
                </p>
                {hello?.hotkeys.map((h) => (
                  <div className="row" key={h.do}>
                    <span>{shortcuts[h.do] ?? h.do}</span>
                    <kbd>
                      {h.keys}
                      {h.free ? "" : " · unavailable"}
                    </kbd>
                  </div>
                ))}
              </>
            ) : (
              <>
                <p>
                  {hello?.driver}
                  {hello?.amd ? " · Without AMD FSR: " + hello.amd : ""}
                </p>
                {stats && (
                  <p>
                    Last sample ·{" "}
                    {stats.shown
                      ? stats.shown.toFixed(1) + " displayed/s"
                      : "Display rate unavailable"}{" "}
                    ·{" "}
                    {stats.delay
                      ? stats.delay.toFixed(1) + " ms capture to screen"
                      : "Delay unavailable"}
                  </p>
                )}
                <div className="tools">
                  {running ? (
                    <button onClick={() => tool("stop")}>
                      Stop {state.state}
                    </button>
                  ) : (
                    <>
                      <button
                        disabled={following || recording}
                        onClick={() => tool("test")}
                      >
                        <Check />
                        Self-test
                      </button>
                      <button
                        disabled={following || recording}
                        onClick={() => tool("bench")}
                      >
                        <Gauge />
                        Benchmark
                      </button>
                      <button
                        disabled={!recording && !target}
                        onClick={() => tool("record")}
                      >
                        <Circle />
                        {recording ? "Stop recording" : "Record performance"}
                      </button>
                      <button onClick={() => tool("recordings")}>
                        <AudioLines />
                        Recordings
                      </button>
                    </>
                  )}
                </div>
                {note && <p role="status">{note}</p>}
                {results.map((r, i) => (
                  <div className="result" key={i}>
                    {r}
                  </div>
                ))}
                {files.map((f) => (
                  <button
                    className="file"
                    key={f.file}
                    onClick={() =>
                      order<Report>("report", { file: f.file })
                        .then(setReport)
                        .catch(fail)
                    }
                  >
                    {f.file.split(/[\\/]/).pop()}
                  </button>
                ))}
                {report && (
                  <div>
                    <strong>{report.seconds.toFixed(1)} seconds</strong>
                    {report.groups?.map((g, i) => (
                      <p key={i}>
                        {g.name} · {g.seconds}s{" "}
                        {g.prism?.shown
                          ? g.prism.shown.toFixed(1) + " displayed/s"
                          : ""}
                      </p>
                    ))}
                    {report.findings?.map((f) => (
                      <p key={f}>{f}</p>
                    ))}
                  </div>
                )}
              </>
            )}
          </DialogContent>
        )}
      </Dialog>
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
