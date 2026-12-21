"""Summarize a Prism recording. Defaults to the newest automatic recording.

Compares the game with projection off and on, then breaks down Prism's cost.
"""
import argparse
import collections
import json
import os
import statistics
import sys
from pathlib import Path


def load(path):
    rows = []
    for line in path.read_text(encoding="utf-8").splitlines():
        try:
            rows.append(json.loads(line))
        except ValueError:
            # An interrupted recording can end with a partial line.
            continue
    # Trace events reach the file up to a second late. GPU rows have no time.
    order, last = [], 0
    for row in rows:
        last = row.get("t", last)
        order.append((last, row))
    order.sort(key=lambda item: item[0])
    return [row for _, row in order]


def quantile(values, q):
    values = sorted(values)
    return values[round(q * (len(values) - 1))] if values else float("nan")


def mean(values):
    return statistics.fmean(values) if values else float("nan")


class Group:
    """Everything observed with one projection mode and one game size."""

    def __init__(self):
        self.intervals, self.blocked, self.sync = [], [], collections.Counter()
        self.samples, self.frames, self.gpu = [], [], []
        self.latency, self.sizes = [], None
        self.presents = 0


def split(rows, background=False):
    """Group rows by state. Drop seconds with the game in the background."""
    groups = collections.OrderedDict()
    mode, sizes, window, focus = "off", None, None, True
    previous, waiting, dropped = None, {}, 0
    upcoming = [r for r in rows if r["k"] == "s"]
    if upcoming:
        window = (upcoming[0]["w"], upcoming[0]["h"])
        focus = bool(upcoming[0]["fg"])
    current = None
    for row in rows:
        kind = row["k"]
        if kind == "on":
            mode = row["mode"]
            sizes = (row["w"], row["h"], row["ow"], row["oh"])
            window = sizes[:2]
            previous, waiting = None, {}
        elif kind == "off":
            mode, sizes, previous, waiting = "off", None, None, {}
        elif kind == "s":
            if (row["w"], row["h"]) != window or bool(row["fg"]) != focus:
                previous = None
            window, focus = (row["w"], row["h"]), bool(row["fg"])
        if kind in ("start", "on", "off"):
            continue
        if not focus and not background:
            dropped += kind == "s"
            continue
        key = (mode, window)
        if key not in groups:
            groups[key] = Group()
        if groups[key] is not current:
            current, previous = groups[key], None
        current.sizes = sizes or current.sizes
        if kind == "s":
            current.samples.append(row)
        elif kind == "p":
            current.presents += 1
            current.blocked.append(row["b"])
            current.sync[row["v"]] += 1
            if previous is not None:
                current.intervals.append(row["t"] - previous)
            previous = row["t"]
        elif kind == "g":
            current.gpu.append(row)
        elif kind == "f":
            current.frames.append(row)
            waiting[row["pc"]] = row["cap"]
            captured = waiting.pop(row["sc"], None) if row["sc"] else None
            if captured is not None and current.samples:
                refresh = 1000 / (current.samples[-1]["hz"] or 60)
                shown = row["st"] - row["behind"] * refresh
                if 0 < shown - captured < 1000:
                    current.latency.append(shown - captured)
    return groups, dropped


def low(intervals):
    """Average frame rate over the slowest 1% of frames."""
    worst = sorted(intervals)[-max(1, len(intervals) // 100):]
    return 1000 / mean(worst)


def spread(values):
    return (f"p50 {quantile(values, .5):6.2f}   p95 {quantile(values, .95):6.2f}"
            f"   p99 {quantile(values, .99):6.2f}   max {max(values):7.2f} ms")


def describe(key, group):
    mode, window = key
    title = "Projection off" if mode == "off" else f"Prism {mode}"
    size = f"{window[0]}x{window[1]}" if window else "unknown size"
    if group.sizes:
        size += f" -> {group.sizes[2]}x{group.sizes[3]}"
    print(f"\n== {title} | {size} | {len(group.samples)} s sampled")
    if group.intervals:
        rate = 1000 / mean(group.intervals)
        median = quantile(group.intervals, .5)
        spikes = sum(x > max(2 * median, 25) for x in group.intervals)
        print(f"Game      {rate:.1f} fps   1% low {low(group.intervals):.1f} fps"
              f"   {spikes} stutters")
        print(f"  frame   {spread(group.intervals)}")
        print(f"  present {spread(group.blocked)}")
    if group.samples:
        use = {k: mean([s[k] for s in group.samples])
               for k in ("game", "prism", "dwm", "other", "codec", "cpu",
                         "clock", "vram", "free")}
        print(f"GPU 3D    game {use['game']:.0f}%   Prism {use['prism']:.0f}%"
              f"   DWM {use['dwm']:.0f}%   other {use['other']:.0f}%"
              f"   video engine {use['codec']:.0f}%")
        print(f"System    CPU {use['cpu']:.0f}%   CPU clock {use['clock']:.0f}%"
              f" of nominal   VRAM in use {use['vram']:.0f} MB"
              f"   free RAM {use['free']:.0f} MB")
    if group.frames:
        frames = group.frames
        print(f"Prism     {len(frames)} frames"
              f"   {sum(f['skip'] for f in frames)} stale frames replaced")
        if group.presents:
            print(f"  captured {len(frames) / group.presents:.0%} of game frames")
        print(f"  pickup  {spread([max(0, f['t'] - f['arr']) for f in frames])}")
        print(f"  CPU     {spread([f['draw'] for f in frames])}")
        print(f"  present {spread([f['pres'] for f in frames])}")
        waits = [f["wait"] for f in frames if f["wait"]]
        if waits:
            print(f"  SDK wait {spread(waits)}")
            print(f"  FSR GPU {spread([f['fsr'] for f in frames if f['wait']])}")
    if group.latency:
        print(f"  capture to screen {spread(group.latency)}")
    if group.gpu:
        for name in ("prep", "sdk", "scale", "copy"):
            values = [g[name] for g in group.gpu]
            if quantile(values, .95) > .01:
                print(f"  GPU {name:5} {spread(values)}")


def findings(groups):
    notes = []
    for (mode, window), group in groups.items():
        if not group.samples:
            continue
        last = group.samples[-1]
        if window == (last["dw"], last["dh"]):
            notes.append(f"{window[0]}x{window[1]} already fills the display. "
                         "Prism cannot raise performance at this size.")
        if mode == "off" and group.intervals:
            total = mean([s["game"] + s["prism"] + s["dwm"] + s["other"]
                          for s in group.samples])
            steady = quantile(group.intervals, .95) < \
                1.15 * quantile(group.intervals, .5)
            if total >= 93:
                notes.append(f"GPU limited ({total:.0f}% busy). A smaller game "
                             "window should raise the frame rate.")
            elif steady:
                notes.append("Steady frame times suggest a frame cap or VSync.")
            else:
                notes.append(f"GPU only {total:.0f}% busy without a steady cap. "
                             "The CPU probably limits the frame rate, so a "
                             "smaller window alone may gain little.")
        if group.frames and group.intervals:
            rate = 1000 / mean(group.intervals)
            possible = group.presents * min(1, last["hz"] / rate)
            missed = 1 - len(group.frames) / possible
            if missed > .1:
                notes.append(f"{mode}: Prism missed {missed:.0%} of the frames "
                             "the display could show.")
        if group.frames:
            pickup = quantile([f["t"] - f["arr"] for f in group.frames], .5)
            if pickup > 2:
                notes.append(f"{mode}: captured frames wait {pickup:.1f} ms "
                             "before Prism picks them up.")
        waits = [f for f in group.frames if f["wait"] and f["fsr"]]
        if waits:
            extra = quantile([f["wait"] - f["fsr"] for f in waits], .5)
            if extra > 2:
                notes.append(f"{mode}: DX11/DX12 synchronization and GPU "
                             f"contention add {extra:.1f} ms to each dispatch.")
        base = groups.get(("off", window))
        # A few seconds of each state are too noisy to compare.
        if mode != "off" and group.intervals and base and \
                min(len(base.samples), len(group.samples)) >= 10:
            before, after = mean(base.intervals), mean(group.intervals)
            notes.append(f"{mode} at {window[0]}x{window[1]}: game "
                         f"{1000 / before:.1f} -> {1000 / after:.1f} fps "
                         f"({before / after - 1:+.0%}) while projecting.")
    print("\n== Findings")
    for note in dict.fromkeys(notes):
        print("-", note)
    if not notes:
        print("- Not enough data. Record at least a few seconds in the game.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("recording", nargs="?", type=Path)
    parser.add_argument("--check", metavar="KINDS",
                        help="fail unless every comma-separated row kind exists")
    parser.add_argument("--background", action="store_true",
                        help="keep the time when the window had no focus")
    options = parser.parse_args()
    path = options.recording
    if path is None:
        folder = Path(os.environ.get("LOCALAPPDATA", "")) / "Prism" / "logs"
        path = max(folder.glob("prism-*.jsonl"), default=None,
                   key=lambda p: p.stat().st_mtime)
        if path is None:
            sys.exit("No recording found. Press Ctrl+Alt+F8 in the game first.")
    rows = load(path)
    if options.check:
        counts = collections.Counter(row["k"] for row in rows)
        print(dict(counts))
        missing = [k for k in options.check.split(",") if not counts[k]]
        if missing:
            sys.exit(f"Missing rows: {', '.join(missing)}")
        return
    if not rows or rows[0]["k"] != "start":
        sys.exit("Not a Prism recording.")
    if not rows[0]["presents"]:
        print("Game frame times were unavailable during this recording.")
    print(f"{path.name}: {rows[-1].get('t', 0) / 1000:.0f} s")
    groups, dropped = split(rows, options.background)
    for key, group in groups.items():
        describe(key, group)
    findings(groups)
    if dropped:
        print(f"- Ignored {dropped} s with the game in the background.")


if __name__ == "__main__":
    main()
