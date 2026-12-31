# 对照工坊 / Compare Studio

面向 TOS 7 的原生文件夹、文本和图片比较工具。原生 Deb 内含 Go 服务和 Vue 页面，无需 Docker、外部端口或单独账号。0.1.1 为 Beta 版。

[下载双架构安装包及 SHA-256 校验清单](https://github.com/LuYifei2011/tos-compare-studio/releases/tag/v0.1.1) · [0.1.0 操作截图与本地验收记录](https://github.com/LuYifei2011/tos-compare-studio/tree/v0.1.0/validation/0.1.0) · [隐私说明](PRIVACY.md)

## 安装与使用

在 TOS 应用中心手动安装与设备匹配的 compare-studio_0.1.1_amd64.deb（x86-64）或 compare-studio_0.1.1_arm64.deb（ARM64）。启用后从 TOS 桌面打开。使用当前登录会话，需要相应共享目录的读取权限，复制还需要目标写入权限。

1. 在「文件夹比较」选择或输入两个 NAS 路径，选择比较规则后开始。按区分大小写的相对路径递归配对。快速比较仅检查大小和修改时间，大小与时间吻合仍为「待校验」。内容比较对可能相同的文件计算 SHA-256，大小不同可以直接判断不同。
2. 选择状态筛选结果，按列排序或搜索路径。导出按钮将筛选后的全部结果保存为 UTF-8 CSV，含两侧路径、大小、UTC 修改时间。页面显示浏览器本地时间。扫描时停止会丢弃本轮结果。
3. 点击两侧均有的普通文件打开详情，或在「文件比较」中直接选择任意两个文件。图片可切换滑动、并排和像素差异，查看原大或适应窗口。不同尺寸按左上角对齐。像素视图用红色标注可见颜色或透明度变化，单侧区域另标。完全透明像素的隐藏颜色忽略。文件摘要还会反映编码、元数据等字节差异。
4. 文本支持忽略空白、大小写或行尾符，在差异区按 Alt + ↑ / ↓ 跳转。点差异行并选择「采用左侧」，可多选不同段落。其余内容保留右侧，下载 UTF-8 合并副本 merged.txt。更换比较对象前先下载，选择不会写回 NAS。也可以在「文本比较」直接粘贴内容。
5. 在目录结果勾选文件，选择复制方向并预览具体路径。全选只作用于当前页，切换筛选或搜索会清空选择。来源缺失项会在预览中提示跳过。确认后逐项提交，依次补齐缺少的子目录。替换已有文件需额外确认，不能撤销。批次遇错即停，可能已有部分成功或留下新建的子目录。TOS 异步任务需等待完成后再次比较。

本版候选包已在 TOS 7.0.1773（x86_64）通过应用中心手动安装，服务自动启动。从桌面比较两段测试文本成功。选择删除配置卸载后，两处 systemd socket 软链接均已清除。ARM64 尚未在真机验证。

## 快速验证

打开「文本比较」，在两侧分别粘贴“版本 1”和“版本 2”，检查数字差异。再到「文件比较」选择同一张可读取的 PNG 图片作为左右文件，切换到像素差异视图，确认差异像素为零。将右侧换成另一张画面不同的 PNG，拖动滑块查看变化。上述操作无需写入共享目录。

## 边界

- 只访问 TOS 当前用户可见的路径，跳过平台标记的链接和系统目录。每层单个目录最多 20,000 项，两侧累计 100,000 项，超限或目录读取失败时不生成部分清单。空目录只展示单侧差异。类型冲突、相同或嵌套的根目录禁止复制。没有删除、镜像清理或定时同步。
- 文本预览每侧限 1 MiB UTF-8，最多 10 万行，单行最多 65,536 个 UTF-16 代码单元。复杂文本在耗尽差异计算预算后按行号对齐。图片支持静态 PNG、JPEG、GIF 首帧，每张限 8 MiB、1600 万像素和单边 16,384 像素。其他格式或超限文件仍可按摘要比较。
- 每对文件的内容检查和单次复制请求各限 5 分钟，网关可能更短。大文件建议先快速比较。服务最多同时处理四对内容检查，其中带预览的最多一对。检查发生在不同时间，结果不是整个目录的一致性快照。
- 复制前复核类型、大小和可用的修改时间。如果本轮已计算两侧摘要，则覆盖前还会重新读取校验。仅凭元数据无法识别同秒等长替换。平台写入与最后一次检查之间，以及任务入队后，其他客户端仍可修改文件。请先备份并避免并发编辑。
- 生产服务以 compare-studio 非特权账号运行，使用 systemd 提供的 /var/api/compare-studio.sock。静态文件由 TOS 提供。不建立持久化业务目录。详见 [隐私说明](PRIVACY.md) 和 [开发与验收](docs/DEVELOPMENT.md)。

## English quick start

Install the matching AMD64 or ARM64 Deb from TOS 7 App Center and launch Compare Studio from the desktop. Choose two NAS folders, then use Quick for metadata or Contents for SHA-256. Click a matched pair to inspect text or images. You can also compare unrelated files, or paste two texts and download a merged copy. Select files and review the destination before confirming a copy. Replacement is irreversible. Avoid concurrent edits and compare again after queued jobs finish. No files are deleted automatically.

## 来源

本项目基于 TOS App Kit 和本工作区的原生打包工具独立开发，使用 jsdiff 处理序列差异。采用 [MIT 许可证](LICENSE)。[第三方组件](THIRD_PARTY_NOTICES.md) · [立项与贡献](docs/PROJECT.md) · [维护者](https://github.com/LuYifei2011)
