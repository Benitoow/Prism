# Prism contributor instructions

These rules cover this repository. Read [CONTRIBUTING.md](CONTRIBUTING.md) for the actual build commands and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for data flow.

- Check the repository root, working tree, active branch and upstream before editing. Preserve unrelated work. Keep code, documentation and diagnostics in English.
- Prism lives in external/. Keep it independent of game files, process memory, plugins and the offline proxy. Never bypass capture restrictions or anti-cheat. Use synthetic windows by default.
- For shader changes check crop bounds, odd padding, motion direction and resets. Test spatial mode without AMD files and AMD mode separately when available.
- Run the smallest relevant build and tests, then the full suite before release. Distinguish compilation, synthetic checks, live diagnostics and subjective performance.
- Keep secrets, personal paths, user captures and AMD binaries out of commits. Preserve dependency notices and hash pins.
- Do not publish, tag or modify a game installation without explicit authorization. Check remote history before pushing. The public branch may have a separate ancestry.
- Keep the README focused on setup. Use stable release links and version-independent decorative media.
