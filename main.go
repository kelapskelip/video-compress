// Command video-compress makes a video file smaller without changing
// what it looks like more than necessary.
//
// The duration and the resolution stay the same unless the caller
// asks for a smaller picture with --max-width or --max-height. The
// size comes down from the encoder, not from the picture size: the
// video is re-encoded with libx264 at a chosen CRF, using a slow
// preset so the encoder has time to find the cheapest way to describe
// each frame. A higher CRF means a smaller file and more visible
// loss; a lower CRF means a larger file and less loss. The default,
// 24, is a small step past the usual 23, trading a little visible
// detail for a noticeably smaller file on 640x360 footage.
//
// Usage:
//
//	video-compress --input INPUT.mp4 --output OUT.mp4
//
// Requirements: ffmpeg and ffprobe on PATH. No other dependencies;
// this program uses only the Go standard library.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultCRF          = 24
	minCRF              = 18
	maxCRF              = 30
	defaultPreset       = "slow"
	defaultAudioBitrate = "128k"
	// durationTolerance is the acceptable difference, in seconds,
	// between the output duration and the input duration.
	durationTolerance = 0.5
)

var validPresets = map[string]bool{
	"veryslow": true,
	"slow":     true,
	"medium":   true,
	"fast":     true,
}

// fail prints an error to stderr and exits with a non-zero status.
func fail(message string) {
	fmt.Fprintf(os.Stderr, "Error: %s\n", message)
	os.Exit(1)
}

// checkDependencies exits with a clear message if ffmpeg or ffprobe
// is missing, instead of failing later with a confusing error.
func checkDependencies() {
	var missing []string
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		fail("ffmpeg is required but not found: " + strings.Join(missing, ", ") +
			" is missing from PATH. Install FFmpeg, then try again. " +
			"See https://ffmpeg.org/download.html")
	}
}

// probeVideo returns the width, height and duration of a video file.
func probeVideo(path string) (width, height int, duration float64) {
	out, err := exec.Command("ffprobe",
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1",
		path).Output()
	if err != nil {
		fail(fmt.Sprintf("Could not read %s: %v", path, err))
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			values[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	width, _ = strconv.Atoi(values["width"])
	height, _ = strconv.Atoi(values["height"])
	duration, _ = strconv.ParseFloat(values["duration"], 64)
	return width, height, duration
}

// hasAudioStream reports whether a file has at least one audio stream.
func hasAudioStream(path string) bool {
	out, err := exec.Command("ffprobe",
		"-v", "error",
		"-select_streams", "a",
		"-show_entries", "stream=index",
		"-of", "csv=p=0",
		path).Output()
	return err == nil && len(strings.TrimSpace(string(out))) > 0
}

// scaledSize returns the picture size after applying the optional
// limits. The aspect ratio is kept, the picture is only ever made
// smaller, and both sides are kept even, which H.264 with yuv420p
// needs. A limit of 0 means no limit on that side.
func scaledSize(width, height, maxWidth, maxHeight int) (int, int) {
	newWidth, newHeight := width, height
	if maxWidth > 0 && newWidth > maxWidth {
		newHeight = int(math.Round(float64(newHeight) * float64(maxWidth) / float64(newWidth)))
		newWidth = maxWidth
	}
	if maxHeight > 0 && newHeight > maxHeight {
		newWidth = int(math.Round(float64(newWidth) * float64(maxHeight) / float64(newHeight)))
		newHeight = maxHeight
	}
	newWidth -= newWidth % 2
	newHeight -= newHeight % 2
	return newWidth, newHeight
}

func main() {
	input := flag.String("input", "", "Input video file")
	output := flag.String("output", "", "Output video file, for example out.mp4")
	crf := flag.Int("crf", defaultCRF, "H.264 quality, 18-30. Lower is better quality and larger, higher is smaller and lower quality.")
	preset := flag.String("preset", defaultPreset, "x264 preset: veryslow, slow, medium, or fast. Slower presets compress better at the same quality.")
	audioBitrate := flag.String("audio-bitrate", defaultAudioBitrate, "Audio bitrate when re-encoding audio. Ignored with --audio-copy.")
	audioCopy := flag.Bool("audio-copy", false, "Copy the audio stream without re-encoding it")
	maxWidth := flag.Int("max-width", 0, "Only shrink the picture if it is wider than this, in pixels. 0 means no limit.")
	maxHeight := flag.Int("max-height", 0, "Only shrink the picture if it is taller than this, in pixels. 0 means no limit.")
	targetMB := flag.Float64("target-mb", 0, "Optional size to aim for, in MB. Only a hint: if the output is still over it, the tool warns and suggests a higher --crf instead of changing the resolution.")
	overwrite := flag.Bool("overwrite", false, "Overwrite the output file if it already exists")
	flag.Parse()

	if *input == "" {
		fail("--input is required")
	}
	if *output == "" {
		fail("--output is required")
	}

	checkDependencies()

	if *crf < minCRF || *crf > maxCRF {
		fail(fmt.Sprintf("--crf must be between %d and %d", minCRF, maxCRF))
	}
	if !validPresets[*preset] {
		fail("--preset must be one of: veryslow, slow, medium, fast")
	}
	if *maxWidth < 0 || *maxHeight < 0 {
		fail("--max-width and --max-height must be 0 or positive")
	}
	if *targetMB < 0 {
		fail("--target-mb must be 0 or positive")
	}

	info, err := os.Stat(*input)
	if err != nil || info.IsDir() {
		fail(fmt.Sprintf("Input file not found: %s", *input))
	}
	if _, err := os.Stat(*output); err == nil && !*overwrite {
		fail(fmt.Sprintf("Output already exists: %s (use --overwrite to replace it)", *output))
	}
	if dir := filepath.Dir(*output); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fail(fmt.Sprintf("Could not create output directory %s: %v", dir, err))
		}
	}

	inWidth, inHeight, inDuration := probeVideo(*input)
	if inDuration <= 0 || inWidth <= 0 || inHeight <= 0 {
		fail(fmt.Sprintf("Video is unreadable or has no video stream: %s", *input))
	}

	outWidth, outHeight := scaledSize(inWidth, inHeight, *maxWidth, *maxHeight)
	inSizeMB := float64(info.Size()) / (1024 * 1024)

	fmt.Printf("Input: %s (%.1f MB, %dx%d, %.2fs)\n", *input, inSizeMB, inWidth, inHeight, inDuration)
	fmt.Printf("CRF: %d, preset: %s\n", *crf, *preset)
	if outWidth != inWidth || outHeight != inHeight {
		fmt.Printf("Resizing: %dx%d -> %dx%d\n", inWidth, inHeight, outWidth, outHeight)
	} else {
		fmt.Printf("Resolution: kept at %dx%d\n", inWidth, inHeight)
	}
	fmt.Printf("Output: %s\n", *output)

	args := []string{"ffmpeg"}
	if *overwrite {
		args = append(args, "-y")
	} else {
		args = append(args, "-n")
	}
	args = append(args,
		"-i", *input,
		"-c:v", "libx264",
		"-preset", *preset,
		"-crf", strconv.Itoa(*crf),
		"-pix_fmt", "yuv420p",
	)
	if outWidth != inWidth || outHeight != inHeight {
		args = append(args, "-vf", fmt.Sprintf("scale=%d:%d", outWidth, outHeight))
	}
	if hasAudioStream(*input) {
		if *audioCopy {
			args = append(args, "-c:a", "copy")
		} else {
			args = append(args, "-c:a", "aac", "-b:a", *audioBitrate)
		}
	}
	args = append(args, "-movflags", "+faststart", *output)

	fmt.Println("Compressing with FFmpeg...")
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fail("FFmpeg failed. Re-run with the same arguments to see the full FFmpeg output, or check that the input file is valid.")
	}

	// Verify the result.
	outWidth2, outHeight2, outDuration := probeVideo(*output)
	outInfo, err := os.Stat(*output)
	if err != nil {
		fail(fmt.Sprintf("Could not read output %s: %v", *output, err))
	}
	outSizeMB := float64(outInfo.Size()) / (1024 * 1024)
	savedPct := 0.0
	if inSizeMB > 0 {
		savedPct = (inSizeMB - outSizeMB) / inSizeMB * 100
	}

	fmt.Printf("Done: %s\n", *output)
	fmt.Printf("Before: %.1f MB\n", inSizeMB)
	fmt.Printf("After: %.1f MB (%.1f%% smaller)\n", outSizeMB, savedPct)
	fmt.Printf("Duration: %.2fs (input: %.2fs)\n", outDuration, inDuration)
	fmt.Printf("Resolution: %dx%d\n", outWidth2, outHeight2)

	var problems []string
	if math.Abs(outDuration-inDuration) > durationTolerance {
		problems = append(problems, fmt.Sprintf("duration differs from the input by more than %.1fs", durationTolerance))
	}
	if outWidth2 != outWidth || outHeight2 != outHeight {
		problems = append(problems, fmt.Sprintf("resolution is %dx%d, expected %dx%d", outWidth2, outHeight2, outWidth, outHeight))
	}
	if len(problems) > 0 {
		fail("Verification failed: " + strings.Join(problems, "; "))
	}
	if outSizeMB > inSizeMB {
		fmt.Println("Warning: the output is larger than the input. Try a higher --crf value, or keep the original file.")
	}
	if *targetMB > 0 && outSizeMB > *targetMB {
		fmt.Printf("Warning: the output is still over the %.1f MB target. Try a higher --crf value; the resolution was left unchanged.\n", *targetMB)
	}
	fmt.Println("Verification passed.")
}
