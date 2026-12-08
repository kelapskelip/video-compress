# video-compress

One binary, one job: take a video that came out too big and hand back the same video, smaller.

There is nothing to install to use it, apart from FFmpeg itself. Download the binary, put it next to the video, run it. That is the point of writing it in Go — the program compiles to a single file, and the person running it does not need Python, pip, or any library. The hard work is still done by FFmpeg, which has to be installed separately; Go only drives it, checks the result, and reports what happened.

## Download

Grab the binary for your system from the [Releases page](https://github.com/kelapskelip/video-compress/releases). Each release has five files:

- `video-compress-linux-amd64` — Linux, 64-bit Intel/AMD
- `video-compress-linux-arm64` — Linux, 64-bit ARM
- `video-compress-windows-amd64.exe` — Windows, 64-bit Intel/AMD
- `video-compress-darwin-amd64` — macOS, 64-bit Intel
- `video-compress-darwin-arm64` — macOS, Apple Silicon

`sha256sums.txt` is in the same release, for checking a download with `sha256sum -c sha256sums.txt`. FFmpeg is still required separately — the binary drives it, it does not replace it. On Linux and macOS, make the file executable first with `chmod +x video-compress-*`.

## Run it first

```sh
./video-compress --input video.mp4 --output video-small.mp4
```

The input file is never changed. The output is a new file, and the run ends by printing the size before and after, so the saving is visible instead of assumed:

```text
Before: 186.0 MB
After: 112.4 MB (39.6% smaller)
```

If the output comes out larger than the input — it happens on files that were already squeezed hard — the program says so plainly, instead of pretending the run helped.

## The two numbers that matter

A smaller file is detail the encoder decided you would not miss, and the tradeoff is set by two flags.

**--crf is how much detail to keep.** Lower keeps more and stays bigger; higher throws more away and gets smaller. The default is 24, one step past the usual 23, which buys a noticeably smaller file on 640x360 footage for a small visible cost. The accepted range is 18 to 30. Below 18 you are mostly wasting disk; above 30 the damage stops being subtle — motion smears and dark areas go blocky.

```sh
./video-compress --input video.mp4 --output video-small.mp4 --crf 28
```

**--preset is how hard the encoder works.** It does not change the picture by itself. A slow preset gives the encoder more time to find the cheapest way to describe each frame at the same CRF, so the file comes out smaller for the same visible quality. That is why the default is `slow`. `veryslow` squeezes a little more at the cost of a lot more time and is usually not worth it unless the file will be kept for years.

Everything else is there for the edge cases:

| Flag | Default | What it changes |
| --- | --- | --- |
| `--input` | — (required) | Video file to shrink |
| `--output` | — (required) | Where the smaller file goes |
| `--crf` | `24` | Quality, 18–30 |
| `--preset` | `slow` | `veryslow`, `slow`, `medium`, or `fast` |
| `--audio-bitrate` | `128k` | Audio bitrate when the audio is re-encoded |
| `--audio-copy` | off | Copy the audio stream untouched instead of re-encoding it |
| `--max-width` | `0` | Only shrink the picture if it is wider than this, in pixels. 0 means no limit. |
| `--max-height` | `0` | Only shrink the picture if it is taller than this, in pixels. 0 means no limit. |
| `--target-mb` | `0` | A size to aim for, in MB. Only a hint: if the output is still over it, the program warns and suggests a higher `--crf`. It never changes the resolution to hit the target. |
| `--overwrite` | off | Overwrite the output file if it already exists |

Audio is re-encoded to AAC at 128k by default. If the sound matters more than the last few megabytes, pass `--audio-copy` and the audio is carried over byte for byte.

The picture size is left alone by default, on purpose. Shrinking a 640x360 frame to save space is the fastest way to make a video look worse, and it is rarely needed once the CRF and preset are doing their work. `--max-width` and `--max-height` only ever make the picture smaller, never larger, keeping the aspect ratio and even dimensions.

## When a smaller file is not worth it

If `--crf 24` saves a third of the file and you cannot see the difference, stop there. That is the run doing its job. If `--crf 28` saves half but the picture starts to smear, go back to 24 or 25 instead of pushing further.

After rendering, the program checks the output with `ffprobe`: the duration must match the input to within half a second, and the resolution must be the one that was asked for. If either check fails, it exits with a clear message instead of leaving a bad file in place.

## Build it yourself

Go 1.22 or later, and FFmpeg with `ffmpeg` and `ffprobe` on PATH:

```sh
git clone https://github.com/kelapskelip/video-compress.git
cd video-compress
go build -o video-compress .
./video-compress --help
```

There are no external Go dependencies — only the standard library — so the build works offline once the Go toolchain is installed. The program checks for `ffmpeg` and `ffprobe` at startup and stops with a clear error if either is missing.

The output is a single local file. This program does not upload, stream, or host videos.

License: MIT. See [LICENSE](LICENSE).
