# 对照工坊

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

TOS NAS 用户。首版以手动核查备份和项目目录为主要使用场景。

## Product Purpose

在 TOS 桌面中按当前用户权限检查两组文件，看到对应路径、内容和文本行的差异，再决定是否向另一侧复制。

## Operating Context

TOS 7 桌面、原生 Deb、Vue 和 Go。开发演示使用内存文件，真实设备和账户的验收独立记录。

## Product Principles

- 仅凭大小和时间无法确认内容相同。
- 比较本身只读，复制由用户选择方向和文件并确认。
- 权限不足或扫描失败时保留错误信息，避免把不可见的目录当作空目录。
