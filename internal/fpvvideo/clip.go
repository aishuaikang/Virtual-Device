package fpvvideo

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mp4/codecs"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/pmp4"

	"virtual-device-ui/internal/config"
)

// Silent excerpts from real FPV flights. See NOTICE.md for credits.
//
//go:embed clips/*.mp4
var clips embed.FS

type frame struct {
	nalus     [][]byte
	duration  time.Duration
	ptsOffset time.Duration // MP4 composition offset for reordered pictures
}

type source interface {
	next() (frame, error)
	close()
}

func openSource(path, preset string) (source, frame, error) {
	if path == "" {
		if err := config.ValidateFPVPreset(preset); err != nil {
			return nil, frame{}, err
		}
		f, err := clips.Open("clips/" + preset + ".mp4")
		if err != nil {
			return nil, frame{}, fmt.Errorf("FPV 视频预设无效: %w", err)
		}
		// Regular files in embed.FS implement io.Seeker and hold no OS handles.
		return openMP4(f.(io.ReadSeeker), nil)
	}
	if !filepath.IsAbs(path) {
		return nil, frame{}, errors.New("FPV 视频文件无法读取，请选择本机文件")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, frame{}, errors.New("FPV 视频文件无法读取，请重新选择文件")
	}
	if info.Size() == 0 {
		return nil, frame{}, errors.New("FPV 视频格式不支持，文件为空")
	}
	// H.264 MP4/MOV samples can be packetized directly with no transcoder.
	// Fragmented files, other codecs and containers use FFmpeg instead.
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v", ".mov":
		f, err := os.Open(path)
		if err != nil {
			return nil, frame{}, fmt.Errorf("FPV 视频文件无法读取: %w", err)
		}
		src, first, err := openMP4(f, f)
		if err == nil {
			return src, first, nil
		}
		f.Close()
	case ".mkv", ".webm", ".avi", ".ts", ".mts", ".m2ts":
	default:
		return nil, frame{}, errors.New("FPV 视频格式不支持")
	}
	return openTranscoder(path)
}

type mp4Source struct {
	track *pmp4.Track
	codec *codecs.H264
	index int
	file  io.Closer
}

// Only the sample index is retained. Each payload is read on demand even
// when the selected video is much larger than the built-in clips.
func openMP4(r io.ReadSeeker, file io.Closer) (*mp4Source, frame, error) {
	var movie pmp4.Presentation
	if err := movie.Unmarshal(r); err != nil {
		return nil, frame{}, err
	}
	for _, track := range movie.Tracks {
		video, ok := track.Codec.(*codecs.H264)
		if !ok || len(track.Samples) == 0 || len(video.SPS) == 0 || len(video.PPS) == 0 {
			continue
		}
		for _, sample := range track.Samples {
			if sample.Duration == 0 || sample.GetPayload == nil || sample.PayloadSize > h264.MaxAccessUnitSize {
				return nil, frame{}, errors.New("invalid MP4 video sample")
			}
		}
		src := &mp4Source{track: track, codec: video, file: file}
		first, err := src.next()
		if err != nil || !h264.IsRandomAccess(first.nalus) {
			return nil, frame{}, errors.New("missing MP4 keyframe")
		}
		return src, first, nil
	}
	return nil, frame{}, errors.New("missing H.264 track")
}

func (s *mp4Source) next() (frame, error) {
	sample := s.track.Samples[s.index]
	data, err := sample.GetPayload()
	if err != nil {
		return frame{}, err
	}
	var au h264.AVCC
	if err := au.Unmarshal(data); err != nil {
		return frame{}, err
	}
	if h264.IsRandomAccess(au) {
		// MP4 generally stores the parameter sets outside the video samples.
		au = append(h264.AVCC{s.codec.SPS, s.codec.PPS}, au...)
	}
	s.index = (s.index + 1) % len(s.track.Samples)
	scale := time.Duration(s.track.TimeScale)
	return frame{
		nalus:     au,
		duration:  time.Duration(sample.Duration) * time.Second / scale,
		ptsOffset: time.Duration(sample.PTSOffset) * time.Second / scale,
	}, nil
}

func (s *mp4Source) close() {
	if s.file != nil {
		s.file.Close()
	}
}
