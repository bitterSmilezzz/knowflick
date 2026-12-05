import ApplicationServices
import AppKit

// 从真实运行的 App 里取证（E3 的一部分）。
//
// 只认三种证据：AX 树里的文本/计数、文件系统、数据库（AGENTS.md 的硬规定）。
// 截图只当辅助——视觉模型读截图会幻觉，本仓踩过。
//
// 用法：tools/ax_probe_macos.swift <bundleId> <命令> [参数]
//   frontmost            输出前台 App 的 bundle id（用于「跨应用唤起」前后对照）
//   windows              当前进程的窗口标题与坐标

enum AXError2: Error { case notTrusted }

func copyAttr(_ el: AXUIElement, _ attr: String) -> CFTypeRef? {
    var value: CFTypeRef?
    let status = AXUIElementCopyAttributeValue(el, attr as CFString, &value)
    if status == .apiDisabled { return nil }
    return value
}

func stringAttr(_ el: AXUIElement, _ attr: String) -> String? {
    if let v = copyAttr(el, attr) as? String { return v }
    return nil
}

func children(_ el: AXUIElement) -> [AXUIElement] {
    (copyAttr(el, kAXChildrenAttribute as String) as? [AXUIElement]) ?? []
}

func walk(_ el: AXUIElement, depth: Int, visit: (AXUIElement, Int) -> Bool) {
    if !visit(el, depth) { return }
    if depth > 12 { return }
    for child in children(el) { walk(child, depth: depth + 1, visit: visit) }
}

func role(_ el: AXUIElement) -> String { stringAttr(el, kAXRoleAttribute as String) ?? "?" }

func appElement(_ bundle: String) -> AXUIElement? {
    guard let running = NSRunningApplication.runningApplications(withBundleIdentifier: bundle).first else { return nil }
    return AXUIElementCreateApplication(running.processIdentifier)
}

let args = Array(CommandLine.arguments.dropFirst())
guard args.count >= 2 else { FileHandle.standardError.write(Data("用法：tools/ax_probe_macos.swift <bundleId> <命令>\n".utf8)); exit(2) }
let bundle = args[0]
let command = args[1]

switch command {
case "frontmost":
    let front = NSWorkspace.shared.frontmostApplication?.bundleIdentifier ?? "(none)"
    print(front)
    exit(0)

case "windows":
    guard let app = appElement(bundle) else { FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1) }
    let windows = (copyAttr(app, kAXWindowsAttribute as String) as? [AXUIElement]) ?? []
    print("count=\(windows.count)")
    for (i, w) in windows.enumerated() {
        let title = stringAttr(w, kAXTitleAttribute as String) ?? ""
        print("[\(i)] title=\(title)")
    }
    exit(0)

default:
    FileHandle.standardError.write(Data("未知命令 \(command)\n".utf8))
    exit(2)
}
