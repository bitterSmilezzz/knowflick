import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
    // 应用 baseline profile：把 :baselineprofile 采集到的规则合并进发布包
    id("androidx.baselineprofile")
}

val releaseSigning = Properties().apply {
    val config = rootProject.file("signing.properties")
    if (config.isFile) config.inputStream().use { load(it) }
}

android {
    namespace = "com.knowflick.app"
    // compileSdk 36（2026-09-30 工具链升级）：activity-compose 1.13 / lifecycle 2.10 的 AAR
    // 元数据要求；targetSdk 有意保持 35——目标是行为变更决策，不是工具链决策，随发版单独走。
    compileSdk = 36

    // 种子卡与分类背景图由仓库根 shared/assets 提供，与 macOS 端共用同一份内容，
    // 避免各端各自维护一份副本而逐渐漂移（迁移前两端 42 张底图与种子卡逐字节一致）。
    sourceSets["main"].assets.srcDirs("../../../shared/assets")

    defaultConfig {
        applicationId = "com.knowflick.app"
        minSdk = 26
        targetSdk = 35
        versionCode = 23
        versionName = "0.10.3"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    signingConfigs {
        if (releaseSigning.isNotEmpty()) {
            create("release") {
                storeFile = rootProject.file(releaseSigning.getProperty("storeFile"))
                storePassword = releaseSigning.getProperty("storePassword")
                keyAlias = releaseSigning.getProperty("keyAlias")
                keyPassword = releaseSigning.getProperty("keyPassword")
            }
        }
    }
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            if (releaseSigning.isNotEmpty()) signingConfig = signingConfigs.getByName("release")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
    buildFeatures {
        compose = true
    }
    packaging {
        resources.excludes += "/META-INF/{AL2.0,LGPL2.1}"
        // BouncyCastle（同步 E2EE 的 Argon2id）与 jspecify 都带这份 OSGI 清单；
        // 运行时不需要它，排除避免 APK 合并资源冲突。
        resources.excludes += "META-INF/versions/9/OSGI-INF/MANIFEST.MF"
    }
    testOptions {
        unitTests {
            isIncludeAndroidResources = true
        }
    }
}

dependencies {
    // 领域层（卡片模型 / 卡库状态机 / 学科与学习范围 / 统计 / 搜索 / 图谱 / 间隔重复 / 剪藏抽取）
    // 2026-10-10 迁入 KMP 模块 :domain（androidTarget + jvm），包名保持 com.knowflick.app.domain
    // 不变，装配层（data / ui / 根包）经此依赖消费，源码 import 零改动。
    // 探针结论见 docs/windows-route/KMP_PROBE_RESULT.md。
    implementation(project(":domain"))

    // 跨端共享界面层（CMP）：主题令牌等界面基础已迁入，包名同样保持 com.knowflick.app.ui
    // 不变——所以 :app 这边只是本文件少一个文件、多一行依赖，调用方 import 零改动。
    // 后续按 docs/windows-route/CMP-FEASIBILITY.md §4.1 的 A 档分批迁移屏幕。
    implementation(project(":shared-ui"))

    // 跨端共享持久化层：卡库落盘（原子写 + 备份轮转 + 损坏回退）与持久化队列。
    // 宿主注入数据目录（Android 这里是 filesDir/store），目录以下的逻辑四端共用。
    implementation(project(":shared-data"))

    // Compose BOM 随工具链升级：2024.10.01 → 2025.06.00（compileSdk 36 配套；
    // material3/ui 的 API 变更由 265 项 JVM 测试 + 34 项仪器测试兜底）。
    val composeBom = platform("androidx.compose:compose-bom:2025.06.00")
    implementation(composeBom)
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.material3:material3")
    // 只用 material-icons-core：扩展包含 2277 个图标，会让每个 debug 构建多出约 3.8 MB dex。
    // 本项目额外需要的 4 个图标见 ui/AppIcons.kt。
    implementation("androidx.compose.material:material-icons-core")
    // activity-compose 1.13.0（原锁 1.9.3）：其 AAR 元数据要求 minCompileSdk=36 + AGP≥8.9.1，
    // 本轮升级恰好满足这两条，锁的解除随 AGP/compileSdk 一并完成。
    implementation("androidx.activity:activity-compose:1.13.0")
    // lifecycle 2.10.0（原锁 2.8.7，0.8.6 的实测记录：2.9.4/2.10.0 的 lint 检测器用新版
    // Kotlin 分析 API 编译，在 AGP 8.7.3 自带 lint 下抛 IncompatibleClassChangeError）。
    // 升 AGP 后 lint 版本同步变新，该崩溃是否消除由本轮 lintDebug 实测裁决；
    // 2.11.0 仍不可用：AAR 元数据要求 minCompileSdk=37 + AGP≥9.1.0。
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.10.0")

    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.7.3")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    // 凭据持久化：EncryptedSharedPreferences（Android Keystore 支撑）。
    // 1.1.0 起 EncryptedSharedPreferences / MasterKey 已被 androidx 标记弃用
    //（改用 AndroidKeyStore + KeyGenerator），代码侧以 @Suppress("DEPRECATION") 承接；
    // TODO(技术债)：凭据存储迁移到 DataStore + Tink 或原生 AndroidKeyStore（见 SystemCredentialStore.kt）。
    implementation("androidx.security:security-crypto:1.1.0")

    // 桌面小部件：Jetpack Glance 官方微件框架（基于 Compose 编程模型生成 RemoteViews）
    implementation("androidx.glance:glance-appwidget:1.1.1")
    implementation("androidx.glance:glance-material3:1.1.1")

    testImplementation("junit:junit:4.13.2")
    testImplementation(kotlin("test"))
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.9.0")
    testImplementation("com.squareup.okhttp3:mockwebserver:4.12.0")
    // Robolectric：JVM 上模拟 Android 运行时（assets/Context 可测）
    testImplementation("org.robolectric:robolectric:4.14.1")
    // androidx.test 三件套不升：robolectric 4.14.1 的 POM 声明依赖 androidx.test:monitor:1.7.2
    //（即 1.6.x 线），而 core 1.7.0 对应 monitor 1.8.0 线，混装会让单元测试类路径出现
    // 1.6/1.7 并存并可能触发 IncompatibleClassChangeError，直接威胁现有 Robolectric 测试。
    // 升级须与 Robolectric 同步进行并重跑全量 JVM + 仪器测试，留待独立版本。
    testImplementation("androidx.test:core:1.6.1")

    // Instrumented 测试（模拟器/真机）
    androidTestImplementation(composeBom)
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    androidTestImplementation("androidx.test.ext:junit:1.2.1")
    androidTestImplementation("androidx.test:runner:1.6.2")
    androidTestImplementation("com.squareup.okhttp3:mockwebserver:4.12.0")
    debugImplementation("androidx.compose.ui:ui-test-manifest")

    // baseline profile 采集器（:baselineprofile 模块）
    baselineProfile(project(":baselineprofile"))
}
