package main

type Preset struct {
	Name string
	Desc string
	Text string
}

// 所有预设都是「模板」：外部模拟没有游戏内坐标信息，
// 节奏需要按自己的灵敏度、延迟和版本在 GUI 里微调后保存。
// 注意：rclick / lclick / tap 默认按住 60ms，是为了跨过至少 1 tick(50ms)，
// 否则 1.8.9 / 1.12.2 按 tick 轮询鼠标按键时可能完全检测不到点击。
var defaultPresets = []Preset{
	{
		Name: "蹲搭（Shift 基本款）",
		Desc: "背对目的地站在边缘，按住 SHIFT+S 后退并连续右键",
		Text: `# 蹲搭（最基础，适合先校准节奏）
# 用法：背对目的地站在方块边缘，准星朝向脚下前方的方块
# 按住 SHIFT+S 后退，每 4 tick 点一次右键（rclick 默认按住 60ms）
down SHIFT
down S
rclick 60
wait 140
rclick 60
wait 140
rclick 60
wait 140
rclick 60
wait 140
`,
	},
	{
		Name: "忍者搭路 Ninja",
		Desc: "按住 S 倒退，循环松开/按住 SHIFT 的节奏",
		Text: `# 忍者搭路：按住 S 倒退，蹲 230ms → 起身 90ms 的节奏里右键
down S
rclick 60
down SHIFT
wait 230
up SHIFT
wait 90
rclick 60
wait 20
`,
	},
	{
		Name: "走搭 Breezily",
		Desc: "按住 S，A/D 交替 + 右键",
		Text: `# 走搭（Breezily 风格）：按住 S，A/D 交替按并配合右键
down S
down A
rclick 60
wait 50
up A
down D
rclick 60
wait 50
up D
down A
rclick 60
wait 50
up A
down D
rclick 60
wait 50
up D
`,
	},
	{
		Name: "神桥 God Bridge（简化）",
		Desc: "按住 S 连点右键，需配合准星角度",
		Text: `# 神桥（简化模板）：背对目的地，准星压到脚下约 45°，按住 S 快速连点右键
# rclick 60 每次按住 60ms，间隔 50ms，可按需调整 wait
down S
rclick 60
wait 50
rclick 60
wait 50
rclick 60
wait 50
rclick 60
wait 50
`,
	},
	{
		Name: "Telly 搭路",
		Desc: "起跳 → 空中转身 180° 放 3 块 → 转回",
		Text: `# Telly 搭路（模板）：朝目的地疾跑起跳 → 空中转身 180° 放 3 块 → 转回
# 视角请预先压到脚下约 45°~60°；每次循环 = 一跳，按自己的延迟微调 wait
# 疾跑键默认是左 Ctrl，改过键位的话自己改掉 down CTRL / up CTRL
down CTRL
down W
tap SPACE 60
wait 60
turn 180
up W
down S
rclick 60
wait 140
rclick 60
wait 140
rclick 60
turn -180
up S
up CTRL
wait 120
`,
	},
	{
		Name: "Speed Telly 急速 Telly",
		Desc: "起跳转身铺 3 格 + 头顶 1 格，再转回接着跳",
		Text: `# Speed Telly（模板）：起跳后转身，铺 3 格 + 头顶 1 格，再转回接着跳
# 视角先压到脚下约 45°~60°；第 4 块（头顶那块）可在前面加 move 0 -30 微调抬头
# 疾跑键默认是左 Ctrl，改过键位的话自己改掉 down CTRL / up CTRL
down CTRL
down W
tap SPACE 60
wait 50
turn 180
up W
down S
rclick 60
wait 140
rclick 60
wait 140
rclick 60
wait 140
rclick 60
turn -180
up S
up CTRL
wait 80
`,
	},
	{
		Name: "Andromeda（模板）",
		Desc: "脚下/头顶交替放块，速度最快但最需校准",
		Text: `# Andromeda 搭路（模板，需大改）：脚下和头顶交替放块，速度最快
# 用 move 控制俯仰（-y 抬头，+y 低头），数值按自己灵敏度换算
down CTRL
down W
rclick 60
wait 50
move 0 -300
rclick 60
wait 50
move 0 300
rclick 60
wait 50
`,
	},
	{
		Name: "自定义模板",
		Desc: "空白模板，按注释里的语法自己写",
		Text: `# 自定义宏：每行一个动作（# 开头是注释）
# 按键：down W / up W / tap SPACE 60（tap 默认按住 60ms）
# 鼠标：rclick 右键点一下（rclick 80 表示按住 80ms，默认 60ms）/ lclick 左键 / rhold 按住右键 / rup 松开右键
# 视角：turn 180 向右转 180°（负数向左，依赖「180°鼠标位移」校准）
#       move 100 -50 原始鼠标位移（-y 为抬头，依赖游戏内灵敏度）
# 时间：wait 50 等待 50 毫秒（1 tick = 50ms）
wait 100
rclick
wait 100
`,
	},
}
