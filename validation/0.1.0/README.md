# 0.1.0 Beta 本地验收

2026-12-13，macOS 开发机。以下证据来自发布前的本地构建、内存演示和模拟平台，未在实际设备上安装。本目录的 SHA256SUMS 仅对应本地测试包。下载发布包后请使用 [GitHub Release 附带的 SHA256SUMS](https://github.com/LuYifei2011/tos-compare-studio/releases/download/v0.1.0/SHA256SUMS) 校验。

## 包与运行

| 目标 | 结果 |
| --- | --- |
| AMD64 与 ARM64 | Go 1.27.5 交叉编译。两份 Deb 通过脚本的静态 ELF、前端、许可证、架构、单元文件和安装脚本校验。见 [SHA-256](SHA256SUMS) |
| 官方工具 | 本地隔离 Linux 运行 dpkg-deb --info 和 TOSAppSelfTestingTool_arm64 -c，两份均通过。[输出](package-check.txt) |
| 包内生产二进制 | 无外部网络的 Linux ARM64 容器中分别解包执行。AMD64 由 Docker Desktop 提供兼容运行。UID 65534，通过文件描述符 3 注入 Unix socket，验证无会话 401、非 API 路由 404、模拟会话获取目录与比较文本，正常停止。[输出](linux-check.txt) |
| 自动化测试 | npm test 通过。Node 12 项、Python 8 项、Go 17 个顶层测试含竞态检测通过。go vet ./... 通过 |
| 依赖检查 | 初次检查 Go 1.27.4 有标准库告警，更新至 1.27.5 后重建。npm audit 与 govulncheck 对两架构源码和包内二进制的本轮检查均未报告漏洞。[输出](security-check.txt) |

## Chromium 交互

- [目录结果](folders.png) 显示 12 项。周报/12月.txt 文件长度与修改时间相同，快速比较显示待校验，内容比较识别出不同。检查了搜索、CSV 下载内容、打开文件后返回目录以及切换语言。
- [文本差异](text.png) 支持行内高亮和差异导航。[合并](merge.png) 选用第一处左侧修改，下载结果包含左侧的 48 段和右侧的等待封面设计、44.1 kHz。另验证粘贴文本、忽略空白与大小写。
- 图片使用生成的演示插图。[滑动查看](image.png)、[并排查看](side-by-side.png)、[像素差异](pixels.png) 均在浏览器验证。海岸图为 800 × 450 像素，变动像素 28,383。组件单测另覆盖透明像素及尺寸不同的图片。
- [复制预览](plan.png) 取消时没有写请求。向右复制交付/验收单.md 自动补齐目录，向左替换周报/12月.txt 需要额外确认并携带两侧摘要，复扫后均显示相同。仅操作内存演示。
- 页面检查覆盖 [窄屏](phone.png) 和 [深色主题](dark.png)。TOS 外部移动入口默认关闭。

## 尚待实机验收

按 [操作说明](../../docs/DEVELOPMENT.md) 在真实机型分别验收应用中心安装、账号授权、平台反向代理、跨共享目录写入、排队任务、长请求与卸载。Linux 进程自测没有执行实际 TOS 安装脚本或启动完整 systemd。
