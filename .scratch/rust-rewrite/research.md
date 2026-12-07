# Rust 重写可行性：一手来源事实核查

- 调查日期：2026-12-07（UTC）
- 被调查仓库：`/home/w0n9/srun`（Go 1.26，`go.mod` 声明 `go 1.26.0`；本机 Go 1.27.3）
- Rust 版本基线：本机 `rustc 1.98.1 (48a229cea 2026-09-01)`；`rustup check` 显示当前 stable 可升级到 `1.100.1 (20ddd0171 2026-11-25)`；doc.rust-lang.org 文档页标注 std `1.100.1`。下文“stable”指 2026-12 的 1.100.1；涉及 target list/rustup 行为的实测均在本机 1.98.1 上完成。
- 核查 crate 版本（2026-12-07 查得）：`rustls 0.23.48`、`ring 0.17.14`、`reqwest 0.13.5`（实测用 0.12.28）、`ureq 3.6.0`、`aws-lc-rs 1.19.0`、`openssl 0.10.82`、`openssl-src 400.0.3`、`clap 4.6.10`、`tracing 0.1.44`、`crossterm 0.29.0`、`signal-hook 0.4.6`、`fs2 0.4.3`、`rpassword 7.5.5`。
- 标注约定：【实测】= 本次在本机跑出的结果；【引用】= 官方文档/源码/issue 的一手陈述；【第三方实测】= 他人仓库/发布物，可核对但非官方。

---

## 1. 事实摘要

### 1.1 平台支持矩阵

| 目标（Go 名 → Rust triple） | 官方 Tier | 预编译 std | 官方构建/链接要求 | 结论 |
|---|---|---|---|---|
| linux/mipsle → `mipsel-unknown-linux-musl` | **Tier 3** | **无** | 从源码构建 std；需 mipsel musl C 工具链；官方不构建、不测试 | 可构建但非开箱；见 Q1/Q4 |
| linux/mipsle（gnu 变体）→ `mipsel-unknown-linux-gnu` | **Tier 3** | **无** | 需 `gcc-mipsel-linux-gnu`、`libc6-dev-mipsel-cross` | 同上 |
| linux/mips64le → `mips64el-unknown-linux-muslabi64` | **Tier 3** | **无** | 从源码构建 std；需 mips64el musl C 工具链 | 可构建但非开箱 |
| linux/mips64le（gnu 变体）→ `mips64el-unknown-linux-gnuabi64` | **Tier 3** | **无** | 需 mips64el GNU 交叉工具链 | 同上 |
| （题目里的 `mips64el-unknown-linux-musl`） | **不存在** | — | rustc 无此 target spec | 正确名字是 `mips64el-unknown-linux-muslabi64`【实测】 |
| linux/amd64 → `x86_64-unknown-linux-gnu` | Tier 1（含 host tools） | 有 | 无需额外 | 开箱 |
| linux/arm64 → `aarch64-unknown-linux-gnu` | Tier 1（含 host tools） | 有 | 无需额外 | 开箱 |
| linux/amd64/arm64 musl → `x86_64-unknown-linux-musl` / `aarch64-unknown-linux-musl` | Tier 2（含 host tools） | 有 | 需 musl 链接器/musl-gcc | 可用 |
| darwin/amd64 → `x86_64-apple-darwin` | Tier 2（含 host tools） | 有 | 生成 Mach-O 需 Apple SDK/兼容链接器 | 从 Linux 交叉非开箱 |
| darwin/arm64 → `aarch64-apple-darwin` | Tier 1（含 host tools） | 有 | 同上 | 从 Linux 交叉非开箱 |
| windows/amd64 → `x86_64-pc-windows-msvc` | Tier 1（含 host tools） | 有 | 从 Linux 交叉需 MSVC 兼容链接器（如 xwin） | 从 Linux 交叉非开箱 |
| windows/amd64（替代）→ `x86_64-pc-windows-gnu` | Tier 1（含 host tools） | 有 | GNU 交叉链接器 | 可用 |

矩阵出处：
- Tier 列表与 Tier 3 定义（“Official builds are not available”“may or may not work”）：[Platform Support](https://doc.rust-lang.org/rustc/platform-support.html)
- Tier 1/2 具体归属：同上页面；本次解析结果见 Q1。
- MIPS target 文档（Tier 3）：[`mipsel-unknown-linux-gnu.md`](https://github.com/rust-lang/rust/blob/master/src/doc/rustc/src/platform-support/mipsel-unknown-linux-gnu.md)、[`mips64-unknown-linux-muslabi64.md`](https://github.com/rust-lang/rust/blob/master/src/doc/rustc/src/platform-support/mips64-unknown-linux-muslabi64.md)、[`mips64-openwrt-linux-musl.md`](https://github.com/rust-lang/rust/blob/master/src/doc/rustc/src/platform-support/mips64-openwrt-linux-musl.md)
- MIPS 降级决定：[compiler-team#648](https://github.com/rust-lang/compiler-team/issues/648)、[rust#113274](https://github.com/rust-lang/rust/pull/113274)、[rust#115238](https://github.com/rust-lang/rust/pull/115238)、[rust#116503](https://github.com/rust-lang/rust/pull/116503)

### 1.2 硬阻塞清单（按“是否可能直接导致无法交付”排序）

1. **MIPS 没有预编译 std（Tier 3）** —— 不是“能不能编译”的问题，而是每个 MIPS 产物都必须走 nightly + `-Z build-std` + 交叉 C 工具链；`rustup target add` 直接拒绝。这是确定的、不可绕过的交付成本。【实测 + 引用】
2. **MIPS 上的 TLS provider 不是开箱路径** —— `aws-lc-rs`/AWS-LC 的官方平台列表没有 MIPS；`rustls`/`reqwest`/`ureq` 的默认特性组合可能选中它。可行替代是 `ring`（有 mipsel 编译成功的一手 issue，但无正式支持声明）或 OpenSSL（`openssl-src` 有 MIPS 映射）。TLS 能否在目标设备上稳定工作，本次**未能实测**，且存在互相矛盾的证据（见第 5 节）。
3. **MIPS rustc 的代码生成可靠性** —— MIPS 正是因为 LLVM isel 问题在 2023 年被降为 Tier 3；2025 年又从 CI 的 LLVM 平台中移除；仍有 open 的 32 位 MIPS 误编译 issue。即使能链接，也存在“编出错误二进制”的风险。【引用】
4. **musl 静态链接的 crt/unwind 细节** —— cross 的官方 CI 对 MIPS musl 目标实际是失败的（`crt1.o` 缺失、`compiler_builtins` 与 `libgcc` 重定义、`-lunwind`），需要用 `+crt-static`、`link-self-contained=no`、mips64 的 `+soft-float` 等非常规 flag 绕过。【引用 + 第三方实测】
5. **发布工具链没有 MIPS** —— GoReleaser 的 Rust builder 默认 `cargo-zigbuild` 且对每个 target 执行 `rustup target add`（MIPS 会失败）；cargo-dist 的官方 target 列表不含 MIPS。需要自建 CI 或“先构建再打包”。【引用】

> 说明：以上是“交付影响”清单，不是“该不该重写”的结论。第 4 节给出同一批事实的风险排序。

---

## 2. 逐题 Q&A

### Q1. 三层支持状态与弃用风险

**目标清单与 Tier【引用 + 实测】**

本机 `rustc --print target-list`（1.98.1）中存在：
`mipsel-unknown-linux-gnu`、`mipsel-unknown-linux-musl`、`mipsel-unknown-linux-uclibc`、`mips64el-unknown-linux-gnuabi64`、`mips64el-unknown-linux-muslabi64`、`mips64-openwrt-linux-musl`。

**不存在** `mips64el-unknown-linux-musl`。实测：

```
error: error loading target specification: could not find specification for target "mips64el-unknown-linux-musl"
  = help: run `rustc --print target-list` for a list of built-in targets
```

**Tier 归属【引用】**：官方 Platform Support 页把下列 MIPS 全部列在 **Tier 3**，且 std 列为 `✓`：
`mips-unknown-linux-gnu`、`mips-unknown-linux-musl`、`mips64-unknown-linux-gnuabi64`、`mips64-unknown-linux-muslabi64`、`mips64el-unknown-linux-gnuabi64`、`mips64el-unknown-linux-muslabi64`、`mipsel-unknown-linux-gnu`、`mipsel-unknown-linux-musl`。

Tier 3 的原文含义：

> “Tier 3 targets are those which the Rust codebase has support for, but which the Rust project does not build or test automatically, so they may or may not work. **Official builds are not available.**”

非 MIPS 目标（同页解析）：
- Tier 1（含 host tools）：`x86_64-unknown-linux-gnu`、`aarch64-unknown-linux-gnu`、`aarch64-apple-darwin`、`x86_64-pc-windows-msvc`、`aarch64-pc-windows-msvc`、`x86_64-pc-windows-gnu`。
- Tier 2（含 host tools）：`x86_64-unknown-linux-musl`、`aarch64-unknown-linux-musl`、`x86_64-apple-darwin`。
- `x86_64-apple-darwin` 是 Tier 2（不是 Tier 1），`aarch64-apple-darwin` 是 Tier 1；这一点容易记错。

**预编译 std 实测【实测】**：

```
$ rustup target add mipsel-unknown-linux-musl
error: toolchain 'stable-x86_64-unknown-linux-gnu' has no prebuilt artifacts available for target 'mipsel-unknown-linux-musl'
note: this may happen to a low-tier target as per https://doc.rust-lang.org/nightly/rustc/platform-support.html

$ rustup target add mipsel-unknown-linux-gnu
error: ... has no prebuilt artifacts available for target 'mipsel-unknown-linux-gnu'

$ rustup target add mips64el-unknown-linux-muslabi64
error: ... has no prebuilt artifacts available for target 'mips64el-unknown-linux-muslabi64'
```

`rustup target list` 中不含任何 mips/mipsel/mips64el 条目（仅 116 个目标）。

**musl / gnu 的具体要求【引用】**
- `mipsel-unknown-linux-gnu` 的官方 target 文档写明：交叉编译需安装 `gcc-mipsel-linux-gnu` 与 `g++-mipsel-linux-gnu`；并明确 “Rust does not ship pre-compiled artifacts for this target. To compile for this target, you will need to build Rust with the target enabled.” —— [mipsel-unknown-linux-gnu.md](https://github.com/rust-lang/rust/blob/master/src/doc/rustc/src/platform-support/mipsel-unknown-linux-gnu.md)
- `mips64-unknown-linux-muslabi64` 文档写明：需要 `mips64-linux-musl-gcc/g++/ar`，并通过 `bootstrap.toml` 指定 `cc/cxx/ar/linker`；同样不提供预编译产物。—— [mips64-unknown-linux-muslabi64.md](https://github.com/rust-lang/rust/blob/master/src/doc/rustc/src/platform-support/mips64-unknown-linux-muslabi64.md)
- `mips64-openwrt-linux-musl` 是另一个独立 target，文档明确 “built exclusively within the OpenWrt build system via the `rust-lang` HOST package”“There is no support for `std`”（只支持 no_std/alloc）。这与 OpenWrt 的打包方式一致（见 Q4/Q10）。—— [mips64-openwrt-linux-musl.md](https://github.com/rust-lang/rust/blob/master/src/doc/rustc/src/platform-support/mips64-openwrt-linux-musl.md)

**降级/移除公告**
- 2023-07：compiler-team MCP “Drop MIPS to tier 3”，理由是 MIPS 的 LLVM isel 问题导致 CI 构建失败，且无人维护。[compiler-team#648](https://github.com/rust-lang/compiler-team/issues/648)
- 2023-07-04：PR “Remove `mips*-unknown-linux-gnu*` builders” 合并（[#113274](https://github.com/rust-lang/rust/pull/113274)）。
- 2023-08/10：PR “Formally demote tier 2 MIPS targets to tier 3” 合并（[#115238](https://github.com/rust-lang/rust/pull/115238)）；文档更新见 [#116503](https://github.com/rust-lang/rust/pull/116503)（并补进 1.72 release notes）。
- 2025-08：PR “Remove MIPS targets from CI LLVM platforms” 合并（[#145703](https://github.com/rust-lang/rust/pull/145703)），理由：“All of these were demoted to tier 3 a while ago and we aren't building LLVM for them anymore.”
- **未找到**“移除 MIPS target”的正式公告/PR。截至本机 1.98.1 与 stable 文档 1.100.1，这些 target 仍在 target list 中，仍是 Tier 3。弃用风险是“长期不维护 + 无 CI”，不是“已宣布删除”。

**已知 MIPS 编译器缺陷/问题（一手 issue）**
- [#104985](https://github.com/rust-lang/rust/issues/104985)（open）：32-bit MIPS target emits 64-bit instructions。
- [#112313](https://github.com/rust-lang/rust/issues/112313)（open）：mipsel 在 `-C instrument-coverage` 下链接失败（`__sync_fetch_and_add_8`）。
- [#120655](https://github.com/rust-lang/rust/issues/120655)（open）：静态 `mips-unknown-linux-musl` 仍要求 `-lunwind`。
- [#80693](https://github.com/rust-lang/rust/issues/80693)（closed）：`mips*-unknown-linux-musl` 未按预期静态链接。
- [#57820](https://github.com/rust-lang/rust/issues/57820)（closed）：musl MIPS 目标用 `mips-linux-gnu-gcc` 链接失败。

### Q2. TLS 栈在 32 位 MIPS / MIPS64 上能否工作

**结论先行**：`aws-lc-rs` 明确不支持 MIPS；`ring` 的源码里有 MIPS 的通用 C 回退路径，且有 “mipsel-unknown-linux-musl 能编译” 的一手 issue，但没有正式平台支持声明；`rustls` 还有其他可插拔 provider；OpenSSL 路线有官方 target 映射。**“能编译”与“在设备上稳定完成 TLS 握手”是两件事，后者本次未能实测。**

#### rustls 的 provider 结构【引用】
- rustls README：rustls 本身平台无关，但需要 `crypto::CryptoProvider`；当前维护两个 first-party provider：`rustls-aws-lc-rs`（功能全、性能好，但“can be harder to build on some platforms”）和 `rustls-ring`（“easier to build on a variety of platforms”，功能较少）。—— [rustls README](https://github.com/rustls/rustls/blob/main/README.md)
- README 还写明 “From 0.24, users must explicitly provide a crypto provider when constructing `ClientConfig` or `ServerConfig`”。但 2026-12-07 docs.rs 的最新版仍是 **0.23.48**，0.23 通过 feature 选择 provider。
- 第三方 provider 列表（官方 `PROVIDERS.md`）：`rustls-openssl`、`rustls-pure`、`rustls-rustcrypto`、`rustls-mbedtls-provider`、`rustls-wolfcrypt-provider` 等，并声明“These projects have not been evaluated by the Rustls maintainers”。—— [PROVIDERS.md](https://github.com/rustls/rustls/blob/main/PROVIDERS.md)

#### ring（rustls 默认 provider 之一）
- 版本：`ring 0.17.14`（docs.rs/crates.io）。
- **没有 MIPS 汇编后端**：`ASM_TARGETS` 只包含 aarch64/arm/x86/x86_64 的 Linux/BSD/Apple/Windows 组合，没有 MIPS。—— [build/build/core.rs](https://github.com/briansmith/ring/blob/main/build/build/core.rs)
- **有 MIPS 的通用 C 回退**：`include/ring-core/target.h` 在 32 位分支里显式处理 `__MIPSEL__` / `__MIPSEB__`；64 位走 `__LP64__`；否则 `#error "Unknown target CPU"`。此点在 crates.io 发布源 `ring-0.17.14` 的 `target.h:50` 中复核过（不只是 git main）。—— [include/ring-core/target.h](https://github.com/briansmith/ring/blob/main/include/ring-core/target.h)
- 一手 issue 证据：
  - [#1866](https://github.com/briansmith/ring/issues/1866)（2023-12，closed）：“Testing with ring v0.17.7, compiling for `mipsel-` works fine (e.g. `mipsel-unknown-linux-musl`), however compiling for `mips-` ... returns ... `#error "Unknown target CPU"`”。即 **mipsel（小端 32 位）可编译**；大端 `mips-` 当时不行。
  - [#1277](https://github.com/briansmith/ring/issues/1277)（closed）：“The following command is working: `cross build --target mipsel-unknown-linux-musl`”。
  - [#1894](https://github.com/briansmith/ring/issues/1894) / [#1859](https://github.com/briansmith/ring/pull/1859)：加入 32 位大端 MIPS（“Now that ring has generic fallback code, we can compile it for new targets by allowing them through target.h checks”）。
  - [#2379](https://github.com/briansmith/ring/issues/2379)（2025-02，closed）：为 `target.h` 补 MIPS64 定义。
- 限制：ring README 自称 “An experiment”，没有 “Supported Platforms” 列表；`BUILDING.md` 只说需要 C 工具链，汇编只针对 ARM/Aarch64/i686/x86-64，其他架构走 C。—— [BUILDING.md](https://github.com/briansmith/ring/blob/main/BUILDING.md)
- **版本敏感性**：MIPS64 的 `target.h` 支持直到 2025-02 才补上（#2379）；旧 ring 在 mips64el 上会失败。必须锁定支持 MIPS 的版本（本次用 0.17.14）。

#### aws-lc-rs / AWS-LC
- 版本 `aws-lc-rs 1.19.0`。
- 官方 FAQ：“If your target platform is supported by both AWS-LC and the Rust compiler (with std support), then aws-lc-rs should work out of the box... The only build requirement is a C/C++ compiler.”，并链接 AWS-LC 的平台支持表。—— [aws-lc-rs FAQ](https://aws.github.io/aws-lc-rs/faq.html)
- AWS-LC 官方 README 的平台表：
  - Supported Platforms（CI 主动测试）：Linux `aarch64, ppc, ppc64, ppc64le, x86-64`；Android aarch64；iOS aarch64；macOS aarch64/x86-64。
  - Other platforms：Linux `arm32, loongarch64, risc-v64, s390x, x86`；Windows aarch64；等。
  - **完全没有 MIPS。**—— [aws-lc README, Platform Support](https://github.com/aws/aws-lc/blob/main/README.md)
- 因此 **aws-lc-rs 不能用于 MIPS**。注意：`ureq 3.6` 的默认 `rustls` feature 会启用 `_aws-lc-rs`（见 Q3），这会直接把 MIPS 构建堵死。

#### 其他 rustls provider
- `rustls-pure 0.15.6`：crate 描述为 “A pure-Rust crypto provider for rustls: **TLS 1.3 only**, post-quantum X25519MLKEM768, RustCrypto primitives **with no C or assembly**”。理论上最适合 MIPS，但只支持 TLS 1.3，且未在 MIPS 上实测。—— [crates.io/rustls-pure](https://crates.io/crates/rustls-pure)
- `rustls-rustcrypto`：crates.io 无 stable 版本，仓库标注 experimental。—— [RustCrypto/rustls-rustcrypto](https://github.com/RustCrypto/rustls-rustcrypto)
- `rustls-openssl`：用 OpenSSL 实现 provider，但被 rustls 官方列为 “not evaluated”。—— [tofay/rustls-openssl](https://github.com/tofay/rustls-openssl)
- `rustls-ccm`、`rustls-mbedtls-provider`、`rustls-wolfcrypt-provider` 等：面向特定算法/后端，未提供 MIPS 支持声明。

#### 退路：openssl-sys + 交叉编译静态 OpenSSL
- `openssl-src 400.0.3` 的 `src/lib.rs` 对 MIPS 有明确的 Configure target 映射：
  - `mipsel-unknown-linux-musl` / `mipsel-unknown-linux-gnu` / `mips-*` → `linux-mips32`
  - `mips64el-unknown-linux-muslabi64` / `mips64el-unknown-linux-gnuabi64` / `mips64-*` / `mips64-openwrt-linux-musl` → `linux64-mips64`
  —— [openssl-src-rs src/lib.rs](https://github.com/alexcrichton/openssl-src-rs/blob/main/src/lib.rs)
- OpenSSL 自身 `Configurations/10-main.conf` 确实定义了 `linux-mips32`、`linux-mips64`、`linux64-mips64`，并设置 `asm_arch => 'mips32'/'mips64'`。—— [OpenSSL 10-main.conf](https://github.com/openssl/openssl/blob/master/Configurations/10-main.conf)
- 静态链接注意：
  - `openssl-src` 会调用 `./Configure`，交叉时通过 `CC`/`AR`/`RANLIB` 传工具链；需要 MIPS 的 musl 交叉 C 编译器与 sysroot。
  - 要得到单静态二进制，需要 `no-shared`（openssl-src 默认会按 `OPENSSL_STATIC`/target 决定）；musl 下还需 `-C target-feature=+crt-static` 与正确的 crt 对象。
- **OpenWrt 系统 libopenssl 的静态可行性**：OpenWrt 的 `package/libs/openssl/Makefile` 写的是 `OPENSSL_OPTIONS:= shared no-tests`，即只构建 **shared** 库。—— [OpenWrt openssl Makefile](https://github.com/openwrt/openwrt/blob/main/package/libs/openssl/Makefile)
  - 因此“直接静态链接 OpenWrt 的 libopenssl”**不可行**（默认无 `.a`）；只能动态链接（违背单静态二进制目标），或自己用 `openssl-src` 从源码构建静态库。
  - 动态链接还需要在设备上带 `libopenssl`，并处理 ABI/版本匹配。

**本节结论（事实层面）**
- `aws-lc-rs`：**不支持 MIPS**（官方平台表无 MIPS）。
- `ring`：**mipsel 有可编译的一手报告**；mips64el 依赖 2025 年后的 ring 版本；无正式支持声明。
- 其他 provider：`rustls-pure`（纯 Rust、TLS1.3-only）是理论退路，未实测；`rustls-openssl` 等价于 OpenSSL 路线。
- OpenSSL：**有官方 MIPS target 映射**，是唯一有明确“官方支持”的 TLS 退路；代价是交叉构建静态 OpenSSL 和更大的二进制。

### Q3. HTTP 客户端选型可达性

**reqwest（+hyper+tokio）**
- 当前最新 `reqwest 0.13.5`；本次实测用的是 `0.12.28`（`Cargo.lock`）。
- `reqwest::blocking` 的官方文档：blocking Client “will block the current thread to execute, instead of returning futures that need to be executed on a runtime”；同时“must not be executed within an async runtime, or it will panic when attempting to block”。—— [docs.rs/reqwest/blocking](https://docs.rs/reqwest/latest/reqwest/blocking/index.html)
- **即使只用 blocking，reqwest 仍会引入 tokio**：本次 `cargo build --target x86_64-unknown-linux-musl` 的编译日志中出现了 `tokio`/`hyper`/`hyper-util`/`tower`，`Cargo.lock` 也有 `tokio`。这是“异步运行时是否必要”的关键事实：reqwest 的 blocking 只是对 async 客户端的同步封装，不是去 tokio 化。
- reqwest 0.12 的 `rustls-tls` feature 在本次解析中选择了 **ring 0.17.14**（不是 aws-lc-rs），这对 MIPS 有利；但 reqwest 0.13 / rustls 未来版本的默认 provider 需要显式确认。

**ureq（阻塞）**
- 当前 `ureq 3.6.0`；纯阻塞、无 tokio（本次 `cargo tree` 的 88 个唯一依赖中没有 tokio/hyper）。
- **默认 TLS 是 aws-lc-rs**：`ureq` 的 `Cargo.toml` 中 `rustls = ["rustls-no-provider", "_aws-lc-rs", "rustls-webpki-roots"]`，`_aws-lc-rs = ["rustls?/aws-lc-rs"]`。这在 MIPS 上不可用（见 Q2）。要绕开需 `default-features = false` + `rustls-no-provider` + 自选 provider（如 ring）或改用 `native-tls`/OpenSSL。—— [ureq Cargo.toml](https://github.com/algesten/ureq/blob/main/Cargo.toml)
- ureq 的阻塞 API 与当前 Go 代码的“顺序登录/探测”模型最接近；没有 runtime 负担。

**hyper/tokio 在 MIPS 上**
- `mio` README 的 “Currently supported platforms” 只列操作系统（Linux 等），没有架构限制；Linux 走 epoll。没有找到 MIPS 专属的“不支持”声明，但也**没有 MIPS CI 矩阵**。—— [mio README](https://github.com/tokio-rs/mio/blob/master/README.md)
- 结论：tokio/mio 本身没有已知的 MIPS 架构阻塞；真正的阻塞在 std（Tier 3）和 TLS provider。

**“异步运行时是否是不必要负担”**
- 事实：当前程序是顺序的登录/探测循环（`core`/`utils` 中没有并发请求）；ureq 的依赖树 88 个唯一 crate，reqwest 全功能树 135 个（见 Q8）。
- reqwest blocking 仍编译 tokio；如果目标是“最小依赖 + 无 runtime”，ureq（配 ring/OpenSSL）是更贴近现状的形态。这是事实对比，不是选型结论。

### Q4. 交叉编译工具链现实路径

**rustup 预编译 std 是否够？**
- 非 MIPS：std 有预编译；但“够”只到 std，链接仍需目标链接器：musl 要 musl-gcc，darwin 要 Apple SDK/兼容链接器，windows-msvc 要 MSVC/xwin。
- MIPS：**不够**。`rustup target add` 直接失败（Q1 实测）；必须 `-Z build-std`（nightly 或 `RUSTC_BOOTSTRAP=1`）+ 交叉 C 工具链。

**cross（Docker 镜像）**
- `cross` 的 `targets.toml`：
  - `mips-unknown-linux-gnu`、`mipsel-unknown-linux-gnu`、`mips64-unknown-linux-gnuabi64`、`mips64el-unknown-linux-gnuabi64`：`build-std = true`，启用。
  - `mips-unknown-linux-musl`、`mipsel-unknown-linux-musl`、`mips64-unknown-linux-muslabi64`、`mips64el-unknown-linux-muslabi64`：`disabled = true`，注释指向 [cross#1422](https://github.com/cross-rs/cross/issues/1422)。
  —— [cross targets.toml](https://github.com/cross-rs/cross/blob/main/targets.toml)
- cross#1422（2024-01 创建，仍 open）记录的实际失败：
  - `mipsel-unknown-linux-musl`：链接时 `compiler_builtins` 与 `libgcc.a` 的 `__eqsf2/__nesf2/__divdi3...` 多重定义。
  - `mips64el-unknown-linux-muslabi64` / `mips64-unknown-linux-muslabi64`：`crt1.o`、`crti.o`、`crtbegin.o`、`crtend.o`、`crtn.o` 找不到。
  —— [cross#1422](https://github.com/cross-rs/cross/issues/1422)
- **但**第三方项目 `0xha0/srun-rust` 的 release workflow（2026）用 `cross +nightly build --target ... -Z build-std=std,panic_abort`，并设置 `RUSTFLAGS=-C target-feature=+crt-static -C link-self-contained=no`（mips64 另加 `+soft-float`），发布了 `mipsel-unknown-linux-musl`、`mips-unknown-linux-musl`、`mips64el-unknown-linux-muslabi64`、`mips64-unknown-linux-muslabi64` 的静态包。—— [release.yml](https://github.com/0xha0/srun-rust/blob/main/.github/workflows/release.yml)
  - 这说明 cross 的 Docker 镜像 + nightly + 特殊 flag **可以**产出这些目标的二进制；cross 官方只是不在 CI 里保证（disabled）。
  - 该项目的 mips64 目标需要 `+soft-float`，以匹配其 cross 镜像中的 soft-float musl。

**cargo-zigbuild + zig**
- cargo-zigbuild README 仍要求先 `rustup target add`（“Install Rust target via rustup, for example `rustup target add aarch64-unknown-linux-gnu`”）。—— [cargo-zigbuild README](https://github.com/rust-cross/cargo-zigbuild/blob/main/README.md)
- 因此对 Tier 3 MIPS，cargo-zigbuild 不能替代 `build-std`；README 也没有 MIPS target 的说明。Zig 对 MIPS 的 libc/链接支持本次未能实测（本机无 zig，下载受限）。
- 结论：**不是 MIPS 的省事路径**；最多用于非 MIPS 的 glibc/macOS 交叉。

**OpenWrt SDK/toolchain**
- OpenWrt `packages` feed 的 `lang/rust`：
  - `PKG_VERSION:=1.96.1`，`PKG_HOST_ONLY:=1`（rustc 作为 host 工具）。
  - `HOST_CONFIGURE_ARGS` 用 `--build=<host> --target=<target>,<host>`，即同时构建目标架构的 rustc 与 rust-std。
  - `rust-values.mk` 的 `RUST_ARCH_DEPENDS` 明确包含 **mips、mips64、mips64el、mipsel**（以及 aarch64/arm/i386/loongarch64/powerpc/riscv64/x86_64）。
  - 对 mips64 使用专门的 `mips64-openwrt-linux-musl` target；其他架构把 `openwrt` 替换为 `unknown`（例如 `mipsel-openwrt-linux-musl` → `mipsel-unknown-linux-musl`）。
  - 默认 `CARGO_RUSTFLAGS+=-Ctarget-feature=-crt-static`，即 OpenWrt 包默认**动态**链接 musl；要静态需自己覆盖。
  —— [OpenWrt rust Makefile](https://github.com/openwrt/packages/blob/master/lang/rust/Makefile)、[rust-values.mk](https://github.com/openwrt/packages/blob/master/lang/rust/rust-values.mk)
- 这是**最成熟的 MIPS Rust 路径**：OpenWrt 自己在构建 rustc/rust-std 并支持这些 ARCH。代价是要用 OpenWrt SDK/完整构建树，且默认产物是动态链接。

**GitHub Actions ubuntu-latest 能否复现 Makefile 的 6 个目标？**
- Go：可以。本次在本机用 `make all` 一次构建出全部 6 个目标（见 Q7）；Go 的交叉编译只需要 Go 工具链，不需要目标 C 工具链。
- Rust：**一个 ubuntu-latest 不够**：
  - linux gnu/musl：可以（rustup std + musl 链接器）。
  - windows：`x86_64-pc-windows-gnu` 可以；`x86_64-pc-windows-msvc` 需要 MSVC 兼容链接器（如 xwin）或 Windows runner。
  - darwin：需要 macOS runner 或 Apple SDK/zig 兼容链接；Rust 的 Apple target 文档只说 “distributed through rustup, and otherwise require no special configuration”，没有承诺从 Linux 生成 Mach-O。—— [apple-darwin.md](https://github.com/rust-lang/rust/blob/master/src/doc/rustc/src/platform-support/apple-darwin.md)
  - MIPS：需要 nightly + `-Z build-std` + cross/Docker + 特殊 RUSTFLAGS，且 cross 官方 CI 对这些 musl 目标是 disabled。

**每个目标“最省事可行路径”（基于以上事实）**

| 目标 | 最省事路径 | 备注 |
|---|---|---|
| linux/amd64、linux/arm64 | `rustup target add` + cargo | 开箱 |
| linux/amd64/arm64 musl | rustup musl std + musl-gcc（或 cross） | 开箱度次之 |
| darwin/amd64、darwin/arm64 | macOS runner 上原生构建（或 cargo-zigbuild） | Linux 单机不省事 |
| windows/amd64 | Windows runner + MSVC，或 Linux + xwin/cargo-xwin；或 `x86_64-pc-windows-gnu` | msvc 是 Rust 默认 |
| linux/mipsle | OpenWrt SDK（若目标是 OpenWrt）或 `cross +nightly -Z build-std` + musl 工具链 | 需要 crt/unwind/soft-float 处理 |
| linux/mips64le | 同上（`mips64el-unknown-linux-muslabi64`） | 注意 `+soft-float`（若工具链是 soft-float musl） |

### Q5. 发布工具链等价物

**GoReleaser**
- GoReleaser 现在原生支持多语言构建，导航中有 **Rust** builder（以及 Bun/Node.js/Zig/Deno/Python 等）。—— [GoReleaser Rust builder](https://goreleaser.com/customization/builds/rust/)
- Rust builder 的关键行为（官方页面）：
  - `builder: rust`；`targets` 使用 Rust triple；默认 targets 为 `x86_64-unknown-linux-gnu`、`x86_64-apple-darwin`、`x86_64-pc-windows-gnu`、`aarch64-unknown-linux-gnu`、`aarch64-apple-darwin`。
  - 默认 `command: zigbuild`（即 cargo-zigbuild）；可设 `tool: cross`、`command: build`。
  - “GoReleaser will run `rustup target add` for each defined target”，但不会安装 cargo/rustup/zig/cargo-zigbuild。
  - **页面没有提到 MIPS**；由于 MIPS 的 `rustup target add` 会失败，直接列 MIPS triple 不可行，除非预置工具链并找到绕过 rustup add 的方式。
- 替代：GoReleaser 的 “Import pre-built binaries” 可以只做打包/发布（把 MIPS 产物在别的 CI 里构建好），或用 `tool: cross` + `command: build` + 自定义 `flags`（需自行解决 nightly/build-std/rustup add）。

**cargo-dist**
- 官方文档列出的支持 target 只有 8 个：`x86_64-apple-darwin`、`x86_64-pc-windows-msvc`、`x86_64-unknown-linux-gnu`、`aarch64-apple-darwin`、`aarch64-pc-windows-msvc`、`aarch64-unknown-linux-gnu`、`x86_64-unknown-linux-musl`、`aarch64-unknown-linux-musl`。
- **不含任何 MIPS**；文档也没有承诺任意 triple。—— [cargo-dist config reference](https://axodotdev.github.io/cargo-dist/book/reference/config.html)
- 结论：cargo-dist 不适合本项目现有目标矩阵。

**替代方案（基于已有一手事实）**
- 自定义 CI 脚本：`cross +nightly ... -Z build-std`（0xha0 的 release.yml 是现成范例）。
- GoReleaser 只负责 archive/checksum/publish，构建交给自定义 job（“Import pre-built binaries”）。
- 若接受 GNU target，cross 对 gnu MIPS 是启用的（`build-std = true`），比 musl 少一层 crt 问题。

### Q6. 运行时与体积

**体积【实测 + 第三方实测】**
- Go（本仓库 `make all`，`CGO_ENABLED=0`、`-trimpath -ldflags "-w -s"`）：
  - linux/amd64：10,260,640 B
  - linux/mips64le：11,206,816 B
  - linux/mipsle：11,141,311 B
  - darwin/amd64：10,470,944 B
  - darwin/arm64：9,714,418 B
  - windows/amd64：10,615,296 B
- Rust（本次，x86_64-unknown-linux-musl，reqwest 0.12.28 + rustls 0.23.48 + ring，`opt-level=z`、LTO、`codegen-units=1`、`panic=abort`、`strip=true`）：**2,134,760 B**，`file` 识别为 “ELF 64-bit LSB pie executable ... static-pie linked ... stripped”。
- Rust hello（同 profile）：**348,784 B**。
- 第三方 mipsel 实物（0xha0/srun-rust v0.1.0，**无 TLS**）：**790,260 B**，`ELF 32-bit LSB executable, MIPS, MIPS32 rel2, statically linked, stripped`，无 dynamic section。
- **TLS 开启后的 MIPS Rust 体积未实测**；ring 是纯 Rust + C（无 MIPS 汇编），预计在 hello 基础上增加数百 KB 到 1–2 MB 量级（这是推断，不是实测）。若改用静态 OpenSSL，体积会明显更大（未实测）。
- **口径说明**：上述 Rust 2.13MB 探针只实现“一次 HTTPS GET”，没有完整 CLI/配置/日志/密码输入；Go 11MB 是完整 CLI。因此这是“依赖栈量级”对比，不是严格同功能对比。更接近同功能的参照是 0xha0 的完整 srun 客户端 mipsel 版（790KB，但**无 TLS**）；带 TLS 的完整 Rust CLI 体积未实测。

**内存/启动【实测，x86_64，仅作量级参考】**
- Go `BUCTNet-Login_linux_amd64 -h`：3 次中 2 次 `0.00 s / 3932 KB`，1 次 `0.04 s / 4320 KB`（`/usr/bin/time -f "%e s %M KB"`，max RSS）。
- Rust hello：3 次均 `0.00 s / 4384–4448 KB`。
- Rust reqwest probe（做一次 HTTPS GET，网络在 example.com）：`0.62–0.97 s / 1260–1564 KB` —— 时间主要花在网络，不是启动；RSS 反而更低（静态 musl、无 Go runtime）。
- 注意：以上不是 keepalive 常驻场景的 RSS；常驻内存未测。

**32 位路由器（128–256MB RAM）约束**
- 两种实现都能轻松装进 128–256MB；主要差异在**闪存/发布包体积**（Go 11MB vs Rust 0.8–2MB 量级）和**页缓存/启动**。
- 32 位地址空间（用户态 ~2–3GB）对这个小工具不是约束。
- 未在真实 MT7621 / 龙芯设备上测 RSS/启动；这是“无法验证”项。

### Q7. 基线实测

#### a) Go 构建（实测）

命令（未修改 Makefile）：

```
cd /home/w0n9/srun && make all
```

结果：`EXIT=0`；产物在 `bin/`（构建产物保留，未提交）：

| 产物 | 字节数 |
|---|---:|
| `BUCTNet-Login_linux_amd64` | 10,260,640 |
| `BUCTNet-Login_mips64le` | 11,206,816 |
| `BUCTNet-Login_mipsle` | 11,141,311 |
| `BUCTNet-Login_macOS_amd64` | 10,470,944 |
| `BUCTNet-Login_macOS_arm64` | 9,714,418 |
| `BUCTNet-Login_windows_amd64.exe` | 10,615,296 |

`file` 确认：linux/mipsle 为 `ELF 32-bit LSB executable, MIPS, MIPS32 ... statically linked, stripped`；mips64le 为 `ELF 64-bit ... MIPS ... statically linked, stripped`。

#### b) Rust MIPS 构建尝试（实测）

工程：`/tmp/rust-mips-probe`（未写入仓库），依赖 `reqwest 0.12` + `rustls-tls` + `blocking` + `json`；`Cargo.lock` 解析为 reqwest 0.12.28 / rustls 0.23.48 / ring 0.17.14。

1) 直接 `cargo build --target mipsel-unknown-linux-musl`：

```
error[E0463]: can't find crate for `core`
  = note: the `mipsel-unknown-linux-musl` target may not be installed
  = help: consider building the standard library from source with `cargo build -Zbuild-std`
```

2) 直接 `cargo build --target mips64el-unknown-linux-musl`：

```
error: error loading target specification: could not find specification for target "mips64el-unknown-linux-musl"
  = help: run `rustc --print target-list` for a list of built-in targets
  = help: did you mean `mips-unknown-linux-musl`?
```

3) 直接 `cargo build --target mips64el-unknown-linux-muslabi64`：同样的 `E0463 can't find crate for core`。

4) `RUSTC_BOOTSTRAP=1 cargo build -Z build-std=std,panic_abort --target mipsel-unknown-linux-musl`：
- 标准库与依赖开始编译，日志出现 `Compiling ring v0.17.14`；
- 最终失败在 ring 的 C 构建：

```
error occurred in cc-rs: failed to find tool "mipsel-linux-musl-gcc": No such file or directory (os error 2)
error: failed to run custom build command for `ring v0.17.14`
```

5) 本机缺失的交叉工具链（实测 `which` 全部未找到）：`mipsel-linux-gnu-gcc`、`mipsel-linux-musl-gcc`、`mips64el-linux-gnuabi64-gcc`、`mips64el-linux-musl-gcc`、`musl-gcc`（musl-gcc 后经 apt 安装用于 x86_64 对比）、`zig`、`cross`。
- 尝试下载 musl.cc 的 mipsel/mips64el musl 交叉工具链（约 100MB/个）：带宽仅 ~30KB/s，10 分钟超时未完成；Bootlin 的 mips32el musl 工具链（68.9MB）同样超时。
- 因此**未能完成 MIPS 最终链接**，也就没有产出 MIPS Rust 二进制；已如实记录缺失项。

6) x86_64-musl 对照（实测，用于体积/内存）：
- `rustup target add x86_64-unknown-linux-musl` 成功；
- `cargo build --release --target x86_64-unknown-linux-musl` 成功，产物 2,134,760 B，static-pie，stripped。

#### c) 实测/引用标注

- 上述 Go 字节数、Rust 字节数、启动/RSS、rustup/rustc 报错、cargo 构建日志：**实测**。
- 0xha0 的 mipsel 790,260 B 二进制：**第三方实测/发布物**（可从 release 下载并 `file` 复核）。
- 文档/issue 中的 Tier、平台表、构建要求：**引用**。

### Q8. 依赖替代品清单

| 当前 Go 依赖 | 用途 | Rust 候选 | MIPS 相关事实 |
|---|---|---|---|
| `github.com/go-resty/resty/v2` | HTTP | `reqwest`（async/blocking）或 `ureq`（blocking） | reqwest+rustls 0.12 本次选 ring；ureq 3.6 默认选 aws-lc-rs（MIPS 不可用），需切 provider |
| `github.com/spf13/cobra` | CLI | `clap`（derive） | 纯 Rust，无架构相关 C |
| `go.uber.org/zap` | 结构化日志 | `tracing` + `tracing-subscriber`（或 `log` + `env_logger`） | 纯 Rust |
| `golang.org/x/term` | 密码输入 | `rpassword`（或 `dialoguer`） | 纯 Rust；Unix/Windows |
| 标准库 `os`/`syscall` 文件锁 | 单实例锁 | `std::fs::File::try_lock`（1.89.0 稳定）或 `fs2` | `flock`/`LockFileEx`；当前 Go 实现是原子 rename + PID，Rust 可直接照搬，无额外 crate |

**传递依赖数量【实测，`cargo tree` / `go list -m all`】**
- Go：`go list -m all` = **23** 个模块（含 test-only 的 testify/goleak 等；直接依赖 4 个 + 间接 4 个，其余为测试/工具链依赖）。
- Rust 全功能组合（reqwest blocking+rustls + clap derive + tracing + tracing-subscriber + crossterm + fs2 + signal-hook）：**135** 个唯一 crate（按 `name vX.Y.Z` 去重；包含 build-dependencies/proc-macro）。
- Rust ureq 组合（ureq 3.6 默认 rustls/aws-lc + clap + tracing + crossterm + fs2 + signal-hook）：**88** 个唯一 crate（含 `aws-lc-rs`/`aws-lc-sys`；换 ring 后数量会变化）。
- 影响：审计面、编译时间、供应链都显著大于 Go 的 23 个模块；这是事实，不是优劣结论。

### Q9. 运行环境细节

#### 静态 musl 的 DNS
- Rust std 在 Unix 上通过 libc 的 `getaddrinfo` 解析：`library/std/src/sys/net/connection/socket/mod.rs` 中调用 `cvt_gai(c::getaddrinfo(...))`。—— [Rust std source](https://github.com/rust-lang/rust/blob/master/library/std/src/sys/net/connection/socket/mod.rs)
- musl 的解析器读取 **`/etc/resolv.conf`**；文件缺失/不可读时回退到 `127.0.0.1`；只解析 `nameserver`、`domain`/`search`、`options ndots/timeout/attempts`；默认 `ndots=1, timeout=5, attempts=2`。—— [musl `src/network/resolvconf.c`](https://git.musl-libc.org/cgit/musl/plain/src/network/resolvconf.c)
- OpenWrt 的 `/etc/resolv.conf` **不是普通文件**：`package/base-files/Makefile` 里 `$(LN) /tmp/resolv.conf ... $(1)/etc/`，即 `/etc/resolv.conf -> /tmp/resolv.conf`；`/etc/init.d/boot` 创建 `/tmp/resolv.conf.d/`，把 `/tmp/resolv.conf` 指向 `/tmp/resolv.conf.d/resolv.conf`，而 dnsmasq 使用 `/tmp/resolv.conf.d/resolv.conf.auto`。—— [base-files Makefile](https://github.com/openwrt/openwrt/blob/main/package/base-files/Makefile)、[init.d/boot](https://github.com/openwrt/openwrt/blob/main/package/base-files/files/etc/init.d/boot)、[dnsmasq dhcp.conf](https://github.com/openwrt/openwrt/blob/main/package/network/services/dnsmasq/files/dhcp.conf)
- 已知坑（有官方源码支撑）：
  1. 启动早期 `/tmp` 未就绪或 dnsmasq 未起时，`/etc/resolv.conf` 可能不存在/为空，首次解析失败；keepalive 需要在启动时容忍并重试。
  2. musl 没有 glibc 的 NSS 机制；但对静态 musl 二进制这是“无 nsswitch 依赖”，不是问题（反而更简单）。
  3. musl 只支持 `nameserver/domain/search/options` 的子集；复杂的 `resolvconf`/NSS 配置不会生效。对 OpenWrt 的 dnsmasq 生成文件通常够用。
- 注：本次未在 OpenWrt 设备上实测 DNS 行为。

#### 文件锁
- 当前 Go 实现（`/home/w0n9/srun/utils/lock.go`）不是 `flock`：它用“临时文件 + 原子 rename + 文件内 PID:时间戳 + 30 秒过期 + 信号 0 探活”。这套逻辑可直接用 Rust 标准库复刻（`std::fs::write`/`rename`/`metadata`），不依赖 `flock`，跨平台行为与 Go 版一致。
- 若改用 OS 锁：Rust 1.89.0 起 `std::fs::File` 提供稳定的 `lock`/`try_lock`/`lock_shared`/`try_lock_shared`/`unlock`；Unix 对应 `flock`，Windows 对应 `LockFileEx`/`UnlockFile`。文档明确“may be advisory or mandatory”，且“All locks are released when the file ... is closed”。—— [std::fs::File](https://doc.rust-lang.org/std/fs/struct.File.html)
- `fs2 0.4.3` 是旧 crate（2018 年更新），在 std 已稳定的情况下不再必要。

#### 信号处理/守护进程
- 当前 Go 代码：`cmd/srun/cli.go:168` 使用 `signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)`；仓库中没有 `fork`/`setsid`/daemonize（grep 未发现）。
- Rust 没有 std 信号 API；常用 `signal-hook 0.4.6`。其文档明确是 “Library for easier and safe Unix signal handling”，并说 Windows 支持“not complete and is a bit rough”。—— [signal-hook docs](https://docs.rs/signal-hook/latest/signal_hook/)
- 跨平台替代：`ctrlc`（只处理 Ctrl-C）或 `tokio::signal`（若已用 tokio）。Windows 没有真正的 `SIGTERM`，需要按平台分支；Go 在 Windows 上对 `SIGTERM` 的语义也有限（不是本次核查重点）。
- 守护进程：当前实现没有 daemonize，故无需 `nix::unistd::fork/setsid`；若未来需要，必须用 `unsafe`/`nix`，且 Windows 不支持 fork。

### Q10. 生态与先例

**OpenWrt 官方 Rust 支持**
- `feeds/packages/lang/rust` 存在，版本 **1.96.1**，`PKG_HOST_ONLY:=1`；`rust-values.mk` 的 `RUST_ARCH_DEPENDS` 明确列出 **mips、mips64、mips64el、mipsel**（以及 aarch64/arm/i386/loongarch64/powerpc/riscv64/x86_64）。—— [Makefile](https://github.com/openwrt/packages/blob/master/lang/rust/Makefile)、[rust-values.mk](https://github.com/openwrt/packages/blob/master/lang/rust/rust-values.mk)
- OpenWrt 会用 `x.py ... rustc rust-std cargo llvm-tools rust-src` 构建 host rustc 和目标 rust-std；mips64 使用专用 `mips64-openwrt-linux-musl` target，其他架构映射到 `*-unknown-linux-musl`。
- 默认 `-Ctarget-feature=-crt-static`（动态链接 musl）；要静态需覆盖。
- 结论：OpenWrt 对 MIPS 的 Rust 包支持是**官方且成熟**的；它不是“生成单静态二进制”的默认路径，但能提供可用的 rustc/rust-std 与交叉工具链。

**已有的 Rust srun/校园网客户端（活跃度）**
- [`zu1k/srun`](https://github.com/zu1k/srun)：★363，最后 push 2026-10-13；Rust，支持 ureq/reqwest 两种 TLS；release 提供 `x86_64/aarch64/i686/armv7/arm-unknown-linux-musl`，**没有 MIPS 产物**。—— [releases](https://github.com/zu1k/srun/releases)
- [`0xha0/srun-rust`](https://github.com/0xha0/srun-rust)：★1，最后 push 2026-09-30；明确面向路由器/OpenWrt；release **提供 `mips-unknown-linux-musl`、`mipsel-unknown-linux-musl`、`mips64-unknown-linux-muslabi64`、`mips64el-unknown-linux-muslabi64`**；README 称 “TLS is not available on the MIPS targets (ring has no MIPS backend)”，其 Cargo.toml 的 `tls` 是可选 feature，MIPS 发布物不带 TLS。—— [README](https://github.com/0xha0/srun-rust/blob/main/README.md)、[Cargo.toml](https://github.com/0xha0/srun-rust/blob/main/Cargo.toml)
- [`spencerwooo/bitsrun-rs`](https://github.com/spencerwooo/bitsrun-rs)：★49，最后 push 2025-03-14；BIT 网关的 Rust CLI。
- 其他：`lingdiansr/srun-portal`（2026-12 活跃）、`Misyra/Campus-Auth-rs`（2026-12 活跃）等；与本项目协议接近度未逐一核查。
- **关键先例事实**：Rust 写 srun 并发布 MIPS 静态二进制是有人做到的（0xha0），但该项目的 MIPS 产物**关闭了 TLS**；这与本项目“HTTPS 登录”核心需求直接相关。

**老龙芯 MIPS64 与 LoongArch**
- Rust 的 `loongarch64-unknown-linux-gnu` 与 `loongarch64-unknown-linux-musl` 在官方 Platform Support 页属于 **Tier 2（含 host tools）**。—— [Platform Support](https://doc.rust-lang.org/rustc/platform-support.html)
- 老龙芯 3A/3B 是 MIPS64；LoongArch 是新指令集。Rust 对 LoongArch 的支持明显好于 MIPS（Tier 2 vs Tier 3）。
- “老龙芯用户是否正在迁往 LoongArch”属于市场/用户行为，本次**未找到可量化的一手来源**；只能确认两个 target 的支持等级差异。列入“无法验证”。

---

## 3. 实测数据表

| 项目 | 值 | 类型 | 说明/来源 |
|---|---:|---|---|
| Go linux/amd64 二进制 | 10,260,640 B | 实测 | `make all` |
| Go linux/arm64（未在 make all 中） | 未构建 | — | Makefile `all` 不含 linux_arm64 |
| Go linux/mipsle | 11,141,311 B | 实测 | 静态、stripped |
| Go linux/mips64le | 11,206,816 B | 实测 | 静态、stripped |
| Go darwin/amd64 | 10,470,944 B | 实测 | Mach-O |
| Go darwin/arm64 | 9,714,418 B | 实测 | Mach-O |
| Go windows/amd64 | 10,615,296 B | 实测 | PE32+ |
| Rust x86_64-musl（reqwest+rustls/ring，opt-z/LTO/panic-abort/strip） | 2,134,760 B | 实测 | static-pie，stripped |
| Rust x86_64-musl hello（同 profile） | 348,784 B | 实测 | — |
| Rust mipsel-musl（0xha0 v0.1.0，无 TLS） | 790,260 B | 第三方实测 | 静态、stripped、MIPS32 rel2 |
| Go `-h` 启动 / max RSS | 0.00 s / 3,932 KB | 实测 | 3 次中 2 次；x86_64 |
| Rust hello 启动 / max RSS | 0.00 s / ~4.4 MB | 实测 | x86_64 |
| Rust reqwest probe 启动（含一次网络 GET） | 0.62–0.97 s / 1.3–1.6 MB | 实测 | 网络主导，非纯启动 |
| `rustup target add mipsel-unknown-linux-musl` | 失败：no prebuilt artifacts | 实测 | 1.98.1 |
| `cargo build --target mipsel-unknown-linux-musl` | 失败：E0463 can't find crate for `core` | 实测 | 1.98.1 |
| `cargo build -Z build-std ... --target mipsel-unknown-linux-musl` | 失败：missing `mipsel-linux-musl-gcc` | 实测 | std/依赖已开始编译，ring C 构建失败 |
| `cargo build --target x86_64-unknown-linux-musl` | 成功，2,134,760 B | 实测 | musl-tools + rustup std |
| Go 模块数 `go list -m all` | 23 | 实测 | 含 test-only |
| Rust 全功能依赖数 | 135 个唯一 crate | 实测 | `cargo tree` 去重 |
| Rust ureq 组合依赖数 | 88 个唯一 crate | 实测 | 含 aws-lc-rs |
| 本机交叉工具链 | mips/musl-gcc/zig/cross 均缺失 | 实测 | `which` |
| musl.cc MIPS 工具链下载 | 超时未完成（~30KB/s） | 实测 | 10 分钟限制 |
| Bootlin mips32el musl 工具链下载 | 超时（exit 28） | 实测 | 68.9MB 未下完 |

Rust MIPS 端到端（能产出可运行的 HTTPS 二进制）**未完成实测**：缺交叉 C 工具链/链接器；这是本次核查的最大实测缺口。

---

## 4. 风险排序

排序标准：从“可能直接导致无法交付”到“只是麻烦”。每条只陈述交付影响与证据，不做“该不该换”的判断。

1. **MIPS 上的 TLS 路径未证实（最高风险，可能直接阻塞 HTTPS 目标）**
   - `aws-lc-rs` 明确无 MIPS；`ureq 3.6` 默认就选它。
   - `ring` 有 mipsel 编译成功的一手 issue，但没有正式支持声明；mips64el 依赖 2025 年后的 ring 版本。
   - `0xha0/srun-rust` 的 MIPS 产物直接关闭 TLS，并在 README 断言 ring 无 MIPS 后端——与 ring #1866 的“mipsel compiles fine”矛盾。
   - 若 ring 在实际目标上失败，只剩 openssl-src 静态编译或纯 Rust provider（TLS1.3-only），两者都增加大量工作/限制。
   - 证据：[aws-lc README](https://github.com/aws/aws-lc/blob/main/README.md)、[ring#1866](https://github.com/briansmith/ring/issues/1866)、[0xha0 README](https://github.com/0xha0/srun-rust/blob/main/README.md)、[openssl-src](https://github.com/alexcrichton/openssl-src-rs/blob/main/src/lib.rs)

2. **MIPS rustc 的代码生成可靠性（可能交付“能编译但运行错误”的二进制）**
   - 降级原因就是 LLVM isel 失败；2025 年 MIPS 被移出 CI 的 LLVM 平台；仍有 open 的 32 位误编译 issue（#104985）。
   - ring #1894（2024-01）当时写过 “the Rust compiler recently got broken for MIPS, version 1.71 or earlier is required”；这是 2024 年的状态，不能直接外推到 2026 的 1.100.1，但它与后续的 CI 移除、open 误编译 issue 方向一致。
   - 证据：[compiler-team#648](https://github.com/rust-lang/compiler-team/issues/648)、[#145703](https://github.com/rust-lang/rust/pull/145703)、[#104985](https://github.com/rust-lang/rust/issues/104985)、[ring#1894](https://github.com/briansmith/ring/issues/1894)

3. **MIPS 无预编译 std，构建链复杂（确定的高成本，不是不可行）**
   - 每个 MIPS 产物都要 nightly + `-Z build-std` + 交叉 C 工具链；`rustup target add` 直接失败。
   - 本机实测：build-std 能编译 std/依赖，最终因缺 `mipsel-linux-musl-gcc` 失败。
   - 证据：Q1/Q7 实测；[Platform Support](https://doc.rust-lang.org/rustc/platform-support.html)

4. **musl 静态链接的 crt/unwind/编译器内建库问题（可能导致链接失败）**
   - cross 官方 CI 对 MIPS musl 目标记录了三类失败：crt 对象缺失、`compiler_builtins` 与 `libgcc` 重定义、静态目标仍要 `-lunwind`。
   - 可用 `+crt-static`、`link-self-contained=no`、mips64 `+soft-float` 等绕过（0xha0 的 release workflow 是现成例子），但属于“非常规知识”。
   - 证据：[cross#1422](https://github.com/cross-rs/cross/issues/1422)、[rust#120655](https://github.com/rust-lang/rust/issues/120655)、[0xha0 release.yml](https://github.com/0xha0/srun-rust/blob/main/.github/workflows/release.yml)

5. **发布工具链不等价（需要自建流水线）**
   - GoReleaser 的 Rust builder 默认 `cargo-zigbuild`，并对每个 target 执行 `rustup target add`；MIPS 会失败。
   - cargo-dist 官方 target 列表不含 MIPS。
   - 替代是自定义 CI（cross + nightly + build-std）或 GoReleaser 只打包预构建产物。
   - 证据：[GoReleaser Rust builder](https://goreleaser.com/customization/builds/rust/)、[cargo-dist config](https://axodotdev.github.io/cargo-dist/book/reference/config.html)

6. **非 MIPS 的交叉编译从“一个 Linux 主机”退化为“多平台 runner/额外工具”**
   - Go 本次在同一台 Linux 上产出 6 个目标；Rust 的 darwin 需要 macOS SDK/runner，windows-msvc 需要 MSVC/xwin。
   - 这会影响 CI 复杂度与发布耗时，但不是 MIPS 专属。
   - 证据：[apple-darwin.md](https://github.com/rust-lang/rust/blob/master/src/doc/rustc/src/platform-support/apple-darwin.md)、Matrix/Q5 的 Tier 列表

7. **依赖面/审计面显著增大**
   - Go 23 个模块 vs Rust 全功能 135 个唯一 crate（ureq 组合 88 个）。
   - 影响供应链审计、编译时间、CVE 跟踪；不是交付阻塞。
   - 证据：Q8 实测。

8. **静态 OpenSSL 路线与 OpenWrt 默认打包冲突**
   - OpenWrt 的 libopenssl 是 shared-only（`OPENSSL_OPTIONS:= shared no-tests`）；要静态必须自己用 `openssl-src` 构建，或接受动态链接。
   - 证据：[OpenWrt openssl Makefile](https://github.com/openwrt/openwrt/blob/main/package/libs/openssl/Makefile)

9. **运行时/DNS/信号/文件锁（只是麻烦）**
   - DNS：OpenWrt 的 `/etc/resolv.conf` 指向 `/tmp`，早期启动可能为空；需重试。
   - 文件锁：当前是原子 rename + PID，Rust 标准库可直接复刻；std 1.89+ 也有 `flock` API。
   - 信号：`signal-hook` 以 Unix 为主，Windows 支持不完整；当前程序只用 SIGINT/SIGTERM，工作量小。
   - 证据：Q9。

10. **体积/内存（对交付有利，不是风险）**
    - Rust 静态二进制显著小于 Go（2.1MB vs 10.3MB on x86_64；0.79MB vs 11.1MB on mipsel，后者无 TLS）。
    - 128–256MB RAM 两者都够；未在设备上实测常驻内存。
    - 证据：Q6/Q7 实测 + 第三方产物。

---

## 5. 无法验证或证据互相矛盾的点

### 5.1 明确矛盾

1. **ring 是否支持 MIPS**
   - 一方：`0xha0/srun-rust` README 明确写 “TLS is not available on the MIPS targets (ring has no MIPS backend)”，其 MIPS 发布物不带 TLS。
   - 另一方：ring issue #1866 的提交者实测 “compiling for `mipsel-` works fine (e.g. `mipsel-unknown-linux-musl`)”；#1277 也写 `cross build --target mipsel-unknown-linux-musl` working；ring 源码确有 MIPS 的 C 回退和 `target.h` 分支。
   - 可能的解释（未证实）：0xha0 遇到的是特定 ring/rustc 版本、特定 musl 工具链、或 mips64 的问题；也可能“no backend”指“没有优化后端”而非“不能编译”。**在拿到一次成功的 mipsel/mips64el + ring + rustls 构建之前，不能判定谁对。**

2. **cross 对 MIPS musl 的支持状态**
   - 官方 `targets.toml` 把四个 MIPS musl 目标标为 `disabled = true`（cross#1422，2024，仍 open），CI 记录的是链接失败。
   - 但 0xha0 在 2026 年用 `cross +nightly ... -Z build-std` 发布了 mipsel/mips/mips64/mips64el 的 musl 静态包。
   - 解释：cross 的“disabled”是 CI 保证级别，不等于镜像/命令不可用；特殊 RUSTFLAGS 可以绕过。官方支持状态仍是“未测试/不保证”。

3. **MIPS rustc 的当前可用性**
   - 一方面 std 列 `✓`、Tier 3 仍存在、0xha0 能产出可发布的 MIPS 二进制。
   - 另一方面降级原因（LLVM isel 失败）、2025 年移除 CI LLVM、open 的误编译 issue、ring #1894 的“rustc 1.71 后坏了”。
   - 无法判断 1.100.1 对这两个具体 target 的 miscompile 概率；需要实际构建 + 设备测试。

4. **目标名不一致**
   - 题目写 `mips64el-unknown-linux-musl`；rustc 中不存在，正确名是 `mips64el-unknown-linux-muslabi64`（实测）。这不是“支持/不支持”的矛盾，但会影响任何脚本/CI 配置。

5. **Go `mips64le` 与 Rust target 不是 1:1**
   - Go 的 `GOARCH=mips64le` + `CGO_ENABLED=0` 只表示 GOARCH/ABI，不绑定 libc；Rust 则必须选 `mips64el-unknown-linux-gnuabi64`（glibc）或 `mips64el-unknown-linux-muslabi64`（musl）。选错会引入 sysroot 问题。
   - 同理 Go `mipsle` 默认 `GOMIPS` 行为与 Rust `mipsel-*` 的 soft-float 默认值需要核对；0xha0 的注释称 “32-bit targets are soft-float o32 in rustc”。

6. **rustls 的 provider 版本叙事**
   - rustls README 已描述 “From 0.24, users must explicitly provide a crypto provider”，但 docs.rs 的最新 stable 仍是 0.23.48；0.24 可能是未发布/预发布。选型时必须按实际锁定的 0.23.x feature 来配置（`ring`/`aws-lc-rs`），不能照抄 0.24 的 provider crate 结构。

### 5.2 无法验证

- **MIPS 上完整的 TLS 构建**：缺 mipsel/mips64el musl 交叉工具链（musl.cc / Bootlin 下载超时），未能产出 `reqwest + rustls + ring` 的 MIPS 二进制；因此“ring + rustls 在 mipsel/mips64el 上能链接并握手”**未被本次实测证实**。
- **MIPS 二进制的 TLS 体积**：同上，未构建。
- **真实设备运行**：无 MT7621 / 龙芯设备；未测 DNS、TLS、keepalive、RSS、启动。
- **cargo-zigbuild + Zig 的 MIPS 支持**：本机无 zig，README 无 MIPS 说明；未实测。
- **openssl-src 静态 musl MIPS 构建**：只核对了 target 映射和 OpenSSL Configure，没有实际编译。
- **rustls-pure / rustls-rustcrypto 在 MIPS 上**：只核对了“纯 Rust、无 C/asm”的声明，未实测；且 rustls-pure 仅 TLS 1.3。
- **LoongArch 迁移趋势**：只确认 `loongarch64-*` 是 Tier 2；没有找到“老龙芯用户正在迁移”的量化一手来源。
- **GitHub Actions 的实际复现**：未在 CI 中跑；只在本机验证 Go 的 6 目标构建。
- **MIPS 误编译对本项目代码的实际影响**：未构建/未运行，无法判断 #104985 是否触发。
- **OpenWrt 上静态 Rust + 静态 OpenSSL 的最终可行性**：OpenWrt 默认 shared-only；未实际用 openssl-src 构建。

### 5.3 本次未改动仓库的声明

- 只新增了本文件 `/home/w0n9/srun/.scratch/rust-rewrite/research.md`。
- `git status` 中其余的 `M cmd/srun/cli.go`、`M cmd/srun/cli_test.go`、`M core/core.go`、`M utils/request.go`、`M utils/request_test.go` 以及未跟踪的 `1.json`、`AGENTS.md`、`docs/` 均为本次会话开始前就已存在；本次未改动它们。
- `make all` 在 `bin/` 生成了构建产物（`bin/` 被 gitignore，未提交）；未修改 Makefile、Go 代码或其他文件；未执行 `git commit`。
- `/tmp` 下的探针工程与下载文件仅用于实测，不属于仓库。
