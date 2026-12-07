# 留在 Go，不重写为 Rust

- **Status**: accepted
- **Date**: 2026-12-07

## Context

BUCTNet-Login 是一个校园网命令行登录 + keepalive 工具，发布为单静态二进制，构建矩阵包含 linux/amd64、linux/arm64、darwin/amd64、darwin/arm64、windows/amd64、linux/mipsle（MT7621 等路由器）与 linux/mips64le（老龙芯）。

2026-12-07 做了一次以一手来源为准的 Rust 重写可行性调研（见 [`.scratch/rust-rewrite/research.md`](../../.scratch/rust-rewrite/research.md)），关键事实：

- 4 个 MIPS target 均为 Rust **Tier 3**：没有预编译 std，`rustup target add` 直接失败；必须 nightly + `-Z build-std` + 交叉 C 工具链。
- **MIPS 上的 TLS 没有被证实**：`aws-lc-rs` 官方平台表没有 MIPS；`ring` 只有“mipsel 可编译”的 issue 级证据、没有正式支持声明；已有的 Rust srun 客户端在 MIPS 产物上直接关闭 TLS。而本项目的核心行为是 HTTPS 登录。
- GoReleaser 的 Rust builder 与 cargo-dist 都不直接支持 MIPS，需要自建发布流水线；darwin / windows-msvc 也不再能由一台 Linux 主机直接交叉产出。
- 唯一明显收益是体积：Go 产物约 10–11MB，Rust x86_64-musl 约 2.1MB、mipsel 无 TLS 约 0.79MB。

本次决策要解决的问题是 A（离线误报与 keepalive 可靠性）与 B（代码结构可维护性），不是体积；交付形态要求保持单文件、静态链接、无运行时依赖。

## Decision

继续使用 Go，不做语言级重写。A 与 B 通过 Go 内部的局部深化（deepening）解决：把网关结局分类收敛到一个 seam，把 keepalive 状态机收成一个可测试的 supervisor。具体的 module 形态由后续决策与 ADR 记录。

## Considered Options

- **全量重写为 Rust**：拒绝。MIPS 是 Tier 3，且 MIPS 上的 TLS 路径未证实；单静态二进制需要 nightly、build-std 与交叉工具链；维护预算为“中等”，但收益只有体积。
- **放弃 MIPS、仅在桌面平台重写**：拒绝。MIPS 路由器是本项目相对同类工具的差异点，用户明确要求保留 mipsle。
- **继续 Go + 局部重构**：选中。

## Consequences

- 交付链保持“一个 Linux runner / 一条 `make` 出全部目标”，依赖面维持在 20 余个 Go module。
- 体积维持 10–11MB 量级；路由器闪存占用高于 Rust，但 128–256MB RAM 的设备均可容纳。
- TLS 继续由 Go 标准库 `crypto/tls` 提供，无第三方加密后端在 MIPS 上的兼容风险。

## Revisit triggers

满足任一条件时重新评估本决策：

1. `mipsle` 不再必须支持；或
2. 有可复现证据表明 rustls + 某个 provider 在 `mipsel` / `mips64el` 上能稳定完成 TLS 握手并长期运行，**且**体积或资源成为硬约束；或
3. Go 生态无法解决某个具体问题（例如某平台不再被 Go 支持）。
