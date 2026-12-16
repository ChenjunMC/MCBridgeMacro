package main

import "testing"

func TestDefaultPresetsParse(t *testing.T) {
	for _, p := range defaultPresets {
		steps, err := parseMacro(p.Text)
		if err != nil {
			t.Errorf("方案 %q 解析失败: %v", p.Name, err)
			continue
		}
		if len(steps) == 0 {
			t.Errorf("方案 %q 没有任何步骤", p.Name)
		}
	}
}

func TestClickHoldDefaults(t *testing.T) {
	steps, err := parseMacro("rclick\nrclick 80\nlclick\nlclick 25\ntap SPACE\ntap SPACE 100")
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 6 {
		t.Fatalf("步骤数 = %d, want 6", len(steps))
	}
	wantKind := []int{opRClick, opRClick, opLClick, opLClick, opTap, opTap}
	wantMs := []int{60, 80, 60, 25, 60, 100}
	for i, s := range steps {
		if s.kind != wantKind[i] || s.ms != wantMs[i] {
			t.Errorf("步骤 %d: kind=%d ms=%d, want kind=%d ms=%d", i, s.kind, s.ms, wantKind[i], wantMs[i])
		}
	}
}

func TestClickHoldInvalid(t *testing.T) {
	for _, text := range []string{"rclick -1", "rclick abc", "lclick 99999"} {
		if _, err := parseMacro(text); err == nil {
			t.Errorf("parseMacro(%q) 应该报错", text)
		}
	}
}

func TestTurnParse(t *testing.T) {
	steps, err := parseMacro("turn 180\nturn -90.5")
	if err != nil {
		t.Fatal(err)
	}
	if steps[0].x != 180 || steps[1].x != -90.5 {
		t.Errorf("turn 角度解析错误: %v %v", steps[0].x, steps[1].x)
	}
}
