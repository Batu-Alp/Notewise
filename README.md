# Notewise

Turns a YouTube link or a local video file into Markdown notes with clickable timestamps, in the language and detail level you choose. Runs on your own computer.

Work in progress: the browser interface, the command line and export to Word, PDF and Obsidian work. Audio comes next.

## How it works

1. `yt-dlp` fetches the video details, without cookies or an account.
2. Subtitles written by people are used first, then auto-generated captions in the video's language. Turkish auto-captions and machine-translated captions are never used.
3. Without usable subtitles, the audio is transcribed locally with Whisper and then deleted.
4. The transcript is saved, so a video is never transcribed twice.
5. A language model writes the notes. Every timestamp is checked against the transcript before it becomes a link.

Notes contain only what is said. Code that is shown on the screen but not read out is not included.

## Requirements

- Go 1.27 and [Node.js](https://nodejs.org) 22 or newer to build
- [yt-dlp](https://github.com/yt-dlp/yt-dlp), which also needs Node.js for YouTube
- Python with [faster-whisper](https://github.com/SYSTRAN/faster-whisper), an NVIDIA GPU, and the `medium` model already downloaded
- Optional, to export notes: [Pandoc](https://pandoc.org) for Word and PDF, and Microsoft Edge for PDF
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

### Command line

```
bin\notewise.exe -lang tr -detail normal "https://www.youtube.com/watch?v=..."
```

Instead of a link you can give the path of a video file. It is transcribed on your computer, and its notes show times without links.

`-detail` is `short`, `normal` or `detailed`. The path of the finished notes is printed at the end.

## Data

Notes, transcripts, jobs and model usage are kept in `data/notewise.db`. Each note is also a `.md` file in `data/notes`. Files of the first version are imported on start.

## Cost

Each model call is recorded in the database with its tokens and estimated cost. A call that could exceed `llm.monthly_limit_usd` is not made. Transcription is free, because it runs on your computer.
