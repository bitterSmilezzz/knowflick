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
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp

/**
 * 笔记同步面板（P3-5.3）。
 *
 * 配置与触发由宿主注入（[onSaveConfig] / [onSync]），本组件只管输入与展示——
 * `shared-ui` 不能依赖 `:app`（宿主才有凭据存储与网络可达性）。
 *
 * **明文同步这件事必须说在界面上**：笔记分片会以**明文**上传到用户自己填的服务器。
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
    /** 保存配置；返回 null 表示成功，否则是可展示的失败原因。 */
    onSaveConfig: (baseUrl: String, username: String, password: String) -> String?,
    /** 触发一次同步；返回 null 表示成功，否则是可展示的失败原因。 */
    onSync: () -> String?,
    modifier: Modifier = Modifier,
) {
    var url by rememberSaveable(baseUrl) { mutableStateOf(baseUrl) }
    var user by rememberSaveable(username) { mutableStateOf(username) }
    var password by rememberSaveable { mutableStateOf("") }
    var localError by remember { mutableStateOf<String?>(null) }

    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text("与桌面同步", style = MaterialTheme.typography.titleSmall)
        Text(
            "笔记以明文上传到你填的 WebDAV 地址（Nextcloud 等）。请只填自己的服务器。",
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
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(
                onClick = {
                    localError = onSaveConfig(url, user, password)
                    if (localError == null) password = ""
                },
                enabled = !busy,
            ) { Text("保存配置") }
            Button(
                onClick = { localError = onSync() },
                enabled = !busy && url.isNotBlank(),
            ) { Text(if (busy) "同步中…" else "立即同步") }
        }
        localError?.let {
            Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
        }
        notice?.let {
            Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}