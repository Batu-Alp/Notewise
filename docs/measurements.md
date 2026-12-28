# Measured runs

How long real videos took on a GTX 1050 with 3 GB of memory, and what the model calls would cost.

Run on 2026-12-26 with `-lang tr -detail normal` and Claude Haiku 5.5, effort medium.
Transcript times are from the first run, without a saved transcript.

| Video | Length | Transcript | Transcript time | Notes time | Tokens in / out | Estimated API cost |
|---|---|---|---|---|---|---|
| [Altyapıyı ölçeklemek](https://www.youtube.com/watch?v=yw85ehdVWYg) | 8:42 | Whisper (tr) | 2m52s | 18s | 8,342 / 3,664 | $0.003 |
| [GitHub'ı 24 Saat Dinledim](https://www.youtube.com/watch?v=ejfG9vTv23E) | 6:13 | Whisper (tr) | 2m00s | 35s | 6,444 / 8,176 | $0.005 |
| [Einstein'ın Beyni](https://www.youtube.com/watch?v=xCaYmuGs7AE) | 22:59 | Whisper (tr) | 5m18s | 1m01s | 15,230 / 13,245 | $0.008 |
| [Claude Code Crash Course](https://www.youtube.com/watch?v=C2GpeepcmYs) | 1:03:23 | Auto captions (en) | 17s | 1m26s | 22,668 / 18,527 | $0.012 |

The model was called through a local stand-in for the Ollama API, not through the
Claude API. The cost is calculated from the token counts and the prices in
`internal/llm/pricing.go`. Output tokens include the model's thinking and vary
between runs: the longest video used 42,105 in an earlier run ($0.023).

An audio version of the second video took 67 seconds: the model wrote the script and Piper read it on the CPU into an MP3 of 5:29.

Not tested yet: a real call to the Claude API.
