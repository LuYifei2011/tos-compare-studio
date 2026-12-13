# 第三方软件

本应用沿用 LuYifei2011 的 tos-app-template 以及 tos-checksum-tool 的无状态服务、Deb 打包与校验脚本，保留 MIT 许可证。应用图标和比较交互为本项目设计。

| 组件 | 用途 | 许可证 |
| --- | --- | --- |
| TOS App Kit 的 tos-app-core、tos-app-ui-kit、Go module | 浏览器平台接入、Vue 组件、文件服务和后端运行支持 | MIT |
| Vue、@vue/shared、@vue/reactivity、@vue/runtime-core、@vue/runtime-dom | 界面运行时 | MIT |
| diff 8.0.4 (jsdiff) | 文本序列差异 | BSD-3-Clause |
| @lucide/vue | 操作图标 | ISC |
| Go | 运行时与标准库 | BSD-3-Clause |
| golang.org/x/sys | 系统调用 | BSD-3-Clause |

包内 licenses/ 目录包含所用组件和 Go 工具链的许可证。Vite、TypeScript、vue-tsc 等开发工具不随安装包部署。
