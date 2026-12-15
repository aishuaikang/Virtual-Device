package fpvvideo

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
)

func ffmpegPath() string {
	if path, err := exec.LookPath("ffmpeg"); err == nil {
		return path
	}
	// Finder-launched macOS applications do not inherit the shell's PATH.
	if runtime.GOOS == "darwin" {
		for _, path := range []string{"/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"} {
			if _, err := exec.LookPath(path); err == nil {
				return path
			}
		}
	}
	if runtime.GOOS == "windows" {
		if exe, err := os.Executable(); err == nil {
			if path, err := exec.LookPath(filepath.Join(filepath.Dir(exe), "ffmpeg.exe")); err == nil {
				return path
			}
		}
	}
	return ""
}

type transcoder struct {
	cmd *exec.Cmd
	out *bufio.Scanner
}

func openTranscoder(path string) (*transcoder, frame, error) {
	bin := ffmpegPath()
	if bin == "" {
		return nil, frame{}, errors.New("FPV 视频需要 FFmpeg，请安装或选择 H.264 MP4")
	}
	// A bounded pipe feeds a single encoder shared by all viewers. Backpressure
	// pauses it when no one is watching. Only local media inputs are accepted.
	cmd := exec.Command(bin,
		"-nostdin", "-loglevel", "error", "-threads", "2", "-stream_loop", "-1",
		"-protocol_whitelist", "file", "-format_whitelist", "mov,matroska,webm,avi,mpegts",
		"-i", path, "-map", "0:V:0", "-an", "-sn", "-dn",
		"-vf", "fps=25,scale=w='min(1280,iw)':h='min(720,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2",
		"-pix_fmt", "yuv420p", "-c:v", "libx264", "-threads", "2",
		"-preset", "veryfast", "-tune", "zerolatency", "-profile:v", "baseline",
		"-g", "25", "-sc_threshold", "0", "-x264-params", "aud=1:repeat-headers=1",
		"-f", "h264", "pipe:1")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, frame{}, err
	}
	if err := cmd.Start(); err != nil {
		return nil, frame{}, fmt.Errorf("FPV 视频需要 FFmpeg: %w", err)
	}
	src := &transcoder{cmd: cmd, out: bufio.NewScanner(pipe)}
	src.out.Buffer(nil, h264.MaxAccessUnitSize)
	src.out.Split(splitFrame)
	timeout := time.AfterFunc(12*time.Second, func() { _ = cmd.Process.Kill() })
	first, err := src.next()
	if !timeout.Stop() || err != nil || !h264.IsRandomAccess(first.nalus) {
		src.close()
		return nil, frame{}, errors.New("FPV 视频格式不支持，无法解码视频")
	}
	return src, first, nil
}

// libx264 emits a four-byte start code and an AUD before each picture.
func splitFrame(data []byte, atEOF bool) (int, []byte, error) {
	if len(data) > 1 {
		if i := bytes.Index(data[1:], []byte{0, 0, 0, 1, byte(h264.NALUTypeAccessUnitDelimiter)}); i >= 0 {
			return i + 1, data[:i+1], nil
		}
	}
	if atEOF && len(data) != 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func (s *transcoder) next() (frame, error) {
	if !s.out.Scan() {
		if err := s.out.Err(); err != nil {
			return frame{}, err
		}
		return frame{}, io.EOF
	}
	var au h264.AnnexB
	if err := au.Unmarshal(s.out.Bytes()); err != nil {
		return frame{}, err
	}
	return frame{nalus: au, duration: time.Second / 25}, nil
}

func (s *transcoder) close() {
	_ = s.cmd.Process.Kill()
	_ = s.cmd.Wait()
}
