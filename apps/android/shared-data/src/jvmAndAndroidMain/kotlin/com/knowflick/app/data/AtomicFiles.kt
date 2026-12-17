package com.knowflick.app.data

import java.io.File
import java.nio.file.Files
import java.nio.file.StandardCopyOption

/**
 * 原子替换文件：临时文件写完后覆盖目标。
 *
 * 为什么不用 `File.renameTo`：Windows 上目标已存在时 renameTo 直接返回 false，
 * 导致第二次保存（同步状态/冲突/离线队列/配置）失败；NIO 的 REPLACE_EXISTING
 * 在 JVM 与 Android（API 26+）上都能正确覆盖。
 */
internal object AtomicFiles {
    fun replace(temp: File, target: File): Boolean = try {
        Files.move(temp.toPath(), target.toPath(), StandardCopyOption.REPLACE_EXISTING)
        true
    } catch (_: Exception) {
        temp.delete()
        false
    }
}
