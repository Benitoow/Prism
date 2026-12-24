export type Choice = { name: string; label: string };
export type Settings = {
  frames: string;
  upscaling: string;
  sharpness: number;
  images: number;
};
export type Profile = Settings & { native: boolean; adaptive: boolean };
export type Hello = {
  gpu: string;
  version: string;
  protocol: number;
  driver: string;
  frames: Choice[];
  upscaling: Choice[];
  settings: Settings;
  hotkeys: { keys: string; do: string; free: boolean }[];
  amd?: string;
};
export type Source = {
  window: number;
  program: string;
  title: string;
  width: number;
  height: number;
};
export type State = {
  state: string;
  window?: number;
  frames?: string;
  upscaling?: string;
  refresh?: number;
};
export type Stats = {
  captured: number;
  created: number;
  shown: number;
  delay: number;
  gpu: Record<string, number>;
};
export type Report = {
  seconds: number;
  findings: string[];
  groups: { name: string; seconds: number; prism?: { shown: number } }[];
};

declare global {
  interface Window {
    go: {
      main: {
        Bridge: {
          Ready(): Promise<void>;
          Send(order: string): Promise<void>;
          Focus(handle: number): Promise<void>;
          Legacy(name: string): Promise<string>;
        };
      };
    };
    runtime: {
      EventsOn(name: string, fn: (line: string) => void): () => void;
      WindowMinimise(): void;
      WindowToggleMaximise(): void;
      Quit(): void;
    };
  }
}
export const bridge = window.go.main.Bridge;
let serial = 0;
const pending = new Map<
  number,
  { resolve: (value: unknown) => void; reject: (reason: string) => void }
>();

export function connect(receive: (event: string, data: unknown) => void) {
  const off = window.runtime.EventsOn("engine", (line) => {
    const { event, id, data, error } = JSON.parse(line);
    if (event === "reply") {
      const job = pending.get(id);
      pending.delete(id);
      if (error) job?.reject(error);
      else job?.resolve(data);
    } else receive(event, data);
  });
  void bridge.Ready();
  return off;
}

export function order<T = void>(
  action: string,
  fields: object = {},
): Promise<T> {
  const id = ++serial;
  return new Promise<T>((resolve, reject) => {
    const timeout = window.setTimeout(
      () => {
        pending.delete(id);
        reject("Engine response timed out.");
      },
      action === "bench" || action === "test" ? 180000 : 15000,
    );
    pending.set(id, {
      resolve: (value) => {
        clearTimeout(timeout);
        resolve(value as T);
      },
      reject: (reason) => {
        clearTimeout(timeout);
        reject(reason);
      },
    });
    bridge.Send(JSON.stringify({ id, do: action, ...fields })).catch((err) => {
      pending.delete(id);
      clearTimeout(timeout);
      reject(err);
    });
  });
}

export function profileKey(program: string) {
  return "prism/profile/" + program.toLowerCase();
}
export async function loadProfile(
  program: string,
  hello: Hello,
): Promise<Profile> {
  const defaults = { ...hello.settings, native: true, adaptive: true };
  if (!program) return defaults;
  const stored = localStorage.getItem(profileKey(program));
  let profile: Profile = defaults;
  if (stored) profile = { ...defaults, ...JSON.parse(stored) };
  else {
    const legacy = await bridge.Legacy(program);
    if (legacy) {
      const old = JSON.parse(legacy);
      profile = {
        native: old.Output === 0,
        adaptive: old.Limit === 0,
        sharpness: old.Sharpness,
        images: old.Limit ? old.Limit + 1 : 4,
        upscaling: old.Scale
          ? (hello.upscaling[1]?.name ?? "spatial")
          : "spatial",
        frames: ["off", "prism", "amd"][old.Frames] ?? "off",
      };
    }
  }
  if (!hello.frames.some((c) => c.name === profile.frames))
    profile.frames = "prism";
  if (!hello.upscaling.some((c) => c.name === profile.upscaling))
    profile.upscaling = "spatial";
  return profile;
}
