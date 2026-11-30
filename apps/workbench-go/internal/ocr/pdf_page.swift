// PDF 单页渲染为 PNG（macOS PDFKit）。与 ocr_vision.swift 同一套外部进程纪律：
// Go 不链接 PDFKit，只在需要识别扫描页时起一个子进程。
//
// 用法：pdf_page <pdf 路径> <页码，从 1 开始> <输出 PNG 路径>
// 退出码非 0 时 stderr 写中文原因——调用方据此给用户可读的失败文案。
//
// 为什么走渲染而不是抽文字层：仓库现有的 PDF 解析器按 latin1 解压内容流，
// 中文 PDF 只能抽到英文片段，按它猜页号会给出**错误出处**。渲染成图再识别，
// 页码由 PDFKit 直接给出，不存在猜。
import Foundation
import PDFKit
import AppKit

func fail(_ message: String) -> Never {
    FileHandle.standardError.write((message + "\n").data(using: .utf8)!)
    exit(1)
}

let args = CommandLine.arguments
guard args.count == 4 else { fail("用法：pdf_page <PDF 路径> <页码> <输出 PNG 路径>") }
guard let pageNumber = Int(args[2]), pageNumber >= 1 else { fail("页码必须是从 1 开始的整数") }
guard let document = PDFDocument(url: URL(fileURLWithPath: args[1])), document.pageCount > 0 else {
    fail("无法打开这份 PDF，可能已损坏或受密码保护")
}
guard pageNumber <= document.pageCount else { fail("页码超出范围：这份 PDF 共 \(document.pageCount) 页") }
guard let page = document.page(at: pageNumber - 1) else { fail("第 \(pageNumber) 页无法读取") }

// 2 倍渲染：96 dpi 的原尺寸对中文小字识别率不够，放大后 Vision 更稳。
let scale: CGFloat = 2
let bounds = page.bounds(for: .mediaBox)
let size = NSSize(width: bounds.width * scale, height: bounds.height * scale)
let image = NSImage(size: size)
image.lockFocus()
NSColor.white.setFill()
NSRect(origin: .zero, size: size).fill()
let context = NSGraphicsContext.current!.cgContext
context.scaleBy(x: scale, y: scale)
page.draw(with: .mediaBox, to: context)
image.unlockFocus()

guard let tiff = image.tiffRepresentation,
      let bitmap = NSBitmapImageRep(data: tiff),
      let png = bitmap.representation(using: .png, properties: [:]) else {
    fail("无法把第 \(pageNumber) 页渲染成图片")
}
do {
    try png.write(to: URL(fileURLWithPath: args[3]))
} catch {
    fail("无法写出渲染后的图片")
}
