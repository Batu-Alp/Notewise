"""Transcribe one audio file with faster-whisper.

Writes one JSON object per line to stdout:
  {"type": "info", "language": "en", "duration": 61.2}
  {"type": "segment", "start": 0.0, "end": 2.1, "text": "..."}
  {"type": "done"}
"""

import argparse
import json
import os
import sys
from pathlib import Path


def add_cuda_libraries():
    """Make the CUDA libraries installed by pip visible to CTranslate2."""
    folders = sorted(Path(sys.prefix, "Lib", "site-packages", "nvidia").glob("*/bin"))
    os.environ["PATH"] = os.pathsep.join([*map(str, folders), os.environ.get("PATH", "")])


def emit(**message):
    print(json.dumps(message), flush=True)


def check_audio(path):
    """Fail before the slow model load if there is nothing to transcribe."""
    import av

    try:
        with av.open(path, metadata_errors="ignore") as media:
            has_audio = bool(media.streams.audio)
    except av.error.InvalidDataError:
        sys.exit("this is not a video or audio file, or it is damaged")
    if not has_audio:
        sys.exit("the video has no sound")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("audio")
    parser.add_argument("--model", required=True)
    parser.add_argument("--device", required=True)
    parser.add_argument("--compute-type", required=True)
    parser.add_argument("--language", default="")
    args = parser.parse_args()

    check_audio(args.audio)
    add_cuda_libraries()
    from faster_whisper import WhisperModel

    # Models are several gigabytes, so never download one without asking.
    model = WhisperModel(
        args.model,
        device=args.device,
        compute_type=args.compute_type,
        local_files_only=True,
    )
    language = args.language if args.language in model.supported_languages else None
    segments, info = model.transcribe(
        args.audio,
        language=language,
        beam_size=5,
        # Both settings reduce invented or repeated text in silent parts.
        vad_filter=True,
        condition_on_previous_text=False,
    )
    emit(type="info", language=info.language, duration=info.duration)
    for segment in segments:
        emit(type="segment", start=segment.start, end=segment.end, text=segment.text)
    emit(type="done")


if __name__ == "__main__":
    main()
