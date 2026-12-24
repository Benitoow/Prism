# Control protocol

Another program can drive the Prism engine, for example a settings window. Start it with `--serve`, write orders to its standard input and read events from its standard output. Both use UTF-8 with one JSON object per line.

```text
> {"id":1,"do":"start","window":198012}
< {"event":"reply","id":1}
< {"event":"state","data":{"state":"waiting","window":198012}}
```

## Rules

- Start the process without a console window (`CREATE_NO_WINDOW`, or `CreateNoWindow` in .NET) and redirect both streams.
- Wait for `hello` before sending orders. If the graphics card is unsuitable, a `note` explains why and the process ends with code 1.
- Every order gets one `reply` with the same `id`. Its `error` is a sentence for the user. An order without `id` gets a reply without one.
- Replies and events share the stream. An event caused by an order may arrive before its reply.
- Closing the input ends the engine within three seconds, so it never outlives a crashed program.
- Read continuously. The engine never waits for a slow reader and drops messages when 256 of them are unread.
- A missing field means 0, false or empty. Sizes are `[width, height]` in pixels.
- Ignore unknown events and fields. `protocol` in `hello` grows when a message changes its meaning.
- After `start`, bring the game to the front yourself with `SetForegroundWindow`. Windows only allows that to the program in use. The projection begins once the game has the focus.

## Orders

| `do` | Fields | Effect |
|---|---|---|
| `windows` | | Reply with the open windows: `window`, `title`, `program`, `width` and `height`. Sizes are 0 while minimized |
| `start` | `window`, optional `native` and `adaptive` booleans | Follow a window. Without `window`, the focused one. Native follows the client rectangle. Adaptive lowers the image cap under sustained load. Both default to false |
| `stop` | | Stop following |
| `toggle` | | Stop, or start with the focused window |
| `set` | `settings` | Change the settings named in the object. Invalid values change nothing |
| `upscaling`, `frames`, `sharpness` | | Move one setting to its next value |
| `record` | `window` | Start or stop a recording |
| `recordings` | | Reply with the saved recordings, newest first: `file`, `bytes` and `time` |
| `report` | `file` | Reply with the analysis of a recording, by default the newest |
| `bench` | | Measure every feature. Refused during a projection. `stop` ends it early |
| `test` | | Check capture, scaling, motion and output. Same limits as `bench` |
| `quit` | | End the engine |

## Events

| `event` | `data` |
|---|---|
| `hello` | `version`, `protocol`, `gpu`, `driver`, the available `upscaling` and `frames` choices with `name` and `label`, the range of `images`, the `hotkeys` and whether each is `free`, the current `settings`, and in `amd` why AMD's features are missing |
| `state` | `state` is `idle`, `waiting` for the focus, `projecting`, `bench` or `test`. A projection adds `window`, `size`, `target`, `refresh`, `upscaling`, `frames` and `sharpness` as really used |
| `settings` | All settings after a change, also one made with a hotkey |
| `stats` | Once per second during a projection: `captured`, `created` and `shown` images per second, `refresh`, `delay` in milliseconds from capture to screen, and `gpu` milliseconds per captured image for `motion`, `upscale`, `create` and `scale`. 0 means unknown |
| `recording` | `active` and the `file` |
| `bench` | One measurement: `size`, `target`, `upscaling`, `frames`, the GPU milliseconds of each step, `total`, and `fits` when it stays within a fifth of a 60 fps frame |
| `check` | One result of `test`: `name`, `passed` and `note` |
| `note` | A sentence for the user |
| `reply` | `id`, with `data` or `error` |

## Settings

Prism remembers them in `%LOCALAPPDATA%\Prism\settings.json`.

| Name | Values |
|---|---|
| `upscaling` | `spatial`, and `fsr4`, `fsr3` or `fsr2` when `hello` offers them |
| `frames` | `off`, `prism`, and `amd` when offered |
| `images` | 2 to 4, the most images per captured one with `prism` |
| `sharpness` | 0 to 100 percent |

A choice that the current card lacks falls back to Prism's own. The hotkeys stay active: Ctrl + Alt with F11 `toggle`, F7 `frames`, F10 `upscaling`, F9 `sharpness`, F8 `record` and F12 `quit`.
