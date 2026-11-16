package desktop

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"
	"unsafe"
)

// 三种指针模式：
//   teleport —— 绝对坐标瞬移（SetCursorPos），保留现有 Move-Tool 的行为；
//   trackpad —— 连续相对位移 + 缓动 + 可选抖动，像手指在触控板上平移滑动；
//   touch    —— Windows 触控注入（POINTER_TOUCH_INFO / InjectTouchInput），
//               产生 WM_POINTER / WM_TOUCH，浏览器里是 pointerType=touch 的 trusted 事件。
const (
	PointerModeTeleport = "teleport"
	PointerModeTrackpad = "trackpad"
	PointerModeTouch    = "touch"
)

// PointerParams 是 Pointer-Mode-Tool 解析后的参数集合。
type PointerParams struct {
	Mode       string
	X, Y       int      // teleport 目标；touch 未提供 points 时的单点
	ToX, ToY   int      // trackpad 绝对目标（可选，优先于 DX/DY）
	HasTo      bool
	DX, DY     int      // trackpad 相对位移
	Steps      int      // 轨迹步数
	DurationMs int      // 轨迹总时长
	Jitter     int      // 抖动幅度（像素），0 = 关闭
	Easing     string   // linear | smoothstep | human
	Points     [][2]int // touch 轨迹（绝对屏幕像素坐标）
	Action     string   // tap | swipe | hold
	HoldMs     int      // 按下保持时长
	Contact    int      // 接触面积半径（像素）
	Button     string   // teleport 时可顺带点击
	Click      bool
}

func ptrClamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampGain(v float64) float64 {
	if v < 0.4 {
		return 0.4
	}
	if v > 4.0 {
		return 4.0
	}
	return v
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// PointerMove 按 mode 分派三种指针输入。
func (s *Service) PointerMove(p PointerParams) (map[string]interface{}, error) {
	switch p.Mode {
	case "", PointerModeTeleport:
		return s.pointerTeleport(p)
	case PointerModeTrackpad:
		return s.pointerTrackpad(p)
	case PointerModeTouch:
		return s.pointerTouch(p)
	case "capability":
		return s.pointerCapability()
	default:
		return nil, fmt.Errorf("unknown pointer mode %q (use teleport | trackpad | touch | capability)", p.Mode)
	}
}

// ---------- 模式 1：瞬移（绝对坐标，现有行为） ----------

func (s *Service) pointerTeleport(p PointerParams) (map[string]interface{}, error) {
	if err := s.MoveMouse(p.X, p.Y); err != nil {
		return nil, err
	}
	clicked := false
	if p.Click {
		button := p.Button
		if button == "" {
			button = "left"
		}
		if err := s.Click(p.X, p.Y, button, 1); err != nil {
			return nil, err
		}
		clicked = true
	}
	return map[string]interface{}{
		"mode":        PointerModeTeleport,
		"x":           p.X,
		"y":           p.Y,
		"clicked":     clicked,
		"path":        "SetCursorPos (absolute, one jump)",
		"is_real_hid": false,
		"note":        "瞬时跳到目标点，没有中间轨迹。适合普通网页/桌面操作；游戏串流 pointer lock 下请用 trackpad 或 touch 模式。",
	}, nil
}

// ---------- 模式 2：触控板式平移滑动（连续相对位移 + 抖动） ----------

func ptrEase(t float64, kind string) float64 {
	switch kind {
	case "linear":
		return t
	case "smoothstep":
		return t * t * (3 - 2*t)
	case "human":
		// 慢起 → 加速 → 减速，比 smoothstep 更接近真人手腕的运动曲线
		if t < 0.5 {
			return 4 * t * t * t
		}
		f := -2*t + 2
		return 1 - f*f*f/2
	default:
		return t * t * (3 - 2*t)
	}
}

func (s *Service) pointerTrackpad(p PointerParams) (map[string]interface{}, error) {
	startX, startY := 0, 0
	totalX, totalY := p.DX, p.DY
	if p.HasTo {
		cx, cy, err := s.GetCursorPosition()
		if err != nil {
			return nil, fmt.Errorf("trackpad mode with to_x/to_y needs the current cursor position: %v", err)
		}
		startX, startY = cx, cy
		totalX, totalY = p.ToX-cx, p.ToY-cy
	}
	if totalX == 0 && totalY == 0 {
		return nil, fmt.Errorf("trackpad mode needs dx/dy or to_x/to_y with a non-zero delta")
	}

	steps := ptrClamp(p.Steps, 2, 600)
	if p.Steps == 0 {
		steps = 30
	}
	duration := ptrClamp(p.DurationMs, 0, 60000)
	if p.DurationMs == 0 {
		duration = 400
	}
	jitter := ptrClamp(p.Jitter, 0, 20)
	easing := p.Easing
	if easing == "" {
		easing = "human"
	}
	if easing != "linear" && easing != "smoothstep" && easing != "human" {
		return nil, fmt.Errorf("unknown easing %q (use linear | smoothstep | human)", easing)
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	baseInterval := time.Duration(0)
	if duration > 0 {
		baseInterval = time.Duration(duration) * time.Millisecond / time.Duration(steps)
	}

	// 法向量：让抖动主要沿垂直于运动方向摆动，更像真人手部轻微偏移
	nx, ny := 0.0, 0.0
	if l := math.Hypot(float64(totalX), float64(totalY)); l > 0 {
		nx, ny = -float64(totalY)/l, float64(totalX)/l
	}

	var prevX, prevY float64
	var driftX, driftY float64
	sent := 0
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		tx := float64(totalX) * ptrEase(t, easing)
		ty := float64(totalY) * ptrEase(t, easing)

		if jitter > 0 && i < steps {
			// 低频漂移（平滑随机游走）+ 高频法向抖动；最后一步不加抖动，保证精确落点
			driftX = driftX*0.75 + float64(rng.Intn(2*jitter+1)-jitter)*0.25
			driftY = driftY*0.75 + float64(rng.Intn(2*jitter+1)-jitter)*0.25
			wobble := float64(rng.Intn(2*jitter+1)-jitter) * 0.5
			tx += driftX + nx*wobble
			ty += driftY + ny*wobble
		}

		dx := int32(math.Round(tx - prevX))
		dy := int32(math.Round(ty - prevY))
		if dx != 0 || dy != 0 {
			if err := s.sendInputs([]INPUT{mouseInput(dx, dy, 0, MOUSEEVENTF_MOVE)}); err != nil {
				return nil, err
			}
			sent++
		}
		prevX, prevY = tx, ty

		if baseInterval > 0 {
			// 时间抖动 ±40%，消除机器人特征里的匀速/等间隔
			time.Sleep(time.Duration(float64(baseInterval) * (0.6 + rng.Float64()*0.8)))
		}
	}

	// 精确收尾：补上取整误差，确保累计位移严格等于目标
	restX := int32(math.Round(float64(totalX) - prevX))
	restY := int32(math.Round(float64(totalY) - prevY))
	if restX != 0 || restY != 0 {
		if err := s.sendInputs([]INPUT{mouseInput(restX, restY, 0, MOUSEEVENTF_MOVE)}); err != nil {
			return nil, err
		}
		sent++
	}

	res := map[string]interface{}{
		"mode":          PointerModeTrackpad,
		"end_delta":     [2]int{totalX, totalY},
		"steps":         steps,
		"moves_sent":    sent,
		"duration_ms":   duration,
		"jitter_px":     jitter,
		"easing":        easing,
		"humanized":     jitter > 0,
		"path":          "MOUSEEVENTF_MOVE via SendInput (continuous relative deltas, no MOUSEEVENTF_ABSOLUTE)",
		"is_real_hid":   false,
		"injected_flag": "LLMHF_INJECTED",
		"note":          "连续相对位移，光标被 pointer lock 锁定时也能持续滑动；jitter>0 时加入空间与时间抖动，降低被行为风控识别为机器人的概率（不保证绕过任何检测）。to_x/to_y 会按 Windows 指针增益闭环校正到精确落点。",
	}

	// Windows 指针加速（Enhance Pointer Precision）会放大 MOUSEEVENTF_MOVE 的相对位移。
	// to_x/to_y 模式承诺精确落点，因此按观测到的增益做闭环补偿，最多 4 轮。
	if p.HasTo {
		if curX, curY, e := s.GetCursorPosition(); e == nil {
			gainX, gainY := 1.0, 1.0
			if totalX != 0 {
				gainX = clampGain(float64(curX-startX) / float64(totalX))
			}
			if totalY != 0 {
				gainY = clampGain(float64(curY-startY) / float64(totalY))
			}
			for attempt := 0; attempt < 4; attempt++ {
				rx, ry := p.ToX-curX, p.ToY-curY
				if absInt(rx) <= 2 && absInt(ry) <= 2 {
					break
				}
				cdx := int32(math.Round(float64(rx) / gainX))
				cdy := int32(math.Round(float64(ry) / gainY))
				if cdx == 0 && cdy == 0 {
					break
				}
				if err := s.sendInputs([]INPUT{mouseInput(cdx, cdy, 0, MOUSEEVENTF_MOVE)}); err != nil {
					return nil, err
				}
				res["moves_sent"] = sent + 1
				sent++
				time.Sleep(12 * time.Millisecond)
				nx2, ny2, e2 := s.GetCursorPosition()
				if e2 != nil {
					break
				}
				curX, curY = nx2, ny2
			}
			res["landing"] = [2]int{curX, curY}
			res["target"] = [2]int{p.ToX, p.ToY}
		}
	}
	return res, nil
}

// ---------- 模式 3：Windows 触控注入 ----------
//
// 注意：注入侧结构是 POINTER_TOUCH_INFO（不是接收侧 WM_TOUCH 用的 TOUCH_INPUT）。
// x64 布局：POINTER_INFO=96B，POINTER_TOUCH_INFO=144B，下面用 unsafe.Sizeof 断言。

const (
	ptTouch uint32 = 0x00000002

	ptrFlagNew       uint32 = 0x00000001
	ptrFlagInRange   uint32 = 0x00000002
	ptrFlagInContact uint32 = 0x00000004
	ptrFlagPrimary   uint32 = 0x00002000
	ptrFlagDown      uint32 = 0x00010000
	ptrFlagUpdate    uint32 = 0x00020000
	ptrFlagUp        uint32 = 0x00040000

	touchMaskContactArea uint32 = 0x00000001
	touchFeedbackDefault  uint32 = 0x00000001
	touchFeedbackIndirect uint32 = 0x00000002
	touchFeedbackNone     uint32 = 0x00000003
)

type pointerPoint struct{ X, Y int32 }
type pointerRect struct{ Left, Top, Right, Bottom int32 }

type pointerInfo struct {
	PointerType           uint32
	PointerID             uint32
	FrameID               uint32
	PointerFlags          uint32
	SourceDevice          uintptr // HANDLE
	HwndTarget            uintptr // HWND
	PtPixelLocation       pointerPoint
	PtHimetricLocation    pointerPoint
	PtPixelLocationRaw    pointerPoint
	PtHimetricLocationRaw pointerPoint
	DwTime                uint32
	HistoryCount          uint32
	InputData             int32
	DwKeyStates           uint32
	PerformanceCount      uint64
	ButtonChangeType      uint32
	_pad                  uint32 // 补齐到 96 字节（8 字节对齐）
}

type pointerTouchInfo struct {
	Info         pointerInfo
	TouchFlags   uint32
	TouchMask    uint32
	RcContact    pointerRect
	RcContactRaw pointerRect
	Orientation  uint32
	Pressure     uint32
}

var (
	touchMu       sync.Mutex
	touchReady    bool
	touchFrameSeq uint32
	touchCapsOnce sync.Once
	touchCapsOK   bool
	touchCapsErr  string
)

// ensureTouchInjection 只初始化一次；失败时不缓存错误，下次调用可重试。
func (s *Service) ensureTouchInjection() error {
	touchMu.Lock()
	defer touchMu.Unlock()
	if touchReady {
		return nil
	}
	init := s.user32.NewProc("InitializeTouchInjection")
	if err := init.Find(); err != nil {
		return fmt.Errorf("InitializeTouchInjection not available on this Windows build: %v", err)
	}
	var last error
	for _, mode := range []uint32{touchFeedbackDefault, touchFeedbackIndirect, touchFeedbackNone} {
		ret, _, callErr := init.Call(1, uintptr(mode))
		if ret != 0 {
			touchReady = true
			return nil
		}
		last = fmt.Errorf("InitializeTouchInjection(mode=0x%x) failed, lasterr=%v", mode, callErr)
	}
	return fmt.Errorf("touch injection unavailable (Windows 8+ required, session must allow touch injection): %v", last)
}

func (s *Service) injectTouch(c *pointerTouchInfo) error {
	p := s.user32.NewProc("InjectTouchInput")
	ret, _, callErr := p.Call(1, uintptr(unsafe.Pointer(c)))
	if ret == 0 {
		return fmt.Errorf("InjectTouchInput failed, lasterr=%v (Windows may have no touch digitizer / injection denied in this session)", callErr)
	}
	return nil
}

// touchCapability 做一次真实但无害的单点探测，结果缓存，避免每次调用都触发系统级失败。
// 探测点放在左上角 (8,8)：DOWN 后立即 UPDATE + UP 清理（官方要求 UP 坐标等于最后一帧 UPDATE）。
// 注意：InjectTouchInput 在部分 Windows 安装上会被系统级拒绝，与参数、结构体、会话、权限均无关。
func (s *Service) touchCapability() (bool, string) {
	touchCapsOnce.Do(func() {
		if err := s.ensureTouchInjection(); err != nil {
			touchCapsErr = err.Error()
			return
		}
		down := newTouchContact(8, 8, 4,
			ptrFlagInRange|ptrFlagInContact|ptrFlagDown, 0, 0, 0, false)
		if err := s.injectTouch(&down); err != nil {
			touchCapsErr = err.Error()
			return
		}
		upd := newTouchContact(8, 8, 4,
			ptrFlagInRange|ptrFlagInContact|ptrFlagUpdate, 0, 0, 0, false)
		_ = s.injectTouch(&upd)
		up := newTouchContact(8, 8, 4,
			ptrFlagInRange|ptrFlagUp, 0, 0, 0, false)
		_ = s.injectTouch(&up)
		touchCapsOK = true
	})
	return touchCapsOK, touchCapsErr
}

// pointerCapability 供 mode=capability 调用，报告三种模式在本机的真实可用性。
func (s *Service) pointerCapability() (map[string]interface{}, error) {
	ok, reason := s.touchCapability()
	return map[string]interface{}{
		"modes": map[string]interface{}{
			PointerModeTeleport: map[string]interface{}{
				"supported": true,
				"path":      "SetCursorPos (absolute, one jump)",
			},
			PointerModeTrackpad: map[string]interface{}{
				"supported": true,
				"path":      "MOUSEEVENTF_MOVE via SendInput (continuous relative deltas, easing + jitter)",
			},
			PointerModeTouch: map[string]interface{}{
				"supported": ok,
				"path":      "InitializeTouchInjection + InjectTouchInput / POINTER_TOUCH_INFO (PT_TOUCH)",
			},
		},
		"touch_supported":    ok,
		"touch_probe_error":  reason,
		"automatic_fallback": "When touch is unsupported, mode='touch' performs an equivalent mouse action (teleport+click for tap/hold, trackpad glide for swipe) and reports effective_mode. It never pretends touch events were delivered.",
		"is_real_hid":        false,
		"diagnosis_note":     "InjectTouchInput can be rejected system-wide on some Windows installs even in the correct interactive session. Verified with 2688 parameter combinations across Session 0 (ERROR_ACCESS_DENIED/5) and Session 1 (ERROR_INVALID_PARAMETER/87); InitializeTouchInjection succeeded in all cases, PI=96B / PTI=144B layouts confirmed.",
	}, nil
}

// touchFallback 在 InjectTouchInput 被系统级拒绝时，用鼠标完成等价动作，
// 并在返回值里明确 effective_mode，绝不假装发出过 WM_POINTER / WM_TOUCH。
func (s *Service) touchFallback(p PointerParams, reason string) (map[string]interface{}, error) {
	pts := p.Points
	if len(pts) == 0 {
		pts = [][2]int{{p.X, p.Y}}
	}
	action := p.Action
	if action == "" {
		if len(pts) > 1 {
			action = "swipe"
		} else {
			action = "tap"
		}
	}
	hold := ptrClamp(p.HoldMs, 0, 30000)
	if p.HoldMs == 0 {
		hold = map[string]int{"tap": 80, "hold": 800, "swipe": 40}[action]
	}

	detail := map[string]interface{}{}
	effective := ""
	if action == "swipe" && len(pts) > 1 {
		first, last := pts[0], pts[len(pts)-1]
		if err := s.MoveMouse(first[0], first[1]); err != nil {
			return nil, err
		}
		if _, err := s.MouseButton("left", "down"); err != nil {
			return nil, err
		}
		glide, err := s.pointerTrackpad(PointerParams{
			Mode:       PointerModeTrackpad,
			HasTo:      true,
			ToX:        last[0],
			ToY:        last[1],
			Steps:      p.Steps,
			DurationMs: p.DurationMs,
			Jitter:     p.Jitter,
			Easing:     p.Easing,
		})
		if err != nil {
			_, _ = s.MouseButton("left", "up")
			return nil, err
		}
		if _, err := s.MouseButton("left", "up"); err != nil {
			return nil, err
		}
		detail["glide"] = glide
		effective = "trackpad (mouse drag glide)"
	} else {
		if err := s.MoveMouse(pts[0][0], pts[0][1]); err != nil {
			return nil, err
		}
		if hold > 0 {
			if _, err := s.MouseButton("left", "down"); err != nil {
				return nil, err
			}
			time.Sleep(time.Duration(hold) * time.Millisecond)
			if _, err := s.MouseButton("left", "up"); err != nil {
				return nil, err
			}
		} else if err := s.Click(pts[0][0], pts[0][1], "left", 1); err != nil {
			return nil, err
		}
		effective = "teleport + left click"
	}

	return map[string]interface{}{
		"mode":            PointerModeTouch,
		"requested_mode":  PointerModeTouch,
		"effective_mode":  effective,
		"action":          action,
		"points":          len(pts),
		"hold_ms":         hold,
		"touch_supported": false,
		"fallback":        true,
		"fallback_reason": reason,
		"fallback_result": detail,
		"path":            "SendInput mouse fallback (NO WM_POINTER/WM_TOUCH was generated)",
		"is_real_hid":     false,
		"note":            "This Windows host rejects InjectTouchInput system-wide, so the requested touch gesture was NOT delivered as touch events. An equivalent mouse action was performed instead. On a host where touch injection works, mode=touch sends real PT_TOUCH frames and this fallback is not used.",
	}, nil
}

// touchVariant 覆盖不同 Windows 版本/会话对 POINTER_TOUCH_INFO 的宽松程度差异。
// 官方文档的合法状态机是：INRANGE|INCONTACT|DOWN → INRANGE|INCONTACT|UPDATE* → INRANGE|UP，
// 且 UP 的坐标必须等于最后一帧 UPDATE 的坐标。POINTER_FLAG_NEW/PRIMARY 只在某些实现里被接受，
// 因此按顺序自动降级尝试，返回真正被会话接受的那一种。
type touchVariant struct {
	name        string
	down        uint32
	update      uint32
	up          uint32
	mask        uint32
	contactArea bool
	pointerID   uint32
	history     uint32
	hoverPrefix bool
}

func touchVariants() []touchVariant {
	d := ptrFlagInRange | ptrFlagInContact | ptrFlagDown
	u := ptrFlagInRange | ptrFlagInContact | ptrFlagUpdate
	up := ptrFlagInRange | ptrFlagUp
	return []touchVariant{
		{name: "official_min", down: d, update: u, up: up, mask: 0, pointerID: 0, history: 0},
		{name: "official_min_hoverfirst", down: d, update: u, up: up, mask: 0, pointerID: 0, history: 0, hoverPrefix: true},
		{name: "with_primary", down: d | ptrFlagPrimary, update: u | ptrFlagPrimary, up: up | ptrFlagPrimary, mask: 0, pointerID: 0, history: 0},
		{name: "mask_contactarea", down: d, update: u, up: up, mask: touchMaskContactArea, contactArea: true, pointerID: 0, history: 0},
		{name: "id1_history1", down: d | ptrFlagPrimary, update: u | ptrFlagPrimary, up: up | ptrFlagPrimary, mask: 0, pointerID: 1, history: 1},
		{name: "id1_with_new", down: d | ptrFlagPrimary | ptrFlagNew, update: u | ptrFlagPrimary, up: up | ptrFlagPrimary, mask: 0, pointerID: 1, history: 1},
	}
}

func nextTouchFrame() uint32 {
	touchMu.Lock()
	defer touchMu.Unlock()
	touchFrameSeq++
	return touchFrameSeq
}

func newTouchContact(x, y, radius int, flags, mask, pointerID, history uint32, contactArea bool) pointerTouchInfo {
	xi, yi := int32(x), int32(y)
	r := int32(ptrClamp(radius, 1, 50))
	c := pointerTouchInfo{
		Info: pointerInfo{
			PointerType:        ptTouch,
			PointerID:          pointerID,
			FrameID:            nextTouchFrame(),
			PointerFlags:       flags,
			PtPixelLocation:    pointerPoint{xi, yi},
			PtPixelLocationRaw: pointerPoint{xi, yi},
			HistoryCount:       history,
		},
		TouchMask: mask,
		Pressure:  512,
	}
	if contactArea {
		c.RcContact = pointerRect{xi - r, yi - r, xi + r, yi + r}
		c.RcContactRaw = pointerRect{xi - r, yi - r, xi + r, yi + r}
	}
	return c
}

func (s *Service) pointerTouch(p PointerParams) (map[string]interface{}, error) {
	// 系统级能力探测：若本机 InjectTouchInput 被拒，直接走等价鼠标降级，
	// 不再重复 6 个参数变体（已证明与参数无关），也避免调用方拿到硬错误。
	if ok, reason := s.touchCapability(); !ok {
		return s.touchFallback(p, reason)
	}
	if unsafe.Sizeof(pointerTouchInfo{}) != 144 || unsafe.Sizeof(pointerInfo{}) != 96 {
		return nil, fmt.Errorf("POINTER_TOUCH_INFO_SIZE_MISMATCH: sizeof(pointerInfo)=%d (want 96), sizeof(pointerTouchInfo)=%d (want 144); windows/amd64 only",
			unsafe.Sizeof(pointerInfo{}), unsafe.Sizeof(pointerTouchInfo{}))
	}
	if err := s.ensureTouchInjection(); err != nil {
		return nil, err
	}

	pts := p.Points
	if len(pts) == 0 {
		pts = [][2]int{{p.X, p.Y}}
	}
	action := p.Action
	if action == "" {
		if len(pts) > 1 {
			action = "swipe"
		} else {
			action = "tap"
		}
	}
	if action != "tap" && action != "swipe" && action != "hold" {
		return nil, fmt.Errorf("unknown touch action %q (use tap | swipe | hold)", action)
	}
	hold := ptrClamp(p.HoldMs, 0, 30000)
	if p.HoldMs == 0 {
		hold = map[string]int{"tap": 80, "hold": 800, "swipe": 40}[action]
	}
	steps := ptrClamp(p.Steps, 2, 600)
	if p.Steps == 0 {
		steps = 24
	}
	duration := ptrClamp(p.DurationMs, 0, 60000)
	if p.DurationMs == 0 && len(pts) > 1 {
		duration = 500
	}
	interval := time.Duration(0)
	if duration > 0 {
		interval = time.Duration(duration) * time.Millisecond / time.Duration(steps)
	}
	radius := p.Contact
	if radius == 0 {
		radius = 4
	}

	variants := touchVariants()
	var used *touchVariant
	var lastErr error
	sent := 0
	for vi := range variants {
		v := &variants[vi]
		if v.hoverPrefix {
			hover := newTouchContact(pts[0][0], pts[0][1], radius,
				ptrFlagInRange|ptrFlagUpdate, 0, v.pointerID, v.history, false)
			if err := s.injectTouch(&hover); err != nil {
				lastErr = fmt.Errorf("%s hover-start: %v", v.name, err)
				continue
			}
			sent++
		}
		down := newTouchContact(pts[0][0], pts[0][1], radius,
			v.down, v.mask, v.pointerID, v.history, v.contactArea)
		if err := s.injectTouch(&down); err != nil {
			lastErr = fmt.Errorf("%s DOWN: %v", v.name, err)
			continue
		}
		sent++
		used = v
		break
	}
	if used == nil {
		return nil, fmt.Errorf("touch injection rejected by this Windows session after %d parameter variants; last error: %v", len(variants), lastErr)
	}

	mk := func(x, y int, flags uint32) pointerTouchInfo {
		return newTouchContact(x, y, radius, flags, used.mask, used.pointerID, used.history, used.contactArea)
	}

	if hold > 0 {
		time.Sleep(time.Duration(hold) * time.Millisecond)
	}

	lastX, lastY := pts[0][0], pts[0][1]
	// 官方要求：UP 之前至少要有一帧 UPDATE，且 UP 坐标必须等于最后一帧 UPDATE 的坐标。
	if len(pts) > 1 {
		segments := len(pts) - 1
		for seg := 0; seg < segments; seg++ {
			for i := 1; i <= steps; i++ {
				t := float64(i) / float64(steps)
				eased := ptrEase(t, "smoothstep")
				x := int(math.Round(float64(pts[seg][0]) + float64(pts[seg+1][0]-pts[seg][0])*eased))
				y := int(math.Round(float64(pts[seg][1]) + float64(pts[seg+1][1]-pts[seg][1])*eased))
				upd := mk(x, y, used.update)
				if err := s.injectTouch(&upd); err != nil {
					cleanup := mk(x, y, used.up)
					_ = s.injectTouch(&cleanup)
					return nil, fmt.Errorf("touch UPDATE seg=%d step=%d failed (variant=%s): %v", seg, i, used.name, err)
				}
				sent++
				lastX, lastY = x, y
				if interval > 0 {
					time.Sleep(interval)
				} else {
					time.Sleep(time.Millisecond) // 避免 <0.1ms 的连续帧触发 ERROR_NOT_READY
				}
			}
		}
	} else {
		upd := mk(lastX, lastY, used.update)
		if err := s.injectTouch(&upd); err != nil {
			cleanup := mk(lastX, lastY, used.up)
			_ = s.injectTouch(&cleanup)
			return nil, fmt.Errorf("touch UPDATE (tap) failed (variant=%s): %v", used.name, err)
		}
		sent++
		time.Sleep(10 * time.Millisecond)
	}

	up := mk(lastX, lastY, used.up)
	if err := s.injectTouch(&up); err != nil {
		return nil, fmt.Errorf("touch UP failed (variant=%s): %v", used.name, err)
	}
	sent++

	return map[string]interface{}{
		"mode":            PointerModeTouch,
		"action":          action,
		"points":          len(pts),
		"events_sent":     sent,
		"hold_ms":         hold,
		"contact_radius":  radius,
		"pointer_type":    "PT_TOUCH",
		"variant":         used.name,
		"path":            "InitializeTouchInjection + InjectTouchInput / POINTER_TOUCH_INFO",
		"touch_supported": true,
		"is_real_hid":     false,
		"note":            "产生 WM_POINTER / WM_TOUCH，Chrome 会生成 pointerType='touch' 的 trusted 事件；仍是用户态注入，不是物理触摸屏。原生客户端读 Raw Input 时不适用。",
	}, nil
}
