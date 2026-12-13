# 开发与验收

## 本机运行

使用 Node.js 24、Python 3.11+ 和 .go-version 指定的 Go。前端依赖由 package-lock.json 锁定，Go module 使用 tos-app-kit/go v0.4.0。前端 App Kit 的两个 GitHub Release tarball 已锁定完整性。安装依赖前检查下载地址。

```sh
npm ci --allow-remote=all
go mod download
npm run build
npm run dev:server
```

打开 http://127.0.0.1:18947/ 。演示只可绑定回环地址，无需登录，文件为进程内虚拟数据，重启服务即重置。开发期间可以另开终端运行 npm run dev，Vite 将比较 API 转发到该服务。

## 代码和协议

- src/compare.ts 递归比较两侧元数据，按相对路径对齐。列目录失败立即退出。仅单个文件内容检查失败时可展示其余结果，失败的行不能复制。src/FolderResults.vue 处理搜索、排序、分页与 CSV。每页 100 项。
- src/diff.ts 与 DiffView.vue 处理文本对齐、行内标记、差异块选择和本地合并。src/image.ts 与 ImageView.vue 处理浏览器图像解码、对齐和分条像素比较。
- server/app.go 通过当前登录会话验证请求。文件选择使用 App Kit 的 GET /api/files/list 和 GET /api/files/stat。POST /api/inspect 接收 left、right、preview，返回两个文件的大小、时间、SHA-256 和可选的文本或图片预览。Go 服务读取后复核元数据。
- src/CopyDialog.vue 对每项调用 POST /api/copy。fromRoot 和 toRoot 为两侧目录，relative 为区分大小写的相对路径。source 和可空的 target 包含 size、modifiedAt 和可选 sha256。target 存在时必须显式传 overwrite 为真。服务使用 TOS 的 CreateFolder 和 moveFiles 创建缺少的目录及复制文件，按平台返回区分已排队和同步响应，写入请求不自动重试。详见 [TOS 文件 API](https://help.terra-master.com/cn/developer/api/details)。
- 生产环境由 systemd 创建 Unix socket 并传给应用进程。服务不执行特权初始化，不直接浏览存储卷。安装脚本通过 TOS 账号和专用组运行服务并展开 webui.bz2。静态页面由平台提供，生产后端只服务 API。

## 构建与检查

```sh
npm test
go vet ./...
python3 scripts/build-package.py amd64 --release
python3 scripts/build-package.py arm64 --release
python3 scripts/verify-package.py build/*.deb
(cd build && shasum -a 256 *.deb > SHA256SUMS)
```

整包检查读取 Deb 归档、控制脚本、systemd 单元、架构和二进制摘要、前端及许可证。scripts/check-security.py 另需联网访问 npm 和 Go 漏洞库。Linux systemd 生命周期测试只在隔离的 CI runner 执行。

## 可复验场景

1. 打开演示，检查「周报/12月.txt」在快速模式显示待校验，在内容模式显示内容不同。点击「项目说明.md」，选择第一处差异并下载，验证保留右侧未采用的段落。
2. 打开「素材/海岸.png」，拖动分界线，切换并排、100% 和像素差异。检查两张 800 × 450 图中帆船、太阳和倒影的变化。打开「标识.png」，应无差异像素。
3. 选中「交付/验收单.md」向右复制，先取消并确认文件未创建，再确认复制、重新比较。对「周报/12月.txt」反向复制，确认必须另外勾选覆盖。
4. 在真实 TNAS 只用测试目录复验，分别使用有写入权限、只读和无权用户。两个架构各自记录机型、固件、包摘要、应用中心安装、启动、停用、重启、覆盖冲突、跨共享复制、超时、升级与卸载情况。检查卸载后共享文件不受影响。
