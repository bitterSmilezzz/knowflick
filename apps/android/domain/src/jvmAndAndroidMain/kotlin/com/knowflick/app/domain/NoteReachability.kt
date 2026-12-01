package com.knowflick.app.domain

/** 供笔记离线出箱判断是否应标记「待回传桌面」。宿主可注入 Android Connectivity。 */
fun interface NoteReachability {
    fun isOnline(): Boolean

    companion object {
        val AlwaysOnline: NoteReachability = NoteReachability { true }
    }
}