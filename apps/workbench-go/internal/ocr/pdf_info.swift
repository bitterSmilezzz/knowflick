// PDF 页数（macOS PDFKit）。与 pdf_page.swift 同一套外部进程纪律。
//
// 用法：pdf_info <pdf 路径>
// 输出：一行页码数（例如 "3"）。
// 失败：退出码非 0，stderr 写中文原因。
//
// 为什么单独一个脚本而不是让 pdf_page 兼做：批量补识别要先知道有几页，
// 才能逐页入队；混在一个脚本里靠参数切换输出格式，会让「渲染失败」与
// 「读页数失败」两种错误挤在同一段 stderr 里，调用方分不清。
import Foundation
import PDFKit

func fail(_ message: String) -> Never {
    FileHandle.standardError.write((message + "\n").data(using: .utf8)!)
    exit(1)
}

let args = CommandLine.arguments
guard args.count == 2 else { fail("用法：pdf_info <PDF 路径>") }
guard let document = PDFDocument(url: URL(fileURLWithPath: args[1])), document.pageCount > 0 else {
    fail("无法打开这份 PDF，可能已损坏或受密码保护")
}
print(document.pageCount)
