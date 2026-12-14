# Repository Guidelines

## Project Structure

This device simulator uses Wails v2 to connect Go and React. `main.go` starts the desktop app and embeds the frontend. `app.go` exposes Go methods to the UI.

- Under `internal/`, `engine/` coordinates simulators, `modules/` implements device behavior, `protocol/` defines message formats, and `mocks/` generates sample data. Settings and saved presets live in `config/` and `scenes/`.
- Under `frontend/src/`, put React components in `components/`, translations in `i18n/`, and fonts and images in `assets/`.
- `build/` holds packaging assets. `docs/` contains device protocol notes.

## Build, Test, and Development Commands

Use Go 1.25 or later, the Wails v2 CLI, and Bun. On a fresh checkout, run `bun install` followed by `bun run build` in `frontend/` before running Go tests. The root package embeds `frontend/dist/`.

| Directory | Command | Purpose |
| --- | --- | --- |
| Root | `wails dev` | Run the desktop app with live reload. |
| Root | `wails build` | Package the app in `build/bin/`. |
| Root | `go test ./...` | Run all Go tests. |
| `frontend/` | `bun run dev` | Start Vite without the Go backend. |
| `frontend/` | `bun run build` | Type-check TypeScript and bundle with Vite. |
| `frontend/` | `bun test` | Run the frontend tests. |

## Coding Style and Naming

Format Go with `gofmt`. Use tabs, lowercase package names, `PascalCase` for exported identifiers, and `camelCase` for unexported names.

Use strict TypeScript, two-space indentation, and functional React components. Match component names to filenames, as in `SceneSelector.tsx`. Use `camelCase` for helpers and props. When bound Go methods or types change, regenerate `frontend/wailsjs/` with Wails and include the updated bindings.

## Testing Guidelines

Place Go tests beside the code in `*_test.go`. Use the standard `testing` package, name functions `TestXxx`, and prefer table-driven cases for validation.

Put Bun tests in `frontend/tests/*.test.ts`. For UI copy changes, keep keys and placeholders consistent across `en.ts`, `fr.ts`, `tr.ts`, and `zh.ts`. Verify desktop interactions with `wails dev`. No coverage threshold is configured.

## Commits and Pull Requests

Recent commits use `type(scope): summary` with concise Chinese summaries, for example `fix(simulator): 修复场景重命名校验`. Common types include `feat`, `fix`, `refactor`, and `chore`.

Describe the user-visible change, link related issues, and list the checks you ran. Include screenshots or a short recording for visual changes.
