// 本机 OCR 外部进程（macOS Vision 框架）。
//
// 为什么是外部进程：与 internal/asr 对 whisper 的做法一致——Go 不去链接 Vision，
// 只在需要时起一个子进程，失败与超时都由调用方处理。这样 Windows / Linux 上
// 不会执行此脚本，也不会让主程序多一份平台依赖。
//
// 用法：swift - <图片路径> < ocr_vision.swift
// 输出：每行一条 `page<TAB>confidence<TAB>text`（单图固定 page=1），UTF-8。
// 失败：退出码非 0，stderr 写中文原因——调用方据此给用户可读的失败文案。
import Foundation
import Vision
import CoreGraphics
import ImageIO

func fail(_ message: String) -> Never {
    FileHandle.standardError.write((message + "\n").data(using: .utf8)!)
    exit(1)
}

let arguments = CommandLine.arguments
guard arguments.count >= 2 else { fail("缺少图片路径") }
let path = arguments[1]
guard let source = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil),
      let image = CGImageSourceCreateImageAtIndex(source, 0, nil) else {
    fail("无法读取这张图片，可能格式不受支持")
}

let request = VNRecognizeTextRequest()
// accurate 比 fast 慢但准；识别质量优先，进度与取消由上层负责。
request.recognitionLevel = .accurate
request.usesLanguageCorrection = true
// 中英混排是最常见的情形；列语言而不是让系统猜，避免把中文当噪声丢掉。
request.recognitionLanguages = ["zh-Hans", "en-US"]

let handler = VNImageRequestHandler(cgImage: image, options: [:])
do {
    try handler.perform([request])
} catch {
    fail("识别失败：系统文字识别没有完成")
}

let observations = request.results ?? []
if observations.isEmpty { fail("这张图片里没有识别到文字（可能不是文字图片）") }

var out = ""
for observation in observations {
    guard let candidate = observation.topCandidates(1).first else { continue }
    // 制表符与换行会破坏行协议：换成空格。
    let text = candidate.string
        .replacingOccurrences(of: "\t", with: " ")
        .replacingOccurrences(of: "\n", with: " ")
    out += "1\t\(String(format: "%.3f", candidate.confidence))\t\(text)\n"
}
FileHandle.standardOutput.write(out.data(using: .utf8)!)
