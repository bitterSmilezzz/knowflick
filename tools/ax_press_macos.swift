import ApplicationServices
import AppKit

// 菜单项点击取证：AXPress 不需要窗口在前台，也不会被「鼠标事件只发给前台应用」那条坑影响。
// 用法：tools/ax_press_macos.swift <bundleId> <菜单项标题子串>
//
// 退出码必须能区分四种情况——早期统一 exit 1，调用方只能把**全部**原因记成
// 「AX 授权不足」然后 SKIP，于是一个工具自身缺陷（下面那个强转）会被写成环境限制：
//   0 = 按下成功
//   1 = 进程不在运行
//   2 = 应用没有菜单栏
//   3 = 菜单里没有这一项（**产品缺陷，不能记 SKIP**）
//   4 = AXPress 被拒绝

func copy(_ el: AXUIElement, _ attr: String) -> CFTypeRef? {
    var v: CFTypeRef?
    if AXUIElementCopyAttributeValue(el, attr as CFString, &v) == .apiDisabled { return nil }
    return v
}
func title(_ el: AXUIElement) -> String { (copy(el, kAXTitleAttribute as String) as? String) ?? "" }
func children(_ el: AXUIElement) -> [AXUIElement] { (copy(el, kAXChildrenAttribute as String) as? [AXUIElement]) ?? [] }

let args = Array(CommandLine.arguments.dropFirst())
guard args.count >= 2 else { exit(2) }
let bundle = args[0]
let needle = args[1]
guard let running = NSRunningApplication.runningApplications(withBundleIdentifier: bundle).first else {
    FileHandle.standardError.write(Data("进程不在运行".utf8)); exit(1)
}
let app = AXUIElementCreateApplication(running.processIdentifier)
// 坑（2026-12-10 实测）：kAXMenuBarAttribute 返回的是**单个** AXUIElement（typeID 77），不是数组。
// 老代码写 `as? [AXUIElement]`，强转永远失败 -> 永远 nil -> 永远打印「读不到菜单栏（辅助功能权限？）」
// 并 exit 1，调用方据此记 SKIP。实测同一进程 AXChildren 里有 AXMenuBar、7 个菜单栏项全部可读，
// 所以那不是权限问题，是这个强转。
guard let barRef = copy(app, kAXMenuBarAttribute as String), CFGetTypeID(barRef) == AXUIElementGetTypeID() else {
    FileHandle.standardError.write(Data("应用没有菜单栏".utf8)); exit(2)
}
let bar = unsafeBitCast(barRef, to: AXUIElement.self)

var found: AXUIElement?
func walk(_ el: AXUIElement, _ depth: Int) {
    if found != nil || depth > 8 { return }
    let role = (copy(el, kAXRoleAttribute as String) as? String) ?? ""
    if role == kAXMenuItemRole as String, title(el).contains(needle) { found = el; return }
    for c in children(el) { walk(c, depth + 1) }
}
walk(bar, 0)
guard let item = found else {
    FileHandle.standardError.write(Data("菜单里找不到含「\(needle)」的项".utf8)); exit(3)
}
let status = AXUIElementPerformAction(item, kAXPressAction as CFString)
if status != .success {
    FileHandle.standardError.write(Data("AXPress 被拒绝：\(status.rawValue)".utf8)); exit(4)
}
print("press=ok  item=\(title(item))")