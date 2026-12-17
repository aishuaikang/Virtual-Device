package fpvvideo

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluenviron/gortsplib/v5"
	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/pion/rtp"
)

func TestEmbeddedClips(t *testing.T) {
	var sps, pps []byte
	for _, preset := range []string{"coast", "forest", "ridge", "vineyard"} {
		t.Run(preset, func(t *testing.T) {
			src, first, err := openSource("", preset)
			if err != nil {
				t.Fatal(err)
			}
			defer src.close()
			clip := src.(*mp4Source)
			if sps == nil {
				sps, pps = clip.codec.SPS, clip.codec.PPS
			} else if !bytes.Equal(clip.codec.SPS, sps) || !bytes.Equal(clip.codec.PPS, pps) {
				t.Fatal("live switching requires identical H.264 parameter sets")
			}
			checkEmbeddedClip(t, clip, first)
		})
	}
}

func checkEmbeddedClip(t *testing.T, clip *mp4Source, first frame) {
	t.Helper()
	var err error
	var sps h264.SPS
	if err := sps.Unmarshal(clip.codec.SPS); err != nil {
		t.Fatal(err)
	}
	if sps.Width() != 1280 || sps.Height() != 720 {
		t.Fatalf("unexpected video format: %dx%d", sps.Width(), sps.Height())
	}
	const fps = 25
	if count := len(clip.track.Samples); count < fps || count%fps != 0 {
		t.Fatalf("incomplete video loop: %d frames", count)
	}
	f := first
	for i := range len(clip.track.Samples) + 1 {
		if h264.IsRandomAccess(f.nalus) != (i%fps == 0) || f.duration != time.Second/fps || f.ptsOffset != 0 {
			t.Fatalf("unexpected frame timing or keyframe at frame %d", i)
		}
		if f, err = clip.next(); err != nil {
			t.Fatal(err)
		}
	}
}

func keyframeID(au [][]byte) [32]byte {
	for _, nalu := range au {
		if h264.NALUType(nalu[0]&0x1f) == h264.NALUTypeIDR {
			return sha256.Sum256(nalu)
		}
	}
	return [32]byte{}
}

func TestRTSPPlayback(t *testing.T) {
	for _, tc := range []struct {
		host     string
		protocol gortsplib.Protocol
	}{
		{"127.0.0.1", gortsplib.ProtocolTCP},
		{"127.0.0.1", gortsplib.ProtocolUDP},
		{"0.0.0.0", gortsplib.ProtocolTCP},
		{"0.0.0.0", gortsplib.ProtocolUDP},
	} {
		t.Run(tc.host+"/"+tc.protocol.String(), func(t *testing.T) {
			s, err := Listen(tc.host, 0, "", "coast")
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			for _, addr := range []string{s.rtsp.NetListener().Addr().String(), s.rtsp.UDPRTPAddress, s.rtsp.UDPRTCPAddress} {
				if ip, _, err := net.SplitHostPort(addr); err != nil || ip != tc.host {
					t.Fatalf("bound %q, expected IP %s", addr, tc.host)
				}
			}
			// Shorten the clip to exercise a loop boundary without a ten-second test.
			clip := s.active.Load().source.(*mp4Source)
			clip.track.Samples = clip.track.Samples[:2]
			done := make(chan struct{})
			go func() { defer close(done); s.Run() }()
			u, err := base.ParseURL(s.URL())
			if err != nil || u.Path != "/live/1_1" || u.Hostname() != "127.0.0.1" {
				t.Fatalf("bad playback URL: %q, %v", s.URL(), err)
			}
			c := &gortsplib.Client{Scheme: u.Scheme, Host: u.Host, Protocol: &tc.protocol}
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			invalid := u.Clone()
			invalid.Path = "/live/1_2"
			if _, res, err := c.Describe(invalid); err == nil || res == nil || res.StatusCode != base.StatusNotFound {
				t.Fatalf("unexpected response for unknown path: %+v, %v", res, err)
			}
			desc, _, err := c.Describe(u)
			if err != nil {
				t.Fatal(err)
			}
			var video *format.H264
			media := desc.FindFormat(&video)
			if media == nil || len(video.SPS) == 0 || len(video.PPS) == 0 {
				t.Fatal("missing H.264 parameters in SDP")
			}
			if _, err := c.Setup(desc.BaseURL, media, 0, 0); err != nil {
				t.Fatal(err)
			}
			decoder, err := video.CreateDecoder()
			if err != nil {
				t.Fatal(err)
			}
			type frame struct {
				timestamp uint32
				key       [32]byte
				err       error
			}
			received := make(chan frame, 16)
			c.OnPacketRTP(media, video, func(packet *rtp.Packet) {
				au, err := decoder.Decode(packet)
				if errors.Is(err, rtph264.ErrMorePacketsNeeded) {
					return
				}
				select {
				case received <- frame{packet.Timestamp, keyframeID(au), err}:
				default:
				}
			})
			if _, err := c.Play(nil); err != nil {
				t.Fatal(err)
			}
			var previous frame
			for i := range 5 {
				select {
				case got := <-received:
					if got.err != nil || (i != 0 && (got.timestamp-previous.timestamp != 3600 || got.key == previous.key)) {
						t.Fatalf("RTP discontinuity at frame %d: %+v after %+v", i, got, previous)
					}
					previous = got
				case <-time.After(3 * time.Second):
					t.Fatal("no decodable RTP frames")
				}
			}
			for _, preset := range []string{"forest", "ridge", "vineyard", "coast"} {
				url := s.URL()
				if err := s.SetPreset(preset); err != nil || s.URL() != url {
					t.Fatalf("switch to %s: %v, url %s", preset, err, s.URL())
				}
				target := keyframeID(s.active.Load().first.nalus)
				timeout := time.After(2 * time.Second)
				for {
					select {
					case got := <-received:
						if got.err != nil || got.timestamp-previous.timestamp != 3600 {
							t.Fatalf("RTP discontinuity switching to %s: %+v after %+v", preset, got, previous)
						}
						previous = got
					case <-timeout:
						t.Fatalf("missing new keyframe for %s", preset)
					}
					if previous.key == target {
						break
					}
				}
			}
			current := s.active.Load()
			if err := s.SetPreset("../ridge"); err == nil || s.active.Load() != current {
				t.Fatal("an invalid switch must leave the current source intact")
			}
			if err := s.SetPreset("coast"); err != nil || s.active.Load() != current {
				t.Fatal("syncing an unchanged preset must not restart playback")
			}
			if _, err := c.Pause(); err != nil || s.readers.Load() != 0 {
				t.Fatalf("pause did not stop playback: %v", err)
			}
			if _, err := c.Play(nil); err != nil || s.readers.Load() != 1 {
				t.Fatalf("resume failed: %v", err)
			}
			s.Stop()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("playback worker did not stop with an active reader")
			}
			if s.URL() != "" || s.readers.Load() != 0 {
				t.Fatal("server retained an address or viewer after stop")
			}
		})
	}
}

func TestPlaybackURLUsesSelectedInterface(t *testing.T) {
	addr := net.TCPAddr{IP: net.IPv4(192, 0, 2, 25), Port: 8554}
	if got := playbackURL(addr); got != "rtsp://192.0.2.25:8554/live/1_1" {
		t.Fatalf("unexpected LAN URL: %q", got)
	}
}

func TestRTSPRequiresExplicitIP(t *testing.T) {
	for _, host := range []string{"", "localhost", "127.0.0.1:554", "::ffff:0.0.0.0"} {
		s, err := Listen(host, 0, "", "coast")
		if err == nil {
			s.Stop()
			t.Fatalf("unexpected RTSP listener for %q", host)
		}
		if !strings.Contains(err.Error(), "FPV RTSP 监听 IP") {
			t.Fatalf("unexpected error for %q: %v", host, err)
		}
	}
}

func TestStopBeforeRunReleasesAllListeners(t *testing.T) {
	s, err := Listen("127.0.0.1", 0, "", "coast")
	if err != nil {
		t.Fatal(err)
	}
	addr := s.rtsp.NetListener().Addr().String()
	s.Stop()
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	for _, addr := range []string{s.rtsp.UDPRTPAddress, s.rtsp.UDPRTCPAddress} {
		conn, err := net.ListenPacket("udp4", addr)
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
	}
}

func TestLocalFileSelection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "本地 航拍.MP4")
	data, err := clips.ReadFile("clips/forest.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	s, err := Listen("127.0.0.1", 0, path, "coast")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	file := s.active.Load()
	if clip, ok := file.source.(*mp4Source); !ok || clip.file == nil || file.preset != "" {
		t.Fatalf("expected a file-backed H.264 reader, got %T", file.source)
	}
	if err := s.SetPreset("ridge"); err != nil || s.active.Load() != file {
		t.Fatal("a live preset change replaced the custom file")
	}
	empty := filepath.Join(dir, "empty.mp4")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, empty, "relative.mp4", "rtsp://example.invalid/live", filepath.Join(dir, "missing.mp4")} {
		if _, _, err := openSource(path, "coast"); err == nil || !strings.Contains(err.Error(), "FPV 视频") {
			t.Errorf("expected an actionable error for %q, got %v", path, err)
		}
	}
}
