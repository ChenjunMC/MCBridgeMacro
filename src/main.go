package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

type UI struct {
	mw       *walk.MainWindow
	verCB    *walk.ComboBox
	presetCB *walk.ComboBox
	startCB  *walk.ComboBox
	stopCB   *walk.ComboBox
	loopsLE  *walk.LineEdit
	countsLE *walk.LineEdit
	stepsTE  *walk.TextEdit
	logTE    *walk.TextEdit
	statusLB *walk.Label
}

type Profile struct {
	CountsPer180 float64           `json:"counts_per_180"`
	Loops        int               `json:"loops"`
	StartKey     string            `json:"start_key"`
	StopKey      string            `json:"stop_key"`
	Preset       string            `json:"preset"`
	Custom       map[string]string `json:"custom_presets,omitempty"`
}

var (
	versions     = []string{"1.8.9", "1.12.2", "1.16.5", "1.20.1", "1.21.x", "通用"}
	profiles     = map[string]*Profile{}
	curVer       = versions[0]
	loading      bool
	lastPreset   = 0
	pendingStart int32
	startSeq     int32
	startVKAtom  int32
	stopVKAtom   int32
	hotkeyCh     = make(chan int, 8)
	logMu        sync.Mutex
	logBuf       strings.Builder
	ui           = &UI{}
	engine       = &Engine{}
)

func exeDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	wd, _ := os.Getwd()
	return wd
}

func profileFile(v string) string {
	return filepath.Join(exeDir(), "profiles", v+".json")
}

func defaultProfile() *Profile {
	return &Profile{
		CountsPer180: 1200,
		Loops:        1,
		StartKey:     "F6",
		StopKey:      "F7",
		Preset:       defaultPresets[0].Name,
		Custom:       map[string]string{},
	}
}

func initProfiles() {
	_ = os.MkdirAll(filepath.Join(exeDir(), "profiles"), 0o755)
	for _, v := range versions {
		p := defaultProfile()
		if data, err := os.ReadFile(profileFile(v)); err == nil {
			if err := json.Unmarshal(data, p); err != nil {
				p = defaultProfile()
			}
		}
		if p.Custom == nil {
			p.Custom = map[string]string{}
		}
		if p.CountsPer180 <= 0 {
			p.CountsPer180 = 1200
		}
		if p.Loops < 0 {
			p.Loops = 0
		}
		if _, ok := hotkeyVK[p.StartKey]; !ok {
			p.StartKey = "F6"
		}
		if _, ok := hotkeyVK[p.StopKey]; !ok {
			p.StopKey = "F7"
		}
		profiles[v] = p
	}
}

func writeProfile(v string) {
	p := profiles[v]
	if p == nil {
		return
	}
	_ = os.MkdirAll(filepath.Join(exeDir(), "profiles"), 0o755)
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(profileFile(v), data, 0o644); err != nil {
		appendLog("保存配置失败：" + err.Error())
	}
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

func presetNames() []string {
	names := make([]string, len(defaultPresets))
	for i, p := range defaultPresets {
		names[i] = p.Name
	}
	return names
}

func presetText(v, name string) string {
	if p := profiles[v]; p != nil {
		if t, ok := p.Custom[name]; ok && strings.TrimSpace(t) != "" {
			return t
		}
	}
	for _, pr := range defaultPresets {
		if pr.Name == name {
			return pr.Text
		}
	}
	return defaultPresets[0].Text
}

func parseFloatOr(s string, def float64) float64 {
	if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 {
		return v
	}
	return def
}

func parseIntOr(s string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && v >= 0 {
		return v
	}
	return def
}

func applyProfileToUI(v string) {
	loading = true
	defer func() { loading = false }()

	p := profiles[v]
	curVer = v
	idx := indexOf(versions, v)
	if idx < 0 {
		idx = 0
	}
	_ = ui.verCB.SetCurrentIndex(idx)

	si := indexOf(hotkeyNames, p.StartKey)
	if si < 0 {
		si = 0
	}
	_ = ui.startCB.SetCurrentIndex(si)

	ti := indexOf(hotkeyNames, p.StopKey)
	if ti < 0 {
		ti = 0
	}
	_ = ui.stopCB.SetCurrentIndex(ti)

	_ = ui.countsLE.SetText(strconv.FormatFloat(p.CountsPer180, 'f', 0, 64))
	_ = ui.loopsLE.SetText(strconv.Itoa(p.Loops))

	pi := 0
	for i, pr := range defaultPresets {
		if pr.Name == p.Preset {
			pi = i
			break
		}
	}
	_ = ui.presetCB.SetCurrentIndex(pi)
	_ = ui.stepsTE.SetText(presetText(v, defaultPresets[pi].Name))
	lastPreset = pi
	updateHotkeyAtoms()
}

func updateHotkeyAtoms() {
	p := profiles[curVer]
	sv, ok := hotkeyVK[p.StartKey]
	if !ok {
		sv = 0x75
	}
	tv, ok := hotkeyVK[p.StopKey]
	if !ok {
		tv = 0x76
	}
	atomic.StoreInt32(&startVKAtom, int32(sv))
	atomic.StoreInt32(&stopVKAtom, int32(tv))
}

func saveCurrentToProfile() {
	p := profiles[curVer]
	if p == nil || ui.presetCB == nil || ui.stepsTE == nil {
		return
	}
	idx := ui.presetCB.CurrentIndex()
	if idx < 0 || idx >= len(defaultPresets) {
		return
	}
	name := defaultPresets[idx].Name
	p.Custom[name] = strings.TrimRight(ui.stepsTE.Text(), "\r\n") + "\n"
	p.Preset = name
	p.CountsPer180 = parseFloatOr(ui.countsLE.Text(), 1200)
	p.Loops = parseIntOr(ui.loopsLE.Text(), 1)
	if i := ui.startCB.CurrentIndex(); i >= 0 && i < len(hotkeyNames) {
		p.StartKey = hotkeyNames[i]
	}
	if i := ui.stopCB.CurrentIndex(); i >= 0 && i < len(hotkeyNames) {
		p.StopKey = hotkeyNames[i]
	}
}

func onVersionChanged() {
	if loading || ui.verCB == nil {
		return
	}
	idx := ui.verCB.CurrentIndex()
	if idx < 0 || idx >= len(versions) {
		return
	}
	newV := versions[idx]
	if newV == curVer {
		return
	}
	saveCurrentToProfile()
	writeProfile(curVer)
	applyProfileToUI(newV)
	writeProfile(newV)
	appendLog("已切换版本配置：" + newV + "（保存于 profiles/" + newV + ".json）")
}

func onPresetChanged() {
	if loading || ui.presetCB == nil {
		return
	}
	idx := ui.presetCB.CurrentIndex()
	if idx < 0 || idx >= len(defaultPresets) {
		return
	}
	if idx != lastPreset {
		// 先把上一个方案编辑框里的内容存起来，避免切换后丢失修改
		if txt := strings.TrimSpace(ui.stepsTE.Text()); txt != "" && lastPreset >= 0 && lastPreset < len(defaultPresets) {
			profiles[curVer].Custom[defaultPresets[lastPreset].Name] = strings.TrimRight(ui.stepsTE.Text(), "\r\n") + "\n"
		}
		lastPreset = idx
	}
	name := defaultPresets[idx].Name
	profiles[curVer].Preset = name
	_ = ui.stepsTE.SetText(presetText(curVer, name))
	appendLog("已加载方案：" + name)
}

func onHotkeysChanged() {
	if loading || ui.startCB == nil {
		return
	}
	saveCurrentToProfile()
	writeProfile(curVer)
	updateHotkeyAtoms()
}

func onResetPreset() {
	if ui.presetCB == nil {
		return
	}
	idx := ui.presetCB.CurrentIndex()
	if idx < 0 || idx >= len(defaultPresets) {
		return
	}
	name := defaultPresets[idx].Name
	delete(profiles[curVer].Custom, name)
	_ = ui.stepsTE.SetText(defaultPresets[idx].Text)
	writeProfile(curVer)
	appendLog("已恢复默认步骤：" + name)
}

func doStart() {
	if engine.IsRunning() {
		appendLog("宏正在运行，请先停止（或按停止键）")
		return
	}
	// 清掉任何排队中的“按钮倒计时开始”
	atomic.StoreInt32(&pendingStart, 0)
	atomic.AddInt32(&startSeq, 1)
	steps, err := parseMacro(ui.stepsTE.Text())
	if err != nil {
		_ = walk.MsgBox(ui.mw, "宏格式错误", err.Error(), walk.MsgBoxIconWarning)
		return
	}
	counts := parseFloatOr(ui.countsLE.Text(), 1200)
	loops := parseIntOr(ui.loopsLE.Text(), 1)
	saveCurrentToProfile()
	writeProfile(curVer)
	if err := engine.Start(steps, loops, counts); err != nil {
		appendLog(err.Error())
		return
	}
	if loops == 0 {
		appendLog("开始执行（一直循环，按停止键结束）")
	} else {
		appendLog(fmt.Sprintf("开始执行（共 %d 次循环）", loops))
	}
}

// requestStartFromButton 点「开始」按钮时先倒计时 2 秒，留时间把焦点切回游戏窗口。
// 用热键启动时直接调用 doStart（此时游戏窗口本来就在前台）。
func requestStartFromButton() {
	if engine.IsRunning() {
		appendLog("宏正在运行，请先按停止键或点「停止」")
		return
	}
	if !atomic.CompareAndSwapInt32(&pendingStart, 0, 1) {
		return
	}
	seq := atomic.AddInt32(&startSeq, 1)
	appendLog("2 秒后开始执行，请立刻切回 Minecraft 窗口…")
	go func() {
		time.Sleep(2 * time.Second)
		if atomic.LoadInt32(&startSeq) != seq || !atomic.CompareAndSwapInt32(&pendingStart, 1, 0) {
			return
		}
		if ui.mw != nil {
			ui.mw.Synchronize(func() { doStart() })
		}
	}()
}

func doStop() {
	if !engine.IsRunning() {
		if atomic.CompareAndSwapInt32(&pendingStart, 1, 0) {
			atomic.AddInt32(&startSeq, 1)
			appendLog("已取消即将开始的宏")
			return
		}
		appendLog("当前没有在运行")
		return
	}
	engine.Stop()
}

func onEngineState(running bool) {
	if ui.mw == nil {
		return
	}
	ui.mw.Synchronize(func() {
		if ui.statusLB == nil {
			return
		}
		if running {
			_ = ui.statusLB.SetText("● 运行中")
		} else {
			_ = ui.statusLB.SetText("● 就绪")
		}
	})
}

func appendLog(msg string) {
	line := time.Now().Format("15:04:05") + "  " + msg
	logMu.Lock()
	logBuf.WriteString(line + "\n")
	buf := logBuf.String()
	logMu.Unlock()
	if ui.mw != nil {
		ui.mw.Synchronize(func() {
			if ui.logTE != nil {
				_ = ui.logTE.SetText(buf)
			}
		})
	}
}

func onTestTurn() {
	counts := parseFloatOr(ui.countsLE.Text(), 1200)
	dx := int32(math.Round(counts))
	appendLog(fmt.Sprintf("2 秒后发送 turn 180（%d 计数），请立刻切回 Minecraft 窗口…", dx))
	go func() {
		time.Sleep(2 * time.Second)
		if err := mouseMove(dx, 0); err != nil {
			appendLog(err.Error())
		}
	}()
}

func startHotkeyLoop() {
	go func() {
		wasS, wasT := false, false
		for {
			time.Sleep(8 * time.Millisecond)
			sv := uint16(atomic.LoadInt32(&startVKAtom))
			tv := uint16(atomic.LoadInt32(&stopVKAtom))
			s := sv != 0 && keyPressed(sv)
			t := tv != 0 && tv != sv && keyPressed(tv)
			if s && !wasS {
				select {
				case hotkeyCh <- 1:
				default:
				}
			}
			if t && !wasT {
				select {
				case hotkeyCh <- 2:
				default:
				}
			}
			wasS, wasT = s, t
		}
	}()
	go func() {
		for code := range hotkeyCh {
			c := code
			ui.mw.Synchronize(func() {
				if c == 1 {
					if atomic.LoadInt32(&startVKAtom) == atomic.LoadInt32(&stopVKAtom) {
						if engine.IsRunning() {
							doStop()
						} else {
							doStart()
						}
					} else {
						doStart()
					}
				} else {
					doStop()
				}
			})
		}
	}()
}

func main() {
	initProfiles()
	engine.OnState = onEngineState
	engine.Log = appendLog

	err := (MainWindow{
		AssignTo: &ui.mw,
		Title:    "MC 搭路宏 · 外部键鼠模拟（只读，不修改游戏）",
		MinSize:  Size{Width: 900, Height: 660},
		Size:     Size{Width: 920, Height: 700},
		Layout:   VBox{},
		Children: []Widget{
			Composite{
				Layout: HBox{},
				Children: []Widget{
					Label{Text: "游戏版本:"},
					ComboBox{AssignTo: &ui.verCB, Model: versions, MinSize: Size{Width: 110}, OnCurrentIndexChanged: onVersionChanged},
					HSpacer{},
					Label{Text: "启动键:"},
					ComboBox{AssignTo: &ui.startCB, Model: hotkeyNames, MinSize: Size{Width: 110}, OnCurrentIndexChanged: onHotkeysChanged},
					Label{Text: "停止键:"},
					ComboBox{AssignTo: &ui.stopCB, Model: hotkeyNames, MinSize: Size{Width: 110}, OnCurrentIndexChanged: onHotkeysChanged},
				},
			},
			Composite{
				Layout: HBox{},
				Children: []Widget{
					Label{Text: "搭路方案:"},
					ComboBox{AssignTo: &ui.presetCB, Model: presetNames(), MinSize: Size{Width: 200}, OnCurrentIndexChanged: onPresetChanged},
					Label{Text: "循环次数(0=一直):"},
					LineEdit{AssignTo: &ui.loopsLE, MinSize: Size{Width: 46}},
					Label{Text: "180°鼠标位移:"},
					LineEdit{AssignTo: &ui.countsLE, MinSize: Size{Width: 70}},
					PushButton{Text: "测试转180°", MinSize: Size{Width: 100}, OnClicked: onTestTurn},
				},
			},
			Label{Text: "宏步骤（每行一步：down W / up W / tap SPACE 40 / rclick / lclick / rhold / rup / turn 180 / move 0 -300 / wait 50 / # 注释）"},
			TextEdit{AssignTo: &ui.stepsTE, VScroll: true, MinSize: Size{Width: 860, Height: 250}},
			Composite{
				Layout: HBox{},
				Children: []Widget{
					PushButton{Text: "开始", MinSize: Size{Width: 90}, OnClicked: func() { requestStartFromButton() }},
					PushButton{Text: "停止", MinSize: Size{Width: 90}, OnClicked: func() { doStop() }},
					PushButton{Text: "保存配置", MinSize: Size{Width: 90}, OnClicked: func() {
						saveCurrentToProfile()
						writeProfile(curVer)
						appendLog("已保存到 profiles/" + curVer + ".json")
					}},
					PushButton{Text: "恢复方案默认", MinSize: Size{Width: 110}, OnClicked: onResetPreset},
					HSpacer{},
					Label{AssignTo: &ui.statusLB, Text: "● 就绪"},
				},
			},
			Label{Text: "日志"},
			TextEdit{AssignTo: &ui.logTE, ReadOnly: true, VScroll: true, MinSize: Size{Width: 860, Height: 100}},
		},
	}).Create()
	if err != nil {
		_ = walk.MsgBox(nil, "启动失败", err.Error(), walk.MsgBoxIconError)
		return
	}

	// 关闭窗口时松开所有按键，避免按键卡住
	ui.mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		atomic.StoreInt32(&pendingStart, 0)
		atomic.AddInt32(&startSeq, 1)
		if engine.IsRunning() {
			engine.Stop()
		}
	})

	applyProfileToUI(curVer)
	startHotkeyLoop()
	appendLog("已启动。选择版本与方案，校准「180°鼠标位移」后按热键或点「开始」。")
	ui.mw.Run()
}
