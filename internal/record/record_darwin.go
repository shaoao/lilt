//go:build darwin

package record

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// AVAudioRecorder is the system's own recorder, the same engine QuickTime
// and Voice Memos use. Calling it through purego keeps the app's universal
// build free of cgo, the way the input-method switch already is.
//
// The recorder writes a 16 kHz, 16-bit, mono LPCM WAV to a temporary file.
// While it records, the session's goroutine tails that file as it grows, so
// the same bytes serve both the streaming check and the final full pass;
// there is no second copy of the audio in memory.

var (
	fwOnce   sync.Once
	fwErr    error
	selCache sync.Map // string -> objc.SEL

	// keepBlocks holds every permission block for the life of the process.
	// Releasing one from inside the system's permission callback is what
	// crashed earlier builds; a single block per run costs nothing.
	keepBlocksMu sync.Mutex
	keepBlocks   []objc.Block
)

// sel returns a cached selector for an Objective-C message name.
func sel(name string) objc.SEL {
	if v, ok := selCache.Load(name); ok {
		return v.(objc.SEL)
	}
	s := objc.RegisterName(name)
	selCache.Store(name, s)
	return s
}

// cstr is a Go string made safe to pass as a NUL-terminated C string.
func cstr(s string) string { return s + "\x00" }

func loadFrameworks() error {
	fwOnce.Do(func() {
		if _, err := purego.Dlopen("/System/Library/Frameworks/AVFoundation.framework/AVFoundation",
			purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			fwErr = errors.New("系统缺少录音组件（AVFoundation）")
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/AVFAudio.framework/AVFAudio",
			purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			fwErr = errors.New("系统缺少录音组件（AVFAudio）")
			return
		}
		if _, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			fwErr = errors.New("系统缺少 Objective-C 运行库")
			return
		}
		if objc.GetClass("AVCaptureDevice") == 0 || objc.GetClass("AVAudioRecorder") == 0 {
			fwErr = errors.New("系统没有可用的录音设备接口")
		}
	})
	return fwErr
}

// nsString makes an autoreleased NSString. The caller drains its pool, and
// must stay on the same OS thread as the pool while doing so.
func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), cstr(s))
}

// nsStringOwned makes an NSString the caller owns. It needs no pool.
func nsStringOwned(s string) objc.ID {
	cls := objc.ID(objc.GetClass("NSString"))
	obj := cls.Send(sel("alloc"))
	if obj == 0 {
		return 0
	}
	return obj.Send(sel("initWithUTF8String:"), cstr(s))
}

// goString copies an NSString into Go memory.
func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[unsafe.Pointer](s, sel("UTF8String"))
	if p == nil {
		return ""
	}
	var b []byte
	for i := uintptr(0); i < 1<<20; i++ {
		c := *(*byte)(unsafe.Add(p, i))
		if c == 0 {
			break
		}
		b = append(b, c)
	}
	return string(b)
}

// Authorize asks the system for microphone access when it has not been
// decided yet and waits for the learner's answer. It may block while the
// permission sheet is up, so the reading page runs it off the frame loop.
//
// The calling goroutine is locked to its OS thread: every Objective-C
// autorelease pool belongs to the thread that made it, and a goroutine that
// parks while the permission sheet is up could otherwise resume on another
// thread and drain the wrong pool.
func Authorize() error {
	if err := loadFrameworks(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	dev := objc.GetClass("AVCaptureDevice")
	if dev == 0 {
		return errors.New("系统没有可用的麦克风接口")
	}
	media := nsStringOwned("soun") // AVMediaTypeAudio
	if media == 0 {
		return errors.New("系统没有可用的麦克风接口")
	}
	defer media.Send(sel("release"))
	status := objc.Send[int64](objc.ID(dev), sel("authorizationStatusForMediaType:"), media)
	switch status {
	case 3: // authorized
		return nil
	case 2:
		return errors.New("麦克风权限被拒绝：请在系统设置 → 隐私与安全性 → 麦克风中允许 Lilt 后重试")
	case 1:
		return errors.New("系统限制了麦克风访问，无法录音")
	}
	// not determined: ask. The completion handler runs on a system queue.
	ok, answered := requestMicAccess(objc.ID(dev), media)
	if !answered {
		return errors.New("等待麦克风权限超时，请再试一次")
	}
	return micDenied(ok)
}

// requestMicAccess asks the system for microphone access and waits up to 45
// seconds for the answer. The completion block takes the block itself first,
// the way the Objective-C block calling convention expects.
func requestMicAccess(dev, media objc.ID) (granted, answered bool) {
	ch := make(chan bool, 1)
	block := objc.NewBlock(func(_ objc.Block, granted bool) {
		select {
		case ch <- granted:
		default:
		}
	})
	keepBlocksMu.Lock()
	keepBlocks = append(keepBlocks, block)
	keepBlocksMu.Unlock()
	dev.Send(sel("requestAccessForMediaType:completionHandler:"), media, block)
	runtime.KeepAlive(media)
	runtime.KeepAlive(block)
	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	select {
	case ok := <-ch:
		return ok, true
	case <-timer.C:
		return false, false
	}
}

var errMicDenied = errors.New("麦克风权限被拒绝：请在系统设置 → 隐私与安全性 → 麦克风中允许 Lilt 后重试")

func micDenied(granted bool) error {
	if granted {
		return nil
	}
	return errMicDenied
}

// Session is one live microphone recording.
type Session struct {
	path string
	dir  string

	mu      sync.Mutex
	rec     objc.ID
	stopped bool
	removed bool
}

// Begin creates the temporary WAV and starts recording. Call it after
// Authorize has returned nil; it is quick and can run on the UI thread.
func Begin() (*Session, error) {
	if err := loadFrameworks(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	dir, err := os.MkdirTemp("", "lilt-pron-*")
	if err != nil {
		return nil, errors.New("无法创建临时录音文件")
	}
	path := filepath.Join(dir, "take.wav")

	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("alloc"))
	pool = objc.Send[objc.ID](pool, sel("init"))
	defer pool.Send(sel("drain"))

	url := objc.ID(objc.GetClass("NSURL")).Send(sel("fileURLWithPath:"), nsString(path))
	if url == 0 {
		_ = os.RemoveAll(dir)
		return nil, errors.New("无法创建临时录音文件")
	}
	settings := objc.ID(objc.GetClass("NSMutableDictionary")).Send(sel("dictionary"))
	setInt := func(key string, v int32) {
		num := objc.ID(objc.GetClass("NSNumber")).Send(sel("numberWithInt:"), v)
		settings.Send(sel("setObject:forKey:"), num, nsString(key))
	}
	// kAudioFormatLinearPCM = 'lpcm'
	setInt("AVFormatIDKey", 0x6c70636d)
	setInt("AVSampleRateKey", SampleRate)
	setInt("AVNumberOfChannelsKey", Channels)
	setInt("AVLinearPCMBitDepthKey", Bits)
	setInt("AVLinearPCMIsFloatKey", 0)
	setInt("AVLinearPCMIsBigEndianKey", 0)

	var outErr objc.ID
	cls := objc.ID(objc.GetClass("AVAudioRecorder"))
	rec := objc.Send[objc.ID](cls, sel("alloc"))
	rec = objc.Send[objc.ID](rec, sel("initWithURL:settings:error:"), url, settings, unsafe.Pointer(&outErr))
	runtime.KeepAlive(settings)
	runtime.KeepAlive(url)
	if rec == 0 {
		msg := "麦克风没有启动"
		if outErr != 0 {
			if d := goString(objc.Send[objc.ID](outErr, sel("localizedDescription"))); d != "" {
				msg = "麦克风没有启动：" + d
			}
		}
		_ = os.RemoveAll(dir)
		return nil, errors.New(msg)
	}
	rec.Send(sel("setDelegate:"), objc.ID(0))
	prepared := objc.Send[bool](rec, sel("prepareToRecord"))
	if !prepared {
		rec.Send(sel("release"))
		_ = os.RemoveAll(dir)
		return nil, errors.New("录音器没有准备好")
	}
	if !objc.Send[bool](rec, sel("record")) {
		rec.Send(sel("release"))
		_ = os.RemoveAll(dir)
		return nil, errors.New("麦克风没有开始录音，请检查输入设备")
	}
	return &Session{path: path, dir: dir, rec: rec}, nil
}

// Path is the temporary WAV file being written.
func (s *Session) Path() string { return s.path }

// Stop ends the recording and finalises the WAV header. It is idempotent.
func (s *Session) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.stopped || s.rec == 0 {
		s.mu.Unlock()
		return
	}
	s.stopped = true
	rec := s.rec
	s.rec = 0
	s.mu.Unlock()
	rec.Send(sel("stop"))
	rec.Send(sel("release"))
}

// Remove stops the recording and deletes the temporary folder.
func (s *Session) Remove() {
	if s == nil {
		return
	}
	s.Stop()
	s.mu.Lock()
	if s.removed {
		s.mu.Unlock()
		return
	}
	s.removed = true
	dir := s.dir
	s.mu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

// recording reports whether the system says it is still recording.
func (s *Session) recording() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	rec := s.rec
	s.mu.Unlock()
	if rec == 0 {
		return false
	}
	return objc.Send[bool](rec, sel("isRecording"))
}
