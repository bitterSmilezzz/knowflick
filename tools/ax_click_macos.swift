import ApplicationServices
import AppKit

// 界面按钮点击取证（E3「安装版测验链路」那一层）。
//
// 用法：tools/ax_click_macos.swift <pid:NNN|bundleId> <标题或描述子串> [--role AXButton]
//   --role 可选，限定只按某种角色（默认不限定，但只按**可点击**的角色）。
//
// 为什么需要它：tools/ax_press_macos.swift 只能按**菜单栏**里的项，
// 而「知识测验」的揭示答案 / 四档评分都在窗口内容区。没有这一支，
// 「安装版里点得到、点评分、重启后记录还在」就只能等真人。
//
// **不做物理鼠标**：AXPress 不需要窗口在前台，也不受「鼠标事件只发给前台应用」那条坑影响
// （仓库在 cliclick 上踩过）。这里只做 AXPress，不做坐标点击。
//
// 退出码（沿用 ax_press 约定，让调用方能区分「产品没有这个入口」与「工具/权限问题」）：
//   0 = 按下成功
//   1 = 进程不在运行 / 读不到应用
//   2 = 用法错误
//   3 = 界面里没有匹配的元素（**产品缺陷，不能记 SKIP**）
//   4 = AXPress 被拒绝（该元素不可按，或它不是可点击角色）
//   5 = 匹配到多个（拒绝猜，打印候选让人/调用方收窄）

func copy(_ el: AXUIElement, _ attr: String) -> CFTypeRef? {
    var v: CFTypeRef?
    if AXUIElementCopyAttributeValue(el, attr as CFString, &v) == .apiDisabled { return nil }
    return v
}
func str(_ el: AXUIElement, _ attr: String) -> String {
    (copy(el, attr) as? String) ?? ""
}
func title(_ el: AXUIElement) -> String { str(el, kAXTitleAttribute as String) }
func desc(_ el: AXUIElement) -> String { str(el, kAXDescriptionAttribute as String) }
// **AXValue 必须一起看**（2026-12-11 实测，这是前面「找不到按钮」的真正根因）：
// 本应用内容区的 AXButton/AXGroup 很多**没有 title、没有 description**，
// 文案挂在 AXValue 上。只查 title+desc 时「全部知识」这类按钮永远匹配不到，
// 而 labels 命令能列出来——因为它第三个回退就是 AXValue。
func value(_ el: AXUIElement) -> String { str(el, kAXValueAttribute as String) }
func role(_ el: AXUIElement) -> String { str(el, kAXRoleAttribute as String) }
func arrayAttr(_ el: AXUIElement, _ attr: String) -> [AXUIElement] {
    guard let raw = copy(el, attr), CFGetTypeID(raw) == CFArrayGetTypeID() else { return [] }
    let arr = unsafeBitCast(raw, to: CFArray.self)
    var out: [AXUIElement] = []
    for i in 0..<CFArrayGetCount(arr) {
        guard let p = CFArrayGetValueAtIndex(arr, i) else { continue }
        let o = unsafeBitCast(p, to: AnyObject.self)
        guard CFGetTypeID(o) == AXUIElementGetTypeID() else { continue }
        out.append(unsafeBitCast(o, to: AXUIElement.self))
    }
    return out
}
func children(_ el: AXUIElement) -> [AXUIElement] {
    guard let raw = copy(el, kAXChildrenAttribute as String),
          CFGetTypeID(raw) == CFArrayGetTypeID() else { return [] }
    let arr = unsafeBitCast(raw, to: CFArray.self)
    var out: [AXUIElement] = []
    for i in 0..<CFArrayGetCount(arr) {
        guard let p = CFArrayGetValueAtIndex(arr, i) else { continue }
        let obj = unsafeBitCast(p, to: AnyObject.self)
        guard CFGetTypeID(obj) == AXUIElementGetTypeID() else { continue }
        out.append(unsafeBitCast(obj, to: AXUIElement.self))
    }
    return out
}

let args = Array(CommandLine.arguments.dropFirst())
guard args.count >= 2 else {
    FileHandle.standardError.write(Data("用法：ax_click_macos.swift <pid:NNN|bundleId> <子串> [--role ROLE]\n".utf8))
    exit(2)
}
let target = args[0]
let needle = args[1]
var roleFilter: String? = nil
if let i = args.firstIndex(of: "--role"), i + 1 < args.count { roleFilter = args[i + 1] }

// 只按这些角色；范围外的即使标题匹配也不按（例如 AXStaticText 上没有 press 动作）。
let pressableRoles: Set<String> = ["AXButton", "AXLink", "AXMenuItem", "AXRadioButton",
                                   "AXCheckBox", "AXDisclosureTriangle", "AXTabGroup", "AXSegmentedControl"]

var pid: pid_t = 0
if target.hasPrefix("pid:") {
    guard let p = pid_t(target.dropFirst(4)), p > 0 else { exit(2) }
    pid = p
} else {
    guard let running = NSRunningApplication.runningApplications(withBundleIdentifier: target).first else {
        FileHandle.standardError.write(Data("进程不在运行".utf8)); exit(1)
    }
    pid = running.processIdentifier
}
let app = AXUIElementCreateApplication(pid)

// **遍历必须照 tools/ax_probe_macos.swift 的 labels 一段**（2026-12-11 实测两处坑）：
// ① 本应用的应用元素 AXChildren 只有菜单栏，窗口要另外从 AXWindows 取；
//    但 ② AXWindows 那一项在这个应用里**就是应用自身**（CFEqual(app,win) 为真），
//    所以「只从 AXWindows 出发」等于「只从 app 出发」，仍然看不到内容区——
//    实测那样只访问到 9 个节点就停了。labels 的做法是**先递归 app、再递归 AXWindows**，
//    并按元素身份去重（ElementSet），两处坑一起绕开。
// 菜单子树跳过：内容区点击不该命中菜单项（菜单项另有 ax_press_macos.swift）。
let skippedRoles: Set<String> = ["AXMenuBar", "AXMenuBarItem", "AXMenu", "AXMenuItem"]
// **要等界面内容就绪再找**（2026-12-11 实测，这是最后一个坑）：
// 刚起时内容区还没渲染，同一命令行访问到 146 个节点、matches=0；
// 稍后重试则访问 196 个节点并命中。这不是「产品没有入口」，
// 所以找不到时**重试**到上限而不是立刻 exit 3——立刻退出会把加载时序写成产品缺陷。
func attempt() -> (matches: [(AXUIElement, String)], visited: Int) {
var matches: [(AXUIElement, String)] = []
var visited = 0
var seen = Set<CFHashCode>()
func key(_ el: AXUIElement) -> CFHashCode { CFHash(el) }
func walk(_ root: AXUIElement, _ depth: Int) {
    if visited >= 4000 || depth > 20 { return }
    if !seen.insert(key(root)).inserted { return }
    visited += 1
    let r = role(root)
    if !skippedRoles.contains(r) {
        let t = title(root), d = desc(root), v = value(root)
        if t.contains(needle) || d.contains(needle) || v.contains(needle) {
            let allowed = roleFilter == nil ? pressableRoles.contains(r) : (r == roleFilter!)
            if allowed { matches.append((root, "\(r) title=\(t) desc=\(d) value=\(v)")) }
        }
    }
    // **只在「匹配」时避开菜单子树，遍历时不要提前 return**（2026-12-11 实测）：
    // 早先写成 `if skippedRoles.contains(r) { return }` 时，本工具只访问到 9 个节点、
    // 内容区一个都到不了——而同一支探针的 labels 能看到 25 条文案、diag 能看到 198 个节点。
    // 菜单项在匹配阶段已经被 skippedRoles 过滤掉，遍历没必要也不该在此剪枝。
    for c in children(root) { walk(c, depth + 1) }
}
walk(app, 0)
for win in arrayAttr(app, kAXWindowsAttribute as String) { walk(win, 1) }
return (matches, visited)
}

var result = attempt()
var tries = 1
// 界面加载慢时重试；3 次 × 1.2 秒足够跨过本机实测的空窗（约 2–4 秒）。
while result.matches.isEmpty && tries < 3 && result.visited < 4000 {
    Thread.sleep(forTimeInterval: 1.2)
    result = attempt()
    tries += 1
}
let matches = result.matches
let visited = result.visited
_ = tries
if visited >= 4000 {
    FileHandle.standardError.write(Data("遍历撞上限，观测不完整——不据此下结论".utf8)); exit(4)
}
// 诊断信息：访问节点数与匹配数。找不到东西时先看这个数，
// 别把「工具没走到」写成「产品没有这个入口」。
FileHandle.standardError.write(Data("visited=\(visited) matches=\(matches.count)\n".utf8))
if matches.isEmpty {
    FileHandle.standardError.write(Data("界面里没有可点击且含「\(needle)」的元素".utf8)); exit(3)
}
if matches.count > 1 {
    FileHandle.standardError.write(Data("匹配到 \(matches.count) 个，拒绝猜：\n".utf8))
    for (_, s) in matches.prefix(8) { FileHandle.standardError.write(Data("  \(s)\n".utf8)) }
    exit(5)
}
let (el, label) = matches[0]
let status = AXUIElementPerformAction(el, kAXPressAction as CFString)
if status != .success {
    FileHandle.standardError.write(Data("AXPress 被拒绝：\(status.rawValue)（\(label)）".utf8)); exit(4)
}
print("click=ok \(label)")
