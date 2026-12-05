import ApplicationServices
import AppKit

// 全局按键注入（E3 的「跨应用 ⌥Space 唤起」需要真实按键，脚本化不了）。
//
// 为什么不用 cliclick / AppleScript：实测两者在这台机器上都发不出去——
// cliclick 的 kp: 不认修饰键组合，且它作为独立二进制没有辅助功能授权；
// System Events 能读前台却注入不了按键（⌘Space 也唤不出 Spotlight）。
// 而由本进程链启动的 Swift 程序继承终端已有的 AX 授权，走 CGEvent 就能发。
//
// 用法：tools/ax_key_macos.swift <keycode> [alt|cmd|ctrl|shift]
//   返回 0 表示已投递事件（不代表系统一定响应，响应要在被测对象那边取证）。

let args = Array(CommandLine.arguments.dropFirst())
guard let codeText = args.first, let code = UInt16(codeText) else {
    FileHandle.standardError.write(Data("用法：tools/ax_key_macos.swift <keycode> [alt|cmd|ctrl|shift]\n".utf8))
    exit(2)
}
var flags: CGEventFlags = []
if args.count > 1 {
    switch args[1] {
    case "alt": flags = .maskAlternate
    case "cmd": flags = .maskCommand
    case "ctrl": flags = .maskControl
    case "shift": flags = .maskShift
    default: FileHandle.standardError.write(Data("未知修饰键 \(args[1])\n".utf8)); exit(2)
    }
}

guard AXIsProcessTrusted() else {
    FileHandle.standardError.write(Data("没有辅助功能授权，无法注入按键\n".utf8))
    exit(3)
}

// 按住修饰键 → 敲目标键 → 松开修饰键：只在目标键上带 flags，
// 避免把修饰键状态留在系统里（实测卡住 Alt 会吞掉后续所有点击）。
for down in [true, false] {
    guard let event = CGEvent(keyboardEventSource: nil, virtualKey: code, keyDown: down) else { exit(1) }
    if down { event.flags = flags }
    event.postToPid(0)
    event.post(tap: .cghidEventTap)
    usleep(30_000)
}
print("posted keycode=\(code) flags=\(flags.rawValue)")