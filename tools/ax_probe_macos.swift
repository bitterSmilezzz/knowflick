import ApplicationServices
import AppKit
import CoreGraphics

// 从真实运行的 App 里取证（E3 的一部分）。
//
// 只认三种证据：AX 树里的文本/计数、文件系统、数据库（AGENTS.md 的硬规定）。
// 截图只当辅助——视觉模型读截图会幻觉，本仓踩过。
//
// 用法：tools/ax_probe_macos.swift <bundleId|pid:NNN> <命令>
//   frontmost   输出前台 App 的 bundle id（用于「跨应用唤起」前后对照）
//   windows     AX 的窗口列表（**不可用于判「窗口存不存在」，见下**）
//   cgwindows   CG 层的窗口列表（判窗口存在性用这个）
//   axtree      按元素身份去重的角色统计，菜单子树与窗口内容分开算
//   hit         从真实窗口坐标做 AX 命中测试，读该点上的元素与祖先角色
//   selftest    打印元素身份语义（CFEqual / CFHash），供人工核对去重前提
//
// **目标应当显式给 PID**：同一个 bundle 可能有多个实例（隔离启动失败时最容易发生）。
// 传 pid:1234 精确指向被测进程；传 bundleId 只是取「第一个实例」的便利写法，
// 那种写法在有第二个实例时，测到的可能不是你以为的那个。
//
// 为什么窗口存在性必须走 CG 而不是 AX（2026-12-10 实测）：
// 这个大窗 Wails 应用的 AXWindows 返回 1 项，但它满足 CFEqual(app, win) == true
// （就是应用元素本身），role 是 AXApplication 而不是 AXWindow，AXPosition/AXSize
// 都是 kAXErrorNoValue。所以「AXWindows 数量 >= 1」在这台机器上**永远成立**，
// 拿它当「窗口真的存在」的判据没有任何分辨力。
// 对照：同一探针读 Finder 得到 1 项且 CFEqual == false；TextEdit 未开窗时 0 项。
// CG 层能看到真实窗口（name=KnowFlick layer=0 bounds=972x649）。
//
// 注意不要反过来要求 role == AXWindow：Finder 的窗口元素 role 是 AXScrollArea。
// 判据应是「元素不是应用自身」+ 有几何信息 + CG 层有对应窗口。
//
// 退出码：0 观测完整；1 致命（进程不在 / API 失败）；2 用法错误；
//         3 **观测不完整**（截断、读取失败、没有可命中的窗口）——调用方不能据此下结论。
//
// 为什么要区分 0 与 3（2026-12-10 教训）：
// 旧的 axtree 沿 应用→菜单栏→菜单项→菜单→应用 这个环下钻，没有元素去重，
// 于是 5000 节点上限一到就截断；而旧实现无论截没截断都 exit 0。
// 结果是「遍历了 5001 个节点里没有内容节点」被当成「界面没有内容节点」写进了发布文档，
// 而那次遍历其实先在菜单子树里烧尽了预算。重复运行得到相同分布只证明可重复，不证明遍历完整。
// 现在：去重、菜单与内容分开计、撞上限或读失败一律 exit 3。

// 元素身份去重。AXUIElement 是 CF 类型：同一个底层元素每次取到的是**不同的包装对象**，
// 但它们满足 CFEqual；按指针比会把同一个元素当成两个，环依然存在。
//
// 为什么不用「数组 + 逐个 CFEqual」：8000 个节点会做上百万次 CFEqual，慢到不可用。
// 这里按 CFHash 分桶，桶内再 CFEqual——CFHash 若与 CFEqual 不一致（哈希把相等元素分到
// 不同桶），去重会失效，所以 selftest 会把这个前提单独打出来核对。
final class ElementSet {
    private var buckets: [CFHashCode: [AXUIElement]] = [:]
    private(set) var duplicates = 0
    private(set) var count = 0
    func insert(_ el: AXUIElement) -> Bool {
        let h = CFHash(el)
        if var bucket = buckets[h] {
            for old in bucket where CFEqual(old, el) {
                duplicates += 1
                return false
            }
            bucket.append(el)
            buckets[h] = bucket
            count += 1
            return true
        }
        buckets[h] = [el]
        count += 1
        return true
    }
}

func copyAttrStatus(_ el: AXUIElement, _ attr: String) -> (value: CFTypeRef?, status: AXError) {
    var value: CFTypeRef?
    let status = AXUIElementCopyAttributeValue(el, attr as CFString, &value)
    return (value, status)
}

func copyAttr(_ el: AXUIElement, _ attr: String) -> CFTypeRef? {
    let (value, status) = copyAttrStatus(el, attr)
    if status != .success { return nil }
    return value
}

func stringAttr(_ el: AXUIElement, _ attr: String) -> String? {
    if let v = copyAttr(el, attr) as? String { return v }
    return nil
}

// CF 元素属性：不能写 as? AXUIElement（Swift 对 CF 类型的条件转换是硬错误），
// 先核 CFTypeID 再 reinterpret。类型不符就当没有该属性。
func elementAttr(_ el: AXUIElement, _ attr: String) -> AXUIElement? {
    guard let value = copyAttr(el, attr) else { return nil }
    guard CFGetTypeID(value) == AXUIElementGetTypeID() else { return nil }
    return unsafeBitCast(value, to: AXUIElement.self)
}

func arrayAttr(_ el: AXUIElement, _ attr: String) -> [AXUIElement] {
    guard let value = copyAttr(el, attr) else { return [] }
    guard CFGetTypeID(value) == CFArrayGetTypeID() else { return [] }
    let array = unsafeBitCast(value, to: CFArray.self)
    var out: [AXUIElement] = []
    let count = CFArrayGetCount(array)
    out.reserveCapacity(count)
    for i in 0..<count {
        guard let raw = CFArrayGetValueAtIndex(array, i) else { continue }
        let obj = unsafeBitCast(raw, to: AnyObject.self)
        guard CFGetTypeID(obj) == AXUIElementGetTypeID() else { continue }
        out.append(unsafeBitCast(obj, to: AXUIElement.self))
    }
    return out
}

func roleOf(_ el: AXUIElement) -> String {
    stringAttr(el, kAXRoleAttribute as String) ?? "?"
}

// 取子元素。三种情况必须分开：
//   - 真正读到值，且是数组（可能为空）→ unsupported=false, failed=false
//   - 该角色不支持本属性（attributeUnsupported / noValue）→ unsupported=true
//   - 其它错误（API 禁用、超时、进程消失）→ failed=true，整棵子树未知
// 旧实现把三种都折叠成空数组，于是「读失败」和「确实没有子元素」长得一模一样。
func childrenOf(_ el: AXUIElement) -> (list: [AXUIElement], unsupported: Bool, failed: Bool) {
    let (value, status) = copyAttrStatus(el, kAXChildrenAttribute as String)
    if status == .success {
        if let array = value as? [AXUIElement] { return (array, false, false) }
        return ([], true, false)
    }
    if status == .attributeUnsupported || status == .noValue { return ([], true, false) }
    return ([], false, true)
}

func appElement(_ target: String) -> (AXUIElement, pid_t)? {
    if target.hasPrefix("pid:") {
        guard let pid = pid_t(target.dropFirst(4)), pid > 0 else { return nil }
        return (AXUIElementCreateApplication(pid), pid)
    }
    guard let running = NSRunningApplication.runningApplications(withBundleIdentifier: target).first else { return nil }
    return (AXUIElementCreateApplication(running.processIdentifier), running.processIdentifier)
}

struct ScreenWindow {
    let name: String
    let layer: Int
    let x: Double
    let y: Double
    let width: Double
    let height: Double
}

// CG 层的屏幕窗口（alpha > 0）。判窗口存在性与命中测试都用它。
// 用 optionOnScreenOnly 而不是 optionAll：实测本应用在 optionAll 里还有一个
// 500x500 的无名窗口（不在屏幕上），那是隐藏/预创建的辅助窗口。
func onScreenWindows(pid: pid_t) -> [ScreenWindow]? {
    let opts: CGWindowListOption = [.optionOnScreenOnly, .excludeDesktopElements]
    guard let infos = CGWindowListCopyWindowInfo(opts, kCGNullWindowID) as? [[String: Any]] else { return nil }
    var out: [ScreenWindow] = []
    for info in infos {
        guard let owner = info[kCGWindowOwnerPID as String] as? Int32, owner == pid else { continue }
        let alpha = info[kCGWindowAlpha as String] as? Double ?? 1.0
        guard alpha > 0 else { continue }
        let name = info[kCGWindowName as String] as? String ?? ""
        let layer = info[kCGWindowLayer as String] as? Int ?? -1
        let bounds = info[kCGWindowBounds as String] as? [String: Any] ?? [:]
        let w = bounds["Width"] as? Double ?? 0
        let h = bounds["Height"] as? Double ?? 0
        guard w > 0, h > 0 else { continue }
        out.append(ScreenWindow(name: name, layer: layer,
                                x: bounds["X"] as? Double ?? 0, y: bounds["Y"] as? Double ?? 0,
                                width: w, height: h))
    }
    return out
}

let exitIncomplete: Int32 = 3

// labels/attrs 会读出界面文案。对着**用户正在用的真实资料库**跑会把笔记标题打到 stdout，
// 那是泄漏。所以这两个命令只在 KNOWFLICK_DEBUG_DATA_ROOT 存在（即隔离数据根）时才允许运行。
// 探针本身不创建数据根，只看环境变量——调用方必须真的用它启动了被测实例才有意义。
func requiresIsolatedDataRoot(_ command: String) -> Bool {
    let env = ProcessInfo.processInfo.environment
    guard let root = env["KNOWFLICK_DEBUG_DATA_ROOT"], !root.isEmpty else {
        FileHandle.standardError.write(Data((command + " 会读出界面文案，只允许在隔离数据根下运行："
            + "先设 KNOWFLICK_DEBUG_DATA_ROOT 并用它启动被测实例，避免把真实笔记标题打到终端\n").utf8))
        exit(2)
    }
    return true
}

let args = Array(CommandLine.arguments.dropFirst())
guard args.count >= 2 else {
    FileHandle.standardError.write(Data("用法：tools/ax_probe_macos.swift <bundleId|pid:NNN> <命令>\n".utf8))
    exit(2)
}
let target = args[0]
let command = args[1]

switch command {
case "frontmost":
    let front = NSWorkspace.shared.frontmostApplication?.bundleIdentifier ?? "(none)"
    print(front)
    exit(0)

case "windows":
    guard let (app, _) = appElement(target) else {
        FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1)
    }
    let windows = (arrayAttr(app, kAXWindowsAttribute as String))
    print("count=\(windows.count)")
    for (i, w) in windows.enumerated() {
        // equalApp=true 说明这一项就是应用自己，不是窗口——调用方不能只数个数。
        print("[\(i)] role=\(roleOf(w)) title=\(stringAttr(w, kAXTitleAttribute as String) ?? "") equalApp=\(CFEqual(app, w))")
    }
    exit(0)

case "cgwindows":
    guard let (_, pid) = appElement(target) else {
        FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1)
    }
    guard let infos = onScreenWindows(pid: pid) else {
        FileHandle.standardError.write(Data("CGWindowListCopyWindowInfo 失败\n".utf8)); exit(1)
    }
    print("cgcount=\(infos.count)")
    for info in infos {
        print("name=\(info.name) layer=\(info.layer) width=\(Int(info.width)) height=\(Int(info.height))")
    }
    exit(0)

case "selftest":
    // 去重的前提是「同一底层元素的不同包装对象既满足 CFEqual、也哈希到同一桶」。
    // 这里把这个事实打出来，免得以后有人按指针比、把环当成树。只读，不判产品结论。
    guard let (app, pid) = appElement(target) else {
        FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1)
    }
    let again = AXUIElementCreateApplication(pid)
    print("pid=\(pid)")
    print("appEqualTwice=\(CFEqual(app, again)) appHashEqualTwice=\(CFHash(app) == CFHash(again))")
    let wins = (arrayAttr(app, kAXWindowsAttribute as String))
    print("axWindows=\(wins.count)")
    for (i, w) in wins.enumerated() {
        print("[\(i)] equalApp=\(CFEqual(app, w)) role=\(roleOf(w))")
    }
    // 同一个元素取两次，核验哈希确实一致。
    if let win = wins.first {
        let twice = (arrayAttr(app, kAXWindowsAttribute as String))
        if let second = twice.first {
            print("windowRefetchEqual=\(CFEqual(win, second)) hashEqual=\(CFHash(win) == CFHash(second))")
        }
    }
    if let bar = elementAttr(app, kAXMenuBarAttribute as String) {
        print("menuBarEqualApp=\(CFEqual(app, bar)) role=\(roleOf(bar))")
        let kids = childrenOf(bar)
        print("menuBarChildren=\(kids.list.count) unsupported=\(kids.unsupported) failed=\(kids.failed)")
    } else {
        print("menuBar=none")
    }
    let top = childrenOf(app)
    print("appChildren=\(top.list.count) unsupported=\(top.unsupported) failed=\(top.failed)")
    for (i, c) in top.list.enumerated() {
        print("child[\(i)] role=\(roleOf(c)) equalApp=\(CFEqual(app, c))")
    }
    exit(0)

case "axtree":
    // 单一去重遍历 + 按角色名分档的角色直方图。
    //
    // 为什么不按「从菜单子树进入 / 从应用子树进入」来分档（2026-12-10 实测）：
    // AX 的 AXChildren 拓扑并不是树。Finder 的窗口内容（AXTable/AXColumn/AXTextField）
    // 在这台机器上是**经由菜单栏子树**才走到（同一个窗口元素并未出现在应用元素的直接子元素里），
    // 所以「先走非菜单分支、再走菜单分支」的分档会把窗口内容记到菜单名下。
    // 分档只能按角色名（菜单类是 AXMenuBar/AXMenuBarItem/AXMenu/AXMenuItem），
    // 结构假设一律不带。元素是否对辅助功能可见，最终以 hit 的命中结果为准。
    guard let (app, _) = appElement(target) else {
        FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1)
    }
    let menuRoles: Set<String> = ["AXMenuBar", "AXMenuBarItem", "AXMenu", "AXMenuItem"]
    var roleCounts: [String: Int] = [:]
    let set = ElementSet()
    _ = set.insert(app)
    var maxDepth = 0
    var truncated = false
    var readErrors = 0
    var unsupportedAttrs = 0
    let nodeBudget = 8000
    let depthBudget = 60

    func walk(_ el: AXUIElement, _ depth: Int) {
        if truncated { return }
        if depth > depthBudget || set.count >= nodeBudget {
            truncated = true
            return
        }
        roleCounts[roleOf(el), default: 0] += 1
        let kids = childrenOf(el)
        if kids.failed { readErrors += 1; return }
        if kids.unsupported { unsupportedAttrs += 1; return }
        for child in kids.list {
            if truncated { return }
            guard set.insert(child) else { continue }
            maxDepth = max(maxDepth, depth + 1)
            walk(child, depth + 1)
        }
    }

    // 从应用元素往下走。
    walk(app, 0)
    // 再补走 AXWindows 里每一项：实测本应用的 AXWindows 可能是应用元素自身（CFEqual），
    // 去重会跳过；但若将来壳换成了真窗口元素，它可能不在应用元素的直接子元素里，
    // 不补这一支就会漏掉整个窗口内容。
    for win in arrayAttr(app, kAXWindowsAttribute as String) {
        guard set.insert(win) else { continue }
        walk(win, 1)
    }

    var menuNodes = 0
    var contentNodes = 0
    var unknownRole = 0
    for (role, count) in roleCounts {
        if role == "?" { unknownRole += count }
        else if menuRoles.contains(role) { menuNodes += count }
        else { contentNodes += count }
    }
    print("axtree visited=\(set.count) menuNodes=\(menuNodes) nonMenuNodes=\(contentNodes) unknownRole=\(unknownRole) maxDepth=\(maxDepth) "
        + "duplicates=\(set.duplicates) truncated=\(truncated ? 1 : 0) readErrors=\(readErrors) "
        + "unsupportedAttrs=\(unsupportedAttrs)")
    for (role, count) in roleCounts.sorted(by: { ($0.value, $1.key) > ($1.value, $0.key) }) {
        let tag = menuRoles.contains(role) ? "menu" : "other"
        print("\(tag) \(role)=\(count)")
    }
    if truncated || readErrors > 0 {
        FileHandle.standardError.write(Data(("观测不完整：truncated=\(truncated ? 1 : 0) readErrors=\(readErrors)"
            + "——不能据此断言「没有内容节点」\n").utf8))
        exit(exitIncomplete)
    }
    exit(0)

case "hit":
    // 命中测试：给定真实窗口里的屏幕坐标，问 AX「这一点上是什么元素」。
    // 比「遍历整棵树数角色」更不容易失真——不依赖遍历有没有走完，
    // 也不受菜单子树体量影响，直接对应 VoiceOver 光标停在界面某处会碰到的元素。
    guard let (app, pid) = appElement(target) else {
        FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1)
    }
    guard let windows = onScreenWindows(pid: pid), !windows.isEmpty else {
        FileHandle.standardError.write(Data("没有可命中的屏幕窗口\n".utf8)); exit(exitIncomplete)
    }
    var roleCounts: [String: Int] = [:]
    var points = 0
    var failed = 0
    var chains: [String] = []
    // 每个窗口取 5 个点：中心、左右偏上、上下各一。都在窗内，避开标题栏按钮区。
    let fractions: [(Double, Double)] = [(0.5, 0.5), (0.25, 0.35), (0.75, 0.35), (0.5, 0.15), (0.5, 0.85)]
    for win in windows {
        for (fx, fy) in fractions {
            let x = win.x + win.width * fx
            let y = win.y + win.height * fy
            var element: AXUIElement?
            let status = AXUIElementCopyElementAtPosition(app, Float(x), Float(y), &element)
            guard status == .success, let el = element else { failed += 1; continue }
            points += 1
            // 从命中元素往上走祖先链，只取角色，不读正文。
            var chain: [String] = []
            var cur: AXUIElement? = el
            var guardDepth = 0
            while let node = cur, guardDepth < 12 {
                let role = roleOf(node)
                chain.append(role)
                roleCounts[role, default: 0] += 1
                cur = elementAttr(node, kAXParentAttribute as String)
                guardDepth += 1
            }
            chains.append("point=(\(Int(x)),\(Int(y))) \(chain.joined(separator: "<"))")
        }
    }
    print("hit points=\(points) failed=\(failed) windows=\(windows.count)")
    for line in chains { print("  \(line)") }
    for (role, count) in roleCounts.sorted(by: { ($0.value, $1.key) > ($1.value, $0.key) }) {
        print("hrole \(role)=\(count)")
    }
    if points == 0 {
        FileHandle.standardError.write(Data("全部命中点都读不到元素——观测不成立\n".utf8))
        exit(exitIncomplete)
    }
    exit(0)

case "labels":
    _ = requiresIsolatedDataRoot("labels")
    // 条数上限：默认 40（防止把整屏文案倒进终端），可用 --limit N 提高。
    // 调用方需要「确认某个具体文案在不在」时必须提高——实测笔记页展开后
    // 元素远超 40，默认上限会把要靠后的按钮截掉，看上去像「没有这个元素」。
    var labelLimit = 40
    if let i = args.firstIndex(of: "--limit"), i + 1 < args.count, let n = Int(args[i + 1]), n > 0 {
        labelLimit = n
    }
    // 界面文案是否作为 AX 文本暴露（VoiceOver 能不能拿到「名字」这一层）。
    // 只读角色与文本属性，最多 40 条；配合隔离数据根，不会读到用户笔记正文。
    // 这不是「VoiceOver 念得顺不顺」的判据——那只认真人走查。
    guard let (app, _) = appElement(target) else {
        FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1)
    }
    let menuRoles: Set<String> = ["AXMenuBar", "AXMenuBarItem", "AXMenu", "AXMenuItem"]
    let set = ElementSet()
    _ = set.insert(app)
    var lines: [String] = []
    var seenTexts = Set<String>()
    var truncated = false
    var readErrors = 0
    func collect(_ el: AXUIElement, _ depth: Int) {
        if lines.count >= labelLimit { truncated = true; return }
        if depth > 40 || set.count >= 8000 { truncated = true; return }
        let role = roleOf(el)
        if !menuRoles.contains(role) {
            let text = stringAttr(el, kAXTitleAttribute as String)
                ?? (copyAttr(el, kAXValueAttribute as String) as? String)
                ?? stringAttr(el, kAXDescriptionAttribute as String)
            if let t = text, !t.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, !seenTexts.contains(t) {
                seenTexts.insert(t)
                lines.append("\(role) title=\(t)")
            }
        }
        let kids = childrenOf(el)
        if kids.failed { readErrors += 1; return }
        if kids.unsupported { return }
        for child in kids.list {
            guard set.insert(child) else { continue }
            collect(child, depth + 1)
        }
    }
    // 先走 AXWindows 再走应用子元素：实测本应用的应用元素 AXChildren 只有菜单栏
    // （count=1、role=AXMenuBar），窗口只能从 AXWindows 那条路径到；
    // 反过来先走菜单路径会把窗口元素先登记，导致后一步被去重跳过。
    collect(app, 0)
    for win in arrayAttr(app, kAXWindowsAttribute as String) {
        if set.insert(win) { collect(win, 1) }
    }
    print("labels count=\(lines.count) truncated=\(truncated ? 1 : 0) readErrors=\(readErrors)")
    for line in lines { print("  \(line)") }
    if readErrors > 0 || truncated {
        FileHandle.standardError.write(Data("观测不完整：labels 未读尽\n".utf8))
        exit(exitIncomplete)
    }
    exit(0)

case "attrs":
    _ = requiresIsolatedDataRoot("attrs")
    // 列出前若干非菜单元素的**属性名清单**（不读正文），用来区分两件事：
    //   「元素根本没提供名字属性」 vs 「名字藏在别的属性里、上一版读错了」。
    guard let (app, _) = appElement(target) else {
        FileHandle.standardError.write(Data("进程不在运行\n".utf8)); exit(1)
    }
    let limit = args.count > 2 ? (Int(args[2]) ?? 12) : 12
    let set = ElementSet()
    _ = set.insert(app)
    var printed = 0
    var truncated = false
    func dump(_ el: AXUIElement, _ depth: Int) {
        if printed >= limit { truncated = true; return }
        if depth > 40 || set.count >= 8000 { truncated = true; return }
        let role = roleOf(el)
        // 只打结构类角色：AXGroup 铺满整个界面，打它会把预算吃光，
        // 而且它们的属性清单几乎一样，没有分辨价值。
        let interesting: Set<String> = ["AXWindow", "AXWebArea", "AXScrollArea", "AXSplitter",
                                        "AXButton", "AXStaticText", "AXDisclosureTriangle", "AXTable", "AXTextField"]
        if interesting.contains(role) {
            var names: CFArray?
            let status = AXUIElementCopyAttributeNames(el, &names)
            let list = (status == .success ? (names as? [String]) : nil) ?? []
            var values: [String] = []
            for attr in ["AXTitle", "AXValue", "AXDescription", "AXHelp", "AXRoleDescription"] where list.contains(attr) {
                if let v = stringAttr(el, attr), !v.isEmpty {
                    let trimmed = v.count > 30 ? String(v.prefix(30)) + "..." : v
                    values.append("\(attr)=\(trimmed)")
                }
            }
            printed += 1
            print("[\(printed)] role=\(role) attrs=\(list.joined(separator: ","))"
                + (values.isEmpty ? "" : " values={\(values.joined(separator: "; "))}"))
        }
        let kids = childrenOf(el)
        if kids.failed || kids.unsupported { return }
        for child in kids.list {
            guard set.insert(child) else { continue }
            dump(child, depth + 1)
        }
    }
    // 同 labels：窗口先走，避免被菜单路径先登记后去重跳过。
    for win in arrayAttr(app, kAXWindowsAttribute as String) {
        if set.insert(win) { dump(win, 1) }
    }
    dump(app, 0)
    FileHandle.standardError.write(Data("attrs printed=\(printed) truncated=\(truncated ? 1 : 0)\n".utf8))
    exit(0)

default:
    FileHandle.standardError.write(Data("未知命令 \(command)\n".utf8))
    exit(2)
}
