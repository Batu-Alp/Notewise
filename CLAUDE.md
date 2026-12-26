# Notewise

Local tool that turns a YouTube link into Markdown notes with clickable timestamps.
Write code, comments, docs and commit messages in English.

## Commands

Go is at `E:\tools\go\bin\go.exe`; it may not be on PATH.

- Test: `go test ./...`
- Vet: `go vet ./...`
- Web: `npm test` and `npm run build` in `web/`. Build it before Go, which embeds `web/dist`. Set `npm_config_cache=E:/tools/npm-cache`.
- Build: `go build -o bin/notewise.exe ./cmd/notewise`

## Rules

- Standard library first. No LangChain or similar framework, no cgo, no code copied from other repositories.
- Never use browser cookies or a Google account. Process one video at a time.
- Run external tools with separate arguments, never through a shell string.
- Secrets come from `.env` only. Never print, log or commit them.
- Never commit videos, audio, transcripts, notes output or the database.
- Every LLM call must pass the monthly limit check and be written to the usage log.
- Notes contain only what the video says. Added context is marked `Note:`.
- The first Whisper load on the GPU can take over 5 minutes. It is not stuck.
- C: is low on space: tools, models and caches go under `E:\tools`. Ask before installing anything.

## Git

- Branches: `feature/`, `fix/`, `test/`, `docs/`, `chore/` plus a short kebab-case name.
- Do not commit to `main`. Merge with `--no-ff` once tests and vet pass.
- Commits: Conventional Commits, one logical change each.
- Unit tests go with the code they cover. `test/` branches are for separate test work.

## Milestones

1. CLI: link to transcript to Markdown notes
2. SQLite, background jobs, API
3. Vue UI
4. Export to Word, PDF and Obsidian
5. Listening script and MP3 (current)
6. README, tests, demo

Do not start a milestone before the user approves the previous one.
