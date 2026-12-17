package com.knowflick.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp

/**
 * 笔记同步面板（P3-5.3）。
 *
 * 配置与触发由宿主注入（[onSaveConfig] / [onSync]），本组件只管输入与展示——
 * `shared-ui` 不能依赖 `:app`（宿主才有凭据存储与网络可达性）。
 *
 * **是否加密这件事必须说在界面上**：未填加密口令时笔记分片以**明文**上传到用户自己填的服务器；
 * 填了口令后使用与桌面一致的 AES-256-GCM 端到端加密（口令只在本机凭据存储，忘记无法找回）。
 * 用户不看见这句就等于被默认同意了一件隐私上不该默认的事。
 */
@Composable
fun NoteSyncPanel(
    /** 已保存的同步地址；空串表示还没配。 */
    baseUrl: String,
    username: String,
    /** 上次同步的回执；null 表示还没同步过。 */
    notice: String?,
    /** 正在同步（宿主在跑网络请求）。 */
    busy: Boolean,
    /** 是否已保存同步加密口令（只显示状态，不回显口令）。 */
    encryptionEnabled: Boolean = false,
    /** 保存配置；返回 null 表示成功，否则是可展示的失败原因。 */
    onSaveConfig: (baseUrl: String, username: String, password: String, passphrase: String) -> String?,
    /** 关闭同步通道加密（删除本机保存的加密口令）。 */
    onDisableEncryption: () -> Unit = {},
    /** 触发一次同步；返回 null 表示成功，否则是可展示的失败原因。 */
    onSync: () -> String?,
    /** 可用的同步回退点（文件名，从新到旧）；空列表表示没有可回退的。 */
    snapshots: List<String> = emptyList(),
    /** 恢复某个回退点；返回 null 表示成功，否则是可展示的失败原因。 */
    onRestoreSnapshot: (String) -> String? = { "本机暂不支持恢复回退点" },
    modifier: Modifier = Modifier,
) {
    var url by rememberSaveable(baseUrl) { mutableStateOf(baseUrl) }
    var user by rememberSaveable(username) { mutableStateOf(username) }
    var password by rememberSaveable { mutableStateOf("") }
    var passphrase by rememberSaveable { mutableStateOf("") }
    var localError by remember { mutableStateOf<String?>(null) }

    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text("与桌面同步", style = MaterialTheme.typography.titleSmall)
        Text(
            if (encryptionEnabled) {
                "同步通道已开启端到端加密（AES-256-GCM）；口令只保存在本机凭据存储，忘记无法找回。"
            } else {
                "当前以明文上传到你填的 WebDAV 地址（Nextcloud 等）；填写下方加密口令后改为端到端加密上传（口令忘记无法找回）。请只填自己的服务器。"
            },
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        OutlinedTextField(
            value = url,
            onValueChange = { url = it },
            label = { Text("同步地址") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
            value = user,
            onValueChange = { user = it },
            label = { Text("用户名") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
            value = password,
            onValueChange = { password = it },
            label = { Text("密码（留空表示不改）") },
            singleLine = true,
            visualTransformation = PasswordVisualTransformation(),
            modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
            value = passphrase,
            onValueChange = { passphrase = it },
            label = { Text("同步加密口令（可选，留空表示不改）") },
            singleLine = true,
            visualTransformation = PasswordVisualTransformation(),
            modifier = Modifier.fillMaxWidth(),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(
                onClick = {
                    localError = onSaveConfig(url, user, password, passphrase)
                    if (localError == null) {
                        password = ""
                        passphrase = ""
                    }
                },
                enabled = !busy,
            ) { Text("保存配置") }
            Button(
                onClick = { localError = onSync() },
                enabled = !busy && url.isNotBlank(),
            ) { Text(if (busy) "同步中…" else "立即同步") }
        }
        if (encryptionEnabled) {
            OutlinedButton(
                onClick = {
                    localError = null
                    onDisableEncryption()
                },
                enabled = !busy,
            ) { Text("关闭通道加密") }
        }
        // 回退点：同步是唯一会改坏已有数据的功能，这里给用户一条回来的路。
        if (snapshots.isNotEmpty()) {
            Text(
                "可回退的同步前状态（" + snapshots.size.toString() + "）",
                style = MaterialTheme.typography.titleSmall,
                modifier = Modifier.padding(top = 8.dp),
            )
            Text(
                "回退会把笔记整体换回那一刻的样子，之后的本机改动会一起没了。",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            snapshots.forEach { name ->
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.padding(top = 4.dp),
                ) {
                    Text(
                        name,
                        style = MaterialTheme.typography.labelMedium,
                        modifier = Modifier.weight(1f),
                    )
                    OutlinedButton(
                        onClick = { localError = onRestoreSnapshot(name) },
                        enabled = !busy,
                    ) { Text("回退到这里") }
                }
            }
        }
        localError?.let {
            Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
        }
        notice?.let {
            Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}