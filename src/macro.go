package main

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	opDown = iota
	opUp
	opTap
	opRClick
	opRDown
	opRUp
	opLClick
	opTurn
	opMove
	opWait
)

const (
	// defaultTapMs 默认按键时长：需大于 1 tick(50ms)，保证 1.8.9 这类按 tick 轮询按键的游戏一定能读到
	defaultTapMs = 60
	// defaultClickMs 默认鼠标点击按住时长，原因同上（1.8.9 在 tick 里用 Mouse.isButtonDown 轮询）
	defaultClickMs = 60
)

type macroStep struct {
	kind int
	key  string
	scan uint16
	ext  bool
	vk   uint16
	ms   int
	x, y float64
	line int
}

func lookupKey(name string) (keyDef, string, error) {
	k := strings.ToUpper(strings.TrimSpace(name))
	kd, ok := keyTable[k]
	if !ok {
		return kd, "", fmt.Errorf("不认识的按键 %q（可用：W A S D SPACE SHIFT CTRL 1-9 E Q TAB ESC 等）", name)
	}
	return kd, k, nil
}

func parseMacro(text string) ([]macroStep, error) {
	var steps []macroStep
	for i, raw := range strings.Split(text, "\n") {
		lineNo := i + 1
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		op := strings.ToLower(f[0])
		rest := f[1:]

		intArg := func(def, min, max int) (int, error) {
			if len(rest) == 0 {
				return def, nil
			}
			n, err := strconv.Atoi(rest[0])
			if err != nil {
				return 0, fmt.Errorf("参数 %q 不是整数", rest[0])
			}
			if n < min || n > max {
				return 0, fmt.Errorf("参数 %d 超出范围 %d~%d", n, min, max)
			}
			return n, nil
		}

		switch op {
		case "down", "up":
			if len(rest) < 1 {
				return nil, fmt.Errorf("第 %d 行：%s 后面要跟按键名，例如 %s W", lineNo, op, op)
			}
			kd, name, err := lookupKey(rest[0])
			if err != nil {
				return nil, fmt.Errorf("第 %d 行：%v", lineNo, err)
			}
			kind := opDown
			if op == "up" {
				kind = opUp
			}
			steps = append(steps, macroStep{kind: kind, key: name, scan: kd.scan, ext: kd.ext, vk: kd.vk, line: lineNo})
		case "tap":
			if len(rest) < 1 {
				return nil, fmt.Errorf("第 %d 行：tap 后面要跟按键名，例如 tap SPACE 60", lineNo)
			}
			kd, name, err := lookupKey(rest[0])
			if err != nil {
				return nil, fmt.Errorf("第 %d 行：%v", lineNo, err)
			}
			ms := defaultTapMs
			if len(rest) >= 2 {
				n, err := strconv.Atoi(rest[1])
				if err != nil || n < 0 || n > 5000 {
					return nil, fmt.Errorf("第 %d 行：tap 的时长 %q 无效（0~5000 毫秒）", lineNo, rest[1])
				}
				ms = n
			}
			steps = append(steps, macroStep{kind: opTap, key: name, scan: kd.scan, ext: kd.ext, vk: kd.vk, ms: ms, line: lineNo})
		case "rclick", "rc", "lclick", "lc":
			hold := defaultClickMs
			if len(rest) >= 1 {
				n, err := strconv.Atoi(rest[0])
				if err != nil || n < 0 || n > 5000 {
					return nil, fmt.Errorf("第 %d 行：%s 的按住时长 %q 无效（0~5000 毫秒，默认 %d）", lineNo, op, rest[0], defaultClickMs)
				}
				hold = n
			}
			kind := opRClick
			if op == "lclick" || op == "lc" {
				kind = opLClick
			}
			steps = append(steps, macroStep{kind: kind, ms: hold, line: lineNo})
		case "rhold":
			steps = append(steps, macroStep{kind: opRDown, line: lineNo})
		case "rup":
			steps = append(steps, macroStep{kind: opRUp, line: lineNo})
		case "turn":
			if len(rest) < 1 {
				return nil, fmt.Errorf("第 %d 行：turn 后面要跟角度，例如 turn 180（正数向右转）", lineNo)
			}
			deg, err := strconv.ParseFloat(rest[0], 64)
			if err != nil || math.IsNaN(deg) || math.IsInf(deg, 0) || math.Abs(deg) > 3600 {
				return nil, fmt.Errorf("第 %d 行：turn 角度 %q 无效", lineNo, rest[0])
			}
			steps = append(steps, macroStep{kind: opTurn, x: deg, line: lineNo})
		case "move":
			if len(rest) < 2 {
				return nil, fmt.Errorf("第 %d 行：move 需要两个整数，例如 move 0 -300（-y 为上）", lineNo)
			}
			dx, err1 := strconv.Atoi(rest[0])
			dy, err2 := strconv.Atoi(rest[1])
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("第 %d 行：move 参数必须是整数", lineNo)
			}
			steps = append(steps, macroStep{kind: opMove, x: float64(dx), y: float64(dy), line: lineNo})
		case "wait", "sleep":
			ms, err := intArg(50, 0, 60000)
			if err != nil {
				return nil, fmt.Errorf("第 %d 行：wait %v", lineNo, err)
			}
			steps = append(steps, macroStep{kind: opWait, ms: ms, line: lineNo})
		default:
			return nil, fmt.Errorf("第 %d 行：未知指令 %q（可用：down up tap rclick rhold rup lclick turn move wait）", lineNo, f[0])
		}
	}
	if len(steps) == 0 {
		return nil, errors.New("宏步骤为空，请先选择一个方案或在编辑框里写步骤")
	}
	return steps, nil
}

var errStopped = errors.New("stopped")

// Engine 负责按顺序执行宏步骤，支持随时停止并自动松开所有按住的键
type Engine struct {
	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
	held    map[string]keyDef
	counts  float64

	Log     func(string)
	OnState func(bool)
}

func (e *Engine) IsRunning() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

func (e *Engine) Start(steps []macroStep, loops int, countsPer180 float64) error {
	if countsPer180 <= 0 {
		countsPer180 = 1200
	}
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		// 刚按过停止键时，给上一次执行一点收尾时间
		deadline := time.Now().Add(200 * time.Millisecond)
		for time.Now().Before(deadline) {
			time.Sleep(2 * time.Millisecond)
			if !e.IsRunning() {
				break
			}
		}
		e.mu.Lock()
		if e.running {
			e.mu.Unlock()
			return errors.New("宏正在运行，请先停止")
		}
	}
	e.running = true
	e.stopCh = make(chan struct{})
	e.counts = countsPer180
	e.held = make(map[string]keyDef)
	stopCh := e.stopCh
	e.mu.Unlock()

	if e.OnState != nil {
		e.OnState(true)
	}
	go e.run(steps, loops, stopCh)
	return nil
}

func (e *Engine) Stop() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	select {
	case <-e.stopCh:
	default:
		close(e.stopCh)
	}
	e.mu.Unlock()
	e.releaseAll()
}

func (e *Engine) releaseAll() {
	e.mu.Lock()
	held := e.held
	e.held = make(map[string]keyDef)
	e.mu.Unlock()
	for _, kd := range held {
		_ = keyEvent(kd.vk, kd.scan, kd.ext, true)
	}
	_ = mouseFlagEvent(mouseeventfRightUp)
	_ = mouseFlagEvent(mouseeventfLeftUp)
}

func (e *Engine) run(steps []macroStep, loops int, stopCh chan struct{}) {
	errText := ""
	for i := 0; loops <= 0 || i < loops; i++ {
		for _, s := range steps {
			select {
			case <-stopCh:
				goto done
			default:
			}
			if err := e.exec(s, stopCh); err != nil {
				if !errors.Is(err, errStopped) {
					errText = fmt.Sprintf("第 %d 行执行失败：%v", s.line, err)
				}
				goto done
			}
		}
	}
done:
	e.releaseAll()
	e.mu.Lock()
	e.running = false
	e.mu.Unlock()
	if e.OnState != nil {
		e.OnState(false)
	}
	if e.Log != nil {
		if errText != "" {
			e.Log(errText)
		} else {
			e.Log("宏已结束（完成或已停止）")
		}
	}
}

func (e *Engine) exec(s macroStep, stopCh chan struct{}) error {
	switch s.kind {
	case opDown:
		if err := keyEvent(s.vk, s.scan, s.ext, false); err != nil {
			return err
		}
		e.mu.Lock()
		e.held[s.key] = keyDef{s.scan, s.ext, s.vk}
		e.mu.Unlock()
	case opUp:
		if err := keyEvent(s.vk, s.scan, s.ext, true); err != nil {
			return err
		}
		e.mu.Lock()
		delete(e.held, s.key)
		e.mu.Unlock()
	case opTap:
		if err := keyEvent(s.vk, s.scan, s.ext, false); err != nil {
			return err
		}
		e.mu.Lock()
		e.held[s.key] = keyDef{s.scan, s.ext, s.vk}
		e.mu.Unlock()
		err := sleepMs(s.ms, stopCh)
		_ = keyEvent(s.vk, s.scan, s.ext, true)
		e.mu.Lock()
		delete(e.held, s.key)
		e.mu.Unlock()
		if err != nil {
			return err
		}
	case opRClick:
		if err := mouseFlagEvent(mouseeventfRightDown); err != nil {
			return err
		}
		err := sleepMs(s.ms, stopCh)
		_ = mouseFlagEvent(mouseeventfRightUp)
		return err
	case opLClick:
		if err := mouseFlagEvent(mouseeventfLeftDown); err != nil {
			return err
		}
		err := sleepMs(s.ms, stopCh)
		_ = mouseFlagEvent(mouseeventfLeftUp)
		return err
	case opRDown:
		return mouseFlagEvent(mouseeventfRightDown)
	case opRUp:
		return mouseFlagEvent(mouseeventfRightUp)
	case opTurn:
		e.mu.Lock()
		counts := e.counts
		e.mu.Unlock()
		dx := int32(math.Round(s.x * counts / 180.0))
		return mouseMove(dx, 0)
	case opMove:
		return mouseMove(int32(math.Round(s.x)), int32(math.Round(s.y)))
	case opWait:
		return sleepMs(s.ms, stopCh)
	}
	return nil
}

// sleepMs 高精度等待：最后 1.5ms 自旋，其余交给系统定时器
func sleepMs(ms int, stopCh <-chan struct{}) error {
	if ms <= 0 {
		return nil
	}
	deadline := time.Now().Add(time.Duration(ms) * time.Millisecond)
	for {
		rem := time.Until(deadline)
		if rem <= 0 {
			return nil
		}
		if rem > 1500*time.Microsecond {
			t := time.NewTimer(rem - time.Millisecond)
			select {
			case <-stopCh:
				t.Stop()
				return errStopped
			case <-t.C:
			}
		} else {
			select {
			case <-stopCh:
				return errStopped
			default:
				runtime.Gosched()
			}
		}
	}
}
