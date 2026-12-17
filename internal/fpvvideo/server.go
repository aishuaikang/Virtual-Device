// Package fpvvideo serves the simulator's local, read-only FPV video feed.
package fpvvideo

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/bluenviron/gortsplib/v5"
	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/description"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"

	"virtual-device-ui/internal/simlog"
)

const streamPath = "/live/1_1"

// Only Run advances the reader. Each replacement begins with an IDR and has
// the same H.264 parameters as every other built-in clip.
type playback struct {
	source
	first  frame
	preset string // empty for a user-selected file
}

type Server struct {
	rtsp    *gortsplib.Server
	stream  *gortsplib.ServerStream
	active  atomic.Pointer[playback]
	encoder *rtph264.Encoder
	ready   atomic.Bool
	readers atomic.Int32
	play    chan struct{}
	done    chan struct{}
}

func listenAddress(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// Listen reserves the endpoint synchronously so a failed scene start can
// release it even if the playback worker has never run.
func Listen(host string, port int, path, preset string) (*Server, error) {
	// Only an explicit wildcard may expose the stream on every interface.
	if ip, err := netip.ParseAddr(host); err != nil || !ip.Is4() {
		return nil, errors.New("FPV RTSP 监听 IP 无效")
	}
	if path != "" {
		preset = ""
	}
	src, first, err := openSource(path, preset)
	if err != nil {
		return nil, err
	}
	video := &format.H264{PayloadTyp: 96, PacketizationMode: 1}
	for _, nalu := range first.nalus {
		// A transcoder's input buffer is reused after the frame is sent.
		switch h264.NALUType(nalu[0] & 0x1f) {
		case h264.NALUTypeSPS:
			video.SPS = bytes.Clone(nalu)
		case h264.NALUTypePPS:
			video.PPS = bytes.Clone(nalu)
		}
	}
	if video.SPS == nil || video.PPS == nil {
		src.close()
		return nil, errors.New("FPV 视频格式不支持，缺少 H.264 参数")
	}
	encoder, err := video.CreateEncoder()
	if err != nil {
		src.close()
		return nil, err
	}
	s := &Server{encoder: encoder, play: make(chan struct{}, 1), done: make(chan struct{})}
	s.active.Store(&playback{source: src, first: first, preset: preset})
	if err := s.bind(host, port); err != nil {
		src.close()
		return nil, fmt.Errorf("FPV RTSP 监听 %s 失败: %w", listenAddress(host, port), err)
	}
	s.stream = &gortsplib.ServerStream{
		Server: s.rtsp,
		Desc: &description.Session{
			Title: "FPV SIM",
			Medias: []*description.Media{{
				Type: description.MediaTypeVideo, Formats: []format.Format{video},
			}},
		},
	}
	if err := s.stream.Initialize(); err != nil {
		s.rtsp.Close()
		src.close()
		return nil, err
	}
	s.ready.Store(true)
	go func() {
		_ = s.rtsp.Wait()
		s.ready.Store(false)
		s.stream.Close()
		src.close()
		close(s.done)
	}()
	return s, nil
}

func (s *Server) bind(host string, port int) error {
	// RTSP clients negotiate consecutive, even/odd UDP ports for RTP/RTCP.
	// Retry only a collision on these private ports, never change the public URL.
	for attempt := 0; ; attempt++ {
		rtpPort := 49152 + 2*rand.IntN(8192)
		s.rtsp = &gortsplib.Server{
			Handler:        s,
			Listen:         listenRTSP,
			RTSPAddress:    listenAddress(host, port),
			UDPRTPAddress:  listenAddress(host, rtpPort),
			UDPRTCPAddress: listenAddress(host, rtpPort+1),
		}
		err := s.rtsp.Start()
		var op *net.OpError
		if attempt >= 7 || !errors.Is(err, syscall.EADDRINUSE) ||
			!errors.As(err, &op) || !strings.HasPrefix(op.Net, "udp") {
			return err
		}
	}
}

func (s *Server) URL() string {
	if !s.ready.Load() {
		return ""
	}
	return playbackURL(*s.rtsp.NetListener().Addr().(*net.TCPAddr))
}

func playbackURL(addr net.TCPAddr) string {
	if addr.IP.IsUnspecified() {
		// Provide a playable local URL when listening on every interface.
		addr.IP = net.IPv4(127, 0, 0, 1)
	}
	return "rtsp://" + addr.String() + streamPath
}

func (s *Server) Stop() {
	s.rtsp.Close()
	<-s.done
}

// SetPreset replaces only built-in footage. User files may have different
// codecs or dimensions, so switching to or from one requires a new session.
func (s *Server) SetPreset(preset string) error {
	current := s.active.Load()
	if current.preset == "" || current.preset == preset {
		return nil
	}
	src, first, err := openSource("", preset)
	if err != nil {
		return err
	}
	s.active.Store(&playback{source: src, first: first, preset: preset})
	return nil
}

// Run shares one real-time clock across clients. Keep RTP time and sequence
// numbers continuous when the sample loops, independent of simulation speed.
func (s *Server) Run() {
	logger := simlog.New("fpv", "FPV")
	if url := s.URL(); url != "" {
		logger.Info("RTSP 监听就绪", "local", url)
	}
	timer := time.NewTimer(0)
	timer.Stop()
	defer timer.Stop()
	origin, baseTS := time.Now(), rand.Uint32()
	current := s.active.Load()
	f := current.first
	var next time.Time
	for {
		select {
		case <-s.done:
			return
		case <-s.play:
			// OnPlay runs just before the library registers the reader.
			// Wait briefly before sending the new viewer's first keyframe.
			next = time.Time{}
			timer.Reset(10 * time.Millisecond)
			continue
		case <-timer.C:
		}
		if s.readers.Load() == 0 {
			continue
		}
		if selected := s.active.Load(); selected != current {
			current, f = selected, selected.first
		}
		var err error
		if next.IsZero() {
			if mp4, ok := current.source.(*mp4Source); ok {
				mp4.index, f = 1%len(mp4.track.Samples), current.first
			} else {
				// The transcoder's pipe cannot seek. Resume on its next IDR.
				for err == nil && !h264.IsRandomAccess(f.nalus) {
					f, err = current.next()
				}
			}
		}
		if next.IsZero() || time.Since(next) > time.Second {
			next = time.Now()
		}
		// Send in decoding order. The RTP clock encodes presentation time.
		pts := next.Sub(origin) + f.ptsOffset
		timestamp := baseTS + uint32(int64(math.Round(pts.Seconds()*90000)))
		if err == nil {
			err = s.writeFrame(f.nalus, timestamp)
		}
		if err == nil {
			next = next.Add(f.duration)
			f, err = current.next()
		}
		if err != nil {
			if s.ready.Load() {
				logger.Error("RTSP 视频发送失败", "err", err)
				s.Stop()
			}
			return
		}
		timer.Reset(time.Until(next))
	}
}

func (s *Server) writeFrame(frame [][]byte, timestamp uint32) error {
	packets, err := s.encoder.Encode(frame)
	if err != nil {
		return err
	}
	for _, packet := range packets {
		packet.Timestamp = timestamp
		if err := s.stream.WritePacketRTP(s.stream.Desc.Medias[0], packet); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) lookup(path string) (*base.Response, *gortsplib.ServerStream, error) {
	if path != streamPath {
		return &base.Response{StatusCode: base.StatusNotFound}, nil, nil
	}
	// The listener opens before gortsplib allows the stream to be initialized.
	if !s.ready.Load() {
		return &base.Response{StatusCode: base.StatusServiceUnavailable}, nil, nil
	}
	return &base.Response{StatusCode: base.StatusOK}, s.stream, nil
}

func (s *Server) OnDescribe(ctx *gortsplib.ServerHandlerOnDescribeCtx) (*base.Response, *gortsplib.ServerStream, error) {
	return s.lookup(ctx.Path)
}

func (s *Server) OnSetup(ctx *gortsplib.ServerHandlerOnSetupCtx) (*base.Response, *gortsplib.ServerStream, error) {
	return s.lookup(ctx.Path)
}

func (s *Server) OnPlay(ctx *gortsplib.ServerHandlerOnPlayCtx) (*base.Response, error) {
	if ctx.Session.State() != gortsplib.ServerSessionStatePlay && s.readers.Add(1) == 1 {
		select {
		case s.play <- struct{}{}:
		default:
		}
	}
	return &base.Response{StatusCode: base.StatusOK}, nil
}

func (s *Server) OnPause(ctx *gortsplib.ServerHandlerOnPauseCtx) (*base.Response, error) {
	s.removeReader(ctx.Session)
	return &base.Response{StatusCode: base.StatusOK}, nil
}

func (s *Server) OnSessionClose(ctx *gortsplib.ServerHandlerOnSessionCloseCtx) {
	s.removeReader(ctx.Session)
}

func (s *Server) removeReader(session *gortsplib.ServerSession) {
	if session.State() == gortsplib.ServerSessionStatePlay {
		s.readers.Add(-1)
	}
}
