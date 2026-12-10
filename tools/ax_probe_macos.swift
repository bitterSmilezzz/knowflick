import ApplicationServices
import AppKit
import CoreGraphics

// 从真实运行的 App 里取证（E3 的一部分）。
//
// 只认三种证据：AX 树里的文本/计数、文件系统、数据库（AGENTS.md 的硬规定）。
// 截图只当辅助——视觉模型读截图会幻觉，本仓踩过。
//
// 用法：tools/ax_probe_macos.swift <bundleId> <命令>
//   frontmost   输出前台 App 的 bundle id（用于「跨应用唤起」前后对照）
//   windows     AX 的窗口列表（**不可用于判「窗口存不存在」，见下**）
//   cgwindows   CG 层的窗口列表（判窗口存在性用这个）
//
// 为什么窗口存在性必须走 CG 而不是 AX（2026-12-10 实测）：
// 这个大窗 Wails 应用的 `AXWindows` 返回 1 项，但它满足 `CFEqual(app, win) == true`
// （就是应用元素本身），role 是 `AXApplication` 而不是 `AXWindow`，`AXPosition`/`AXSize`
// 都是 `kAXErrorNoValue`。所以「AXWindows 数量 >= 1」在这台机器上**永远成立**，
// 拿它当「窗口真的存在」的判据没有任何分辨力。
// 对照：同一探针读 Finder 得到 1 项且 `CFEqual == false`；TextEdit 未开窗时 0 项。
// CG 层能看到真实窗口（name=KnowFlick layer=0 bounds=972x649）。
//
// 注意不要反过来要求 `role == AXWindow`：Finder 的窗口元素 role 是 `AXScrollArea`。
// 判据应是「元素不是应用自身」+ 有几何信息 + CG 层有对应窗口。

func copyAttr(_ el: AXUIElement, _ attr: String) -> CFTypeRef? {
    var value: CFTypeRef?
    let status = AXUIElementCopyAttributeValue(el, attr as CFString, &value)
    if status == .apiDisabled { return nil }
    return value
}

// 取子元素列表。`kAXChildrenAttribute` 在部分角色上不存在，取不到就是空数组。
func children(_ el: AXUIElement) -> [AXUIElement] {
    (copyAttr(el, kAXChildrenAttribute as String) as? [AXUIElement]) ?? []
}

func stringAttr(_ el: AXUIElement, _ attr: String) -> String? {
    if let v = copyAttr(el, attr) as? String { return v }
    return nil
}

func appElement(_ bundle: String) -> (AXUIElement, pid_t)? {
    guard let running = NSRunningApplication.runningApplications(withBundleIdentifier: bundle).first else { return nil }
    return (AXUIElementCreateApplication(running.processIdentifier), running.processIdentifier)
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
    guard let (app, _) = appElement(bundle) else { FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1) }
    let windows = (copyAttr(app, kAXWindowsAttribute as String) as? [AXUIElement]) ?? []
    print("count=\(windows.count)")
    for (i, w) in windows.enumerated() {
        let role = stringAttr(w, kAXRoleAttribute as String) ?? "?"
        let title = stringAttr(w, kAXTitleAttribute as String) ?? ""
        let isApp = CFEqual(app, w)
        // equalApp=true 说明这一项就是应用自己，不是窗口——调用方不能只数个数。
        print("[\(i)] role=\(role) title=\(title) equalApp=\(isApp)")
    }
    exit(0)

case "cgwindows":
    guard let (_, pid) = appElement(bundle) else { FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1) }
    // 用 **onScreenOnly** 而不是 optionAll：实测本应用在 optionAll 里还有一个
    // 500x500 的无名窗口（不在屏幕上，onscreen 字段缺失），那是隐藏/预创建的辅助窗口。
    // 用 optionAll 会把「窗口存在」判得太宽，onScreenOnly 才对应「用户真的看得见一个窗口」。
    // 对照实测：onScreenOnly 下 KnowFlick = 1 项（name=KnowFlick 972x649），
    // Finder = 若干、TextEdit 未开窗 = 0。
    let opts: CGWindowListOption = [.optionOnScreenOnly, .excludeDesktopElements]
    guard let infos = CGWindowListCopyWindowInfo(opts, kCGNullWindowID) as? [[String: Any]] else {
        FileHandle.standardError.write(Data("CGWindowListCopyWindowInfo 失败\n".utf8)); exit(1)
    }
    var count = 0
    var lines: [String] = []
    for info in infos {
        guard let owner = info[kCGWindowOwnerPID as String] as? Int32, owner == pid else { continue }
        // alpha == 0 的是隐藏窗口，不算「窗口存在」。
        let alpha = info[kCGWindowAlpha as String] as? Double ?? 1.0
        guard alpha > 0 else { continue }
        count += 1
        let name = info[kCGWindowName as String] as? String ?? ""
        let layer = info[kCGWindowLayer as String] as? Int ?? -1
        let bounds = info[kCGWindowBounds as String] as? [String: Any] ?? [:]
        let w = bounds["Width"] as? Double ?? 0
        let h = bounds["Height"] as? Double ?? 0
        lines.append("name=\(name) layer=\(layer) width=\(Int(w)) height=\(Int(h))")
    }
    print("cgcount=\(count)")
    for line in lines { print(line) }
    exit(0)

case "axtree":
    // 统计 AX 树里的角色分布，用来判断「界面内容是否对辅助功能可见」。
    //
    // 为什么需要（2026-12-10）：VoiceOver 读不到界面是本版已知限制，但此前只有一句结论、
    // 没有可复跑的证据。这里给出可对照的判据：同一命令读 KnowFlick 与 Finder，
    // KnowFlick 的节点前几类全是菜单相关（AXMenuItem/AXMenu/AXMenuBarItem/AXMenuBar），
    // 而 Finder 能读到 AXRadioButton / AXScrollArea / AXGroup 这类**内容**节点。
    // 有内容节点 = 探针有分辨力；没有 = 应用真的没暴露。
    guard let (app, _) = appElement(bundle) else { FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1) }
    var counts: [String: Int] = [:]
    var visited = 0
    var maxDepth = 0
    func walk(_ el: AXUIElement, _ depth: Int) {
        // 深度与访问量都设上限：菜单树很深，无上限会跑很久（实测 Finder 也要 4000+ 节点）。
        if visited > 5000 || depth > 40 { return }
        visited += 1
        maxDepth = max(maxDepth, depth)
        counts[stringAttr(el, kAXRoleAttribute as String) ?? "?", default: 0] += 1
        for child in children(el) { walk(child, depth + 1) }
    }
    walk(app, 0)
    print("visited=\(visited) maxDepth=\(maxDepth)")
    for (role, count) in counts.sorted(by: { $0.value > $1.value }) {
        print("  \(role)=\(count)")
    }
    exit(0)

default:
    FileHandle.standardError.write(Data("未知命令 \(command)\n".utf8))
    exit(2)
}