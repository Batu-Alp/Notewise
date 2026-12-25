# Notewise

Turns a YouTube link into Markdown notes with clickable timestamps, in the language and detail level you choose. Runs on your own computer.

Work in progress: this is the command-line version. A browser interface, local video files and export come next.

## How it works

1. `yt-dlp` fetches the video details, without cookies or an account.
2. Subtitles written by people are used first, then auto-generated captions in the video's language. Turkish auto-captions and machine-translated captions are never used.
3. Without usable subtitles, the audio is transcribed locally with Whisper and then deleted.
4. The transcript is saved, so a video is never transcribed twice.
5. A language model writes the notes. Every timestamp is checked against the transcript before it becomes a link.

Notes contain only what is said. Code that is shown on the screen but not read out is not included.

## Requirements

- Go 1.27
- [yt-dlp](https://github.com/yt-dlp/yt-dlp) and [Node.js](https://nodejs.org), which yt-dlp needs for YouTube
- Python with [faster-whisper](https://github.com/SYSTRAN/faster-whisper), an NVIDIA GPU, and the `medium` model already downloaded
- An Anthropic API key, or [Ollama](https://ollama.com)

## Setup

1. Copy `.env.example` to `.env` and add your API key.
2. Copy `config.example.json` to `config.json` and set the paths of your tools.
3. Build: `go build -o bin/notewise.exe ./cmd/notewise`

## Use

Run it from the project folder:

```
bin\notewise.exe -lang tr -detail normal "https://www.youtube.com/watch?v=..."
```

`-detail` is `short`, `normal` or `detailed`. The path of the finished notes is printed at the end.

## Cost

Each model call is written to `data/usage.jsonl` with its tokens and estimated cost. A call that could exceed `llm.monthly_limit_usd` is not made. Transcription is free, because it runs on your computer.
