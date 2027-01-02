# HTTP API

Served on `127.0.0.1` only (default port 8765). All bodies are JSON in UTF-8 unless noted. Times are RFC 3339 in UTC. Fields are always present; unknown values are `null` where the type says so.

## Errors

Every error has a 4xx or 5xx status and this body. `message` can be shown to the user.

```json
{"error": {"code": "invalid_link", "message": "this is not a YouTube video link"}}
```

| Status | Code | When |
|---|---|---|
| 400 | `invalid_request` | Malformed body, unknown field, bad language or detail level |
| 400 | `invalid_link` | Not a single YouTube video |
| 403 | `forbidden` | Unknown `Host`, or a write from another origin |
| 404 | `not_found` | No such job, note or path |
| 405 | `method_not_allowed` | Wrong method for the path |
| 409 | `duplicate` | The same video, language and detail level is already queued or running |
| 409 | `export_unavailable` | A program or setting for this export is missing |
| 409 | `invalid_state` | The status does not allow this, or an uploaded file is needed again |
| 413 | `too_large` | The upload is over the size limit |
| 415 | `unsupported_media_type` | Wrong `Content-Type` |
| 500 | `internal` | Details are only in the server log |

## Settings

`GET /api/settings`

```json
{"language": "tr", "detail": "normal", "details": ["short", "normal", "detailed"],
 "provider": "claude", "model": "claude-haiku-5-5", "ready": false,
 "problem": "ANTHROPIC_API_KEY is empty in .env", "exports": ["docx", "pdf", "obsidian"]}
```

`language` and `detail` are the defaults. A language is a two- or three-letter code. When `ready` is false, jobs can be created but will fail with `problem`; it is `""` otherwise. `exports` lists what works here: `docx` and `pdf` need their programs, `obsidian` needs a folder in the settings file.

## Jobs

A job object:

```json
{"id": 7, "source": "youtube", "input": "https://youtu.be/yw85ehdVWYg", "video_id": "yw85ehdVWYg",
 "title": "", "language": "tr", "detail": "normal",
 "status": "running", "stage": "transcribing", "percent": 40, "error": "", "note_id": null,
 "created_at": "2026-12-26T09:00:00Z", "started_at": "2026-12-26T09:00:01Z", "finished_at": null}
```

- `source`: `youtube` or `file`. `input` is the link or the file name. `title` is `""` until the video's details are known.
- `status`: `queued`, `running`, `done`, `failed`, `cancelled`, `interrupted` (the program stopped while it ran).
- `stage`: `""` unless running, otherwise `waiting`, `metadata`, `subtitles`, `audio`, `loading_model`, `transcribing`, `writing`. Stages can be skipped.
- `percent`: 0 to 100 while `transcribing`, otherwise `null`.
- `note_id`: set when `done`; `null` again if the note is deleted.

| Request | Answer |
|---|---|
| `POST /api/jobs` with `{"url": "...", "language": "tr", "detail": "normal"}` | 201 and the job. `language` and `detail` are optional. |
| `POST /api/jobs/file` with `multipart/form-data` | 201 and the job. The parts `language` and `detail` are optional and must come before the part `file`. |
| `GET /api/jobs` | 200 and `{"jobs": [...]}`, newest first, at most 100 |
| `GET /api/jobs/{id}` | 200 and the job |
| `POST /api/jobs/{id}/cancel` | 202 and the job. A running job becomes `cancelled` a moment later. |
| `POST /api/jobs/{id}/retry` | 202 and the same job, queued again. Only for `failed`, `cancelled` and `interrupted`. |

Clients poll `GET /api/jobs` once a second while a job is queued or running.

## Notes

```json
{"id": 3, "video_id": "yw85ehdVWYg", "source": "youtube", "url": "https://www.youtube.com/watch?v=yw85ehdVWYg",
 "title": "Altyapıyı ölçeklemek", "channel": "ahmet alp balkan", "duration": 522,
 "language": "tr", "detail": "normal", "transcript": "whisper", "model": "claude-haiku-5-5",
 "input_tokens": 8342, "output_tokens": 3664, "cost_usd": 0.0027,
 "path": "data\\notes\\notes-altyapıyı-ölçeklemek.tr.normal.md", "pinned": false, "created_at": "2026-12-26T09:03:00Z"}
```

`url` is `""` for files. `duration` is in seconds, 0 when unknown. `transcript` is `human subtitles`, `auto captions`, `whisper` or `""`. `model` is `""` for notes from before the database.

| Request | Answer |
|---|---|
| `GET /api/notes` | 200 and `{"notes": [...]}`, pinned notes first, then newest first |
| `GET /api/notes/search?q=...` | 200 and `{"matches": [{"id": 3, "excerpt": "..."}]}`, in the same order: the notes with every word in the title, the channel or the text, also as the start of a longer word. Case and accents do not matter. `excerpt` is a line of the text without Markdown, `""` when only the title or channel matches. |
| `GET /api/notes/{id}` | 200 and the note with one more field, `markdown` |
| `PUT /api/notes/{id}/pin` | 204. Pins the note. |
| `DELETE /api/notes/{id}/pin` | 204. Unpins the note. |
| `DELETE /api/notes/{id}` | 204. The `.md` file stays on disk, the spoken version is deleted. |
| `POST /api/notes/{id}/export` with `{"format": "docx"}` or `"pdf"` | 200 and the file, with its name in `Content-Disposition` |
| `POST /api/notes/{id}/obsidian` | 200 and `{"path": "..."}`. Existing files are never changed: a note that is already there is not saved again, a different one gets a number. |

The Markdown is a model's output about untrusted text: render it without raw HTML and allow only `https` links.

### Listening

A spoken version of a note: a script by the model, then an MP3 by a computer voice.

```json
{"status": "done", "error": "", "script": "Bu video, kuyrukları anlatıyor.",
 "audio_url": "/api/notes/3/listening/audio?v=1798275780000"}
```

- `status`: `none`, `queued`, `writing` (the script), `speaking` (the MP3), `done`, `failed` with `error`.
- `script` and `audio_url` are `""` while they do not exist. A language without a voice in the settings file gets only a script. A script can exist with the status `none`, after a cancel.

| Request | Answer |
|---|---|
| `GET /api/notes/{id}/listening` | 200 and the object above. Poll it once a second during the work. |
| `POST /api/notes/{id}/listening` | 202 and the object. Makes the MP3, also again. The model is only called when there is no script. During the work it changes nothing. |
| `POST /api/notes/{id}/listening/cancel` | 202 and the object. The work ends a moment later. |
| `GET /api/notes/{id}/listening/audio` | 200 or 206 and the MP3 |

The work is lost when the program stops, but not the script. Deleting the note deletes both.

## Pictures

`GET /api/videos/{video_id}/thumbnail`: 200 and a JPEG of 320x180 pixels, or 404 when there is none. The server downloads the picture from YouTube once, without cookies, and keeps it. Files have no picture.

## Usage

`GET /api/usage`: the current calendar month.

```json
{"month": "2026-12", "calls": 8, "input_tokens": 105156, "output_tokens": 106204, "cost_usd": 0.0635, "limit_usd": 5}
```
