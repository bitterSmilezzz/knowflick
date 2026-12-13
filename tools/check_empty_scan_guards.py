#!/usr/bin/env python3
"""守卫空扫描自检：把源码目录移走后，那几个守卫必须报错而不是报通过。

为什么需要（2026-12-10 实测）：把 apps/workbench/src 与 apps/workbench-go 整个移走，
逐个跑会遍历文件的守卫，**四个仍然打印「通过」并退出 0**：

  · check_source_pollution.py        → 「源码没有占位符或坏转义残留」
  · check_user_facing_content.py     → 「会落进用户数据的文案全中文」
  · check_dynamic_imports_declared.py→ 「动态加载的外部包都有声明：0 个（无）」
  · check_go_error_messages.py       → 「Go 侧错误消息全中文」

这类恒绿比没有守卫更糟：它看着绿，却不看任何东西。已逐个加扫描下限并写进用例。

做法：在临时目录里用 git archive 取一份 HEAD，移走源码与 Go 目录，跑这几个守卫，
要求全部非 0。

证明什么：这几个守卫的判据真的依赖源码——扫描根失效时会报错。
不能证明什么：不覆盖其余守卫（有的本来就不扫源码，空扫描仍绿是合理的）；
不替代正常门禁（本工具只在扫描根失效时才有效）。
"""
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

# 这些守卫**必须**依赖源码；扫描根失效时它们要报错。每条都对应上面实测出的假绿。
SOURCE_DEPENDENT = (
    "check_source_pollution.py",
    "check_user_facing_content.py",
    "check_dynamic_imports_declared.py",
    "check_go_error_messages.py",
    # 2026-12-10 第二轮实测补上：把这五个也移走源码后跑，它们**原本都报通过**
    # （「扫描 0 个文件」「检查了 0 个点击处理器」却 exit 0）。已各加扫描下限，
    # 现在移走源码全部 exit 1 —— 名单留在这里防止以后有人把下限删掉。
    "check_backup_no_walk.py",
    "check_comment_tool_refs.py",
    "check_destructive_confirm.py",
    "check_no_cookie_jar.py",
    "check_no_auto_update.py",
    # 2026-12-13 补：把 apps/workbench/src 与 apps/workbench-go 移走后，
    # 它的 button_labels() 取到 **0** 个标签（正常是 587），而文档里所有
    # 「按钮「X」」断言照旧「找得到」，于是打印「都能在代码里找到」并退出 0。
    # **它一直没进这份名单**——名单只登实测过的，这就是盲区的形成方式：
    # 做这类探测时不要只看名单里的，要把所有扫源码的守卫都试一遍。
    "check_doc_ui_phrases.py",
)


def main() -> int:
    work = Path(tempfile.mkdtemp(prefix='kf-empty-scan-'))
    # 两条路径**必须分开**：--worktree 直接复制工作树，不经过 tar。
    # 2026-12-10 云端实测：第一版把 worktree 指向 copy/ 之后仍无条件跑 tar -x，
    # 而 archive.stdout 是空 b""，于是报「解包失败」。
    #
    # **为什么本机没复现**：macOS 的 tar 是 bsdtar（实测空 stdin 返回 0），
    # GitHub runner 上是 GNU tar，对空归档的处理不同。这是「本地绿、云端红」
    # 的确切机制，不是偶发。本机没有 GNU tar，无法本地复现——所以判据不能依赖
    # 「本地跑过」，只能依赖「worktree 路径根本不碰 tar」这个结构事实（有用例守着）。
    if "--worktree" in sys.argv[1:]:
        import shutil
        shutil.copytree(ROOT, work / "copy", ignore=shutil.ignore_patterns(
            ".git", "node_modules", ".scratch", "dist", "bin"))
        work = work / "copy"
    else:
        archive = subprocess.run(['git', 'archive', 'HEAD'], cwd=ROOT,
                                 capture_output=True)
        if archive.returncode != 0:
            emit('::error::git archive HEAD 失败——无法构造空扫描场景', file=sys.stderr)
            return 1
        extract = subprocess.run(['tar', '-x', '-C', str(work)], input=archive.stdout,
                                 capture_output=True)
        if extract.returncode != 0:
            emit('::error::解包失败——无法构造空扫描场景', file=sys.stderr)
            return 1

    # 移走源码与 Go 目录：模拟「扫描根失效」。
    for relative in ('apps/workbench/src', 'apps/workbench-go'):
        source = work / relative
        if source.exists():
            source.rename(source.with_name('_' + source.name + '_hidden'))

    failed = []
    for name in SOURCE_DEPENDENT:
        # **不能用 text=True**：cp1252 控制台下解码中文子进程输出会抛
        # UnicodeDecodeError（云端实测：test_windows_console 会以 cp1252 跑本脚本，
        # 于是整条前端门禁红在我们自己的自检上）。只看退出码就够了。
        result = subprocess.run([sys.executable, str(work / 'tools' / name)],
                                cwd=work, capture_output=True)
        if result.returncode == 0:
            failed.append(name)

    if failed:
        for name in failed:
            emit(f'::error::{name} 在扫描根失效时仍然报「通过」——恒绿，判据不看任何东西。'
                 '加一条「扫到 0 个文件就报错」的下限。', file=sys.stderr)
        return 1

    emit(f'空扫描自检通过：{len(SOURCE_DEPENDENT)} 个依赖源码的守卫在扫描根失效时都会报错')
    return 0


if __name__ == "__main__":
    sys.exit(main())
