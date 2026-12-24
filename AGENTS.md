# Prism contributor instructions

These rules cover this repository. Read [CONTRIBUTING.md](.github/CONTRIBUTING.md) for the build commands and [ARCHITECTURE.md](docs/ARCHITECTURE.md) for data flow.

- Check the repository root, working tree, active branch and upstream before editing. Preserve unrelated work. Keep code, documentation and diagnostics in English.
- Prism is universal. It works on the finished picture of any window, so add no code, names or documentation for a single game. Stay independent of game files, process memory and plugins. Never bypass capture restrictions or anti-cheat. Use synthetic windows by default.
- The engine lives in prism/, a Go program without cgo or dependencies. The settings app in desktop/ is a separate module and only talks to it through docs/PROTOCOL.md.
- For shader changes check crop bounds, odd padding, motion direction and resets. Test spatial mode without AMD files and AMD mode separately when available. Then update the compiled shaders as CONTRIBUTING.md describes.
- Run the smallest relevant build and tests, then the full suite before release. Distinguish compilation, synthetic checks, live diagnostics and subjective performance.
- Keep secrets, personal paths, user captures and AMD binaries out of commits. Preserve dependency notices and hash pins.
- Do not publish, tag or modify a game installation without explicit authorization. Check remote history before pushing. A local branch may have a separate ancestry.
- Keep the root of the repository small. Put documents in docs/ and community files in .github/. Leave experiments, captures and build output out.
- Keep the README focused on setup, with the video first. Keep release numbers out of the video.
