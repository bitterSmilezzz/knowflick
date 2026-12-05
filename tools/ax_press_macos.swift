import ApplicationServices
import AppKit

// 菜单项点击取证：AXPress 不需要窗口在前台，也不会被「鼠标事件只发给前台应用」那条坑影响。
// 用法：tools/ax_press_macos.swift <bundleId> <菜单项标题子串>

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
guard let running = NSRunningApplication.runningApplications(withBundleIdentifier: bundle).first else { FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1) }
let app = AXUIElementCreateApplication(running.processIdentifier)
guard let bar = (copy(app, kAXMenuBarAttribute as String) as? [AXUIElement])?.first else { FileHandle.standardError.write(Data("读不到菜单栏（辅助功能权限？）\n".utf8)); exit(1) }

var found: AXUIElement?
func walk(_ el: AXUIElement, _ depth: Int) {
    if found != nil || depth > 6 { return }
    let role = (copy(el, kAXRoleAttribute as String) as? String) ?? ""
    if role == kAXMenuItemRole as String, title(el).contains(needle) { found = el; return }
    for c in children(el) { walk(c, depth + 1) }
}
walk(bar, 0)
guard let item = found else { FileHandle.standardError.write(Data("菜单里找不到含「\(needle)」的项\n".utf8)); exit(2) }
let status = AXUIElementPerformAction(item, kAXPressAction as CFString)
print("press=\(status == .success ? "ok" : "fail(\(status.rawValue))")  item=\(title(item))")