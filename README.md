# Notewise

Turns a YouTube link or a local video file into Markdown notes with clickable timestamps, in the language and detail level you choose. Runs on your own computer.

![A link becomes notes and an audio version](docs/demo.gif)

The demo uses made-up sample data and is sped up. [Real runs](docs/measurements.md) take minutes.

- Notes with a summary, sections, key terms and things to try, which you can tick off. Every time opens the video at that moment.
- YouTube videos and your own files, short, normal or detailed, in the language you choose
- Export to Word, PDF and Obsidian, and an MP3 to listen to
- Search in the titles and the text of all notes, and pin the ones you need often
- Speech recognition and voices run on your computer. Only text goes to the language model, and with Ollama nothing does.
- A monthly spending limit that is checked before every model call

## How it works

1. `yt-dlp` fetches the video details, without cookies or an account.
2. Subtitles written by people are used first, then auto-generated captions in the video's language. Turkish auto-captions and machine-translated captions are never used.
3. Without usable subtitles, the audio is transcribed locally with Whisper and then deleted.
4. The transcript is saved, so a video is never transcribed twice.
5. A language model writes the notes. Every timestamp is checked against the transcript before it becomes a link.

Notes contain only what is said. Code that is shown on the screen but not read out is not included.

The program is one Go binary with an embedded Vue interface and a SQLite database. It has no LLM framework: the prompts, the check of the times and the spending limit are plain Go.

| Folder | Content |
|---|---|
| `cmd/notewise` | Command line and server start |
| `internal/pipeline` | From a video to a note, using `youtube`, `subtitle`, `whisper` and `notes` |
| `internal/llm` | Claude and Ollama behind one interface, prices and the spending limit |
| `internal/jobs`, `internal/listen` | Background work |
| `internal/export`, `internal/speech` | Word, PDF, Obsidian and MP3 |
| `internal/search` | Search in the notes, without regard to case and accents |
| `internal/server`, `internal/store` | HTTP API and database |
| `web` | Vue interface |

## Requirements

Developed and tested on Windows 10.


- Go 1.27 and [Node.js](https://nodejs.org) 22 or newer to build
- [yt-dlp](https://github.com/yt-dlp/yt-dlp), which also needs Node.js for YouTube
- Python with [faster-whisper](https://github.com/SYSTRAN/faster-whisper), an NVIDIA GPU, and the `medium` model already downloaded
- Optional, to export notes: [Pandoc](https://pandoc.org) for Word and PDF, and Microsoft Edge for PDF
- Optional, to listen to notes: Python with [piper-tts](https://github.com/OHF-Voice/piper1-gpl), a [Piper voice](https://huggingface.co/rhasspy/piper-voices) for each language, and [ffmpeg](https://ffmpeg.org)
- An Anthropic API key, or [Ollama](https://ollama.com)

## Setup

1. Copy `.env.example` to `.env` and add your API key.
2. Copy `config.example.json` to `config.json` and set the paths of your tools.
3. Build the web interface, then the program that contains it:

```
npm --prefix web ci
npm --prefix web run build
go build -o bin/notewise.exe ./cmd/notewise
```

## Use

Run it from the project folder:

```
bin\notewise.exe serve
```

This opens the interface in your browser. Paste a link or choose a video file, then pick the language and detail level. Only your own computer can reach the server. Stop it with Ctrl+C.

Jobs run one at a time in the background. A job that was running when the server stopped is marked as interrupted and can be retried.

`-open=false` does not open the browser, and `port` in `config.json` changes the port (default 8765). The interface uses the HTTP API in [docs/api.md](docs/api.md).

### Export

An open note can be saved as a Word or PDF file or added to Obsidian. These settings are in the `export` part of `config.json`:

- `pandoc`: the program, needed for Word and PDF.
- `edge`: only when Microsoft Edge is not in its usual folder. It prints the PDF with an empty temporary profile and without network access.
- `obsidian_dir`: a folder in your vault for the notes. The folder above it must exist. Files that are already there are never changed.

### Listening

An open note can be turned into a talk to play on the go. The model rewrites the note as spoken text, which counts towards the monthly limit, and Piper reads it into an MP3 on your computer. These settings are in the `speech` part of `config.json`:

- `python`: the Python that has piper-tts installed.
- `ffmpeg`: the program.
- `voices`: the `.onnx` file of a voice for each language code, such as `{"tr": "C:/voices/tr_TR-dfki-medium.onnx"}`. Its `.onnx.json` file must be next to it. A language without a voice gets only the text.

The Turkish voice reads some English terms badly, so `data/pronunciation.tr.txt` lists how to spell them for it. You can change the list, or add `pronunciation.<language>.txt` for another language, and then make the audio again. That does not call the model.

Piper and its voices are not part of Notewise. Each voice has its own license: `tr_TR-dfki-medium` is CC BY-NC-SA 4.0, so its audio is not for commercial use.

The player remembers the speed you choose, and where you stopped in each note.

### Command line

```
bin\notewise.exe -lang tr -detail normal "https://www.youtube.com/watch?v=..."
```

Instead of a link you can give the path of a video file. It is transcribed on your computer, and its notes show times without links.

`-detail` is `short`, `normal` or `detailed`. The path of the finished notes is printed at the end.

## Safety

- The server listens on `127.0.0.1` only, checks the `Host` header and refuses writes from other websites.
- The API key is only read from `.env`. It is never logged, sent to the browser or passed to other programs.
- `yt-dlp` runs without cookies, an account or your own configuration of it.
- Links are passed to programs as separate arguments, never through a shell.
- Notes are text from a model about an unknown video, so their HTML is shown as text and only `https` links work.

## Data

Notes, transcripts, jobs and model usage are kept in `data/notewise.db`. Each note is also a `.md` file in `data/notes`, and audio is in `data/audio`. Files of the first version are imported on start.

## Cost

Each model call is recorded in the database with its tokens and estimated cost. A call that could exceed `llm.monthly_limit_usd` is not made. Transcription is free, because it runs on your computer.

## Development

```
go test ./...
go vet ./...
npm --prefix web test
```

The tests need no network, GPU or API key: fake programs stand in for yt-dlp, Whisper, Piper and ffmpeg. Tests of the real Word and PDF export are skipped when Pandoc or Edge is missing.

`npm --prefix web run mock` starts a stand-in for the server with sample data, and `npm --prefix web run dev` the interface with live reload. After a build, `npm --prefix web run demo` records the picture above. It needs Microsoft Edge and ffmpeg.

## License

[MIT](LICENSE). The external programs, models and voices have their own licenses.
