# Windows 10/11 x64 与 macOS 鼠标控制接口、SendInput 对照测试及 VHF 研究说明

本文档记录 `viewer` 现有跨平台分层检查结论、Windows 与 macOS 统一相对鼠标控制接口设计、Windows 10/11 x64 独立 `SendInput` 对照测试工具实现、公开虚拟 HID / VHF 方案的签名与权限要求，以及双平台构建与验证状态。

---

## 1. Viewer 现有平台划分检查与统一鼠标控制接口

### 1.1 现有 Viewer 平台分层

`viewer/`（Go 模块 `github.com/koboshchan/cs2-remote-viewer`）按文件构建约束划分为三层：

| 层级 | 构建约束与工具链 | 现有文件 | 职责 |
|---|---|---|---|
| **共享逻辑层** | 无平台标签（纯 Go） | `main.go`, `protocol.go`, `camera.go`, `player_camera.go`, `relay.go`, `scene.go`, `frame_timeline.go`, `viewport.go`, `stream_window.go`, `config.go`, `appearance.go`, `display_sync.go` | CS2R 协议解析、相机投影、中继重连、帧同步缓冲、视口裁剪与本地设置持久化 |
| **Windows 平台层** | `//go:build windows`（`GOOS=windows GOARCH=amd64 CGO_ENABLED=0`） | `canvas_windows.go`, `connect_windows.go`, `controls_windows.go`, `geforce_windows.go`, `hotkey_windows.go`, `win32_layout_windows_amd64_test.go`, `resources_windows_amd64.syso` | 纯 Go 调用 `user32.dll` / `gdi32.dll` / `kernel32.dll` / `ole32.dll`，分层透明叠加窗、启动器/控制台、热键与编译期 x64 ABI 结构体尺寸断言 |
| **macOS 平台层** | `//go:build darwin`（`GOOS=darwin GOARCH=arm64 CGO_ENABLED=1`） | `canvas_darwin.go`, `ui_darwin.m` | Objective-C / AppKit 启动器、`NSPanel` 透明穿透叠加窗、CoreGraphics 绘制与菜单栏控制 |

### 1.2 统一鼠标控制接口设计（`viewer/mousectl` 与 `viewer/mouse_control.go`）

遵循现有分层与纯 Go Win32 / macOS cgo 约定，新增跨平台子包 `viewer/mousectl`，并在 `viewer/mouse_control.go` 中向 `viewer` 主包导出类型别名与构造函数（`newMouseController`、`newMouseMotionRunner`），同时供独立测试工具直接复用同一套实现：

- **核心接口 `mousectl.Controller`**（`viewer/mousectl/controller.go`）：
  - `MoveRelative(dx, dy int32) error`：提交单次受限相对位移（上限默认 `±400`；`(0, 0)` 为零输入空操作；处于 `stopped` 或 `closed` 状态时立即拒绝）。
  - `Status() Status`：零输入查询平台名称、后端标识、运行状态（`ready` / `stopped` / `closed`）、系统发送权限、进程提权状态与完整性级别、父进程链路、累计提交次数与位移总量。
  - `Stop() error`：立即将控制器置为 `stopped` 并触发活动序列中断钩子，确保停止后不会再发出任何系统鼠标事件。
  - `Resume() error`：在用户主动发起新一轮动作时从 `stopped` 恢复至 `ready`（`closed` 状态下永久拒绝恢复）。
  - `Close() error`：先执行停止，再幂等释放底层平台资源（如 macOS `CFRelease(CGEventSourceRef)`）。
- **受限运动协调器 `mousectl.Runner`**（`viewer/mousectl/runner.go`）：
  - 启动默认处于 `PhaseIdle`（完全静止，零输入）。
  - 统一封装倒计时（`1–30s`）、单次总位移上限（`±400`）、分步整数累加插值 `PlanRelativeSteps`（保证 $\sum \Delta x_i = \text{DX}, \sum \Delta y_i = \text{DY}$ 无舍入漂移）、防重复触发保护、前台窗口切换中止保护与随时停止。
- **各平台后端实现**：
  - **Windows (`viewer/mousectl/mouse_windows.go`)**：`//go:build windows`，纯 Go（无 cgo），调用 `user32.SendInput`（`INPUT_MOUSE` + `MOUSEEVENTF_MOVE`，可选 `MOUSEEVENTF_MOVE_NOCOALESCE`），含 x64 `INPUT`（40 字节）与 `MOUSEINPUT`（32 字节）编译期 ABI 校验、进程令牌完整性级别（Integrity Level）读取、输入桌面可用性检查及前台窗口 UIPI 隔离诊断。
  - **macOS (`viewer/mousectl/mouse_darwin.go`)**：`//go:build darwin`，通过 CoreGraphics `CGPreflightPostEventAccess`、`CGEventSourceCreate`、`kCGEventMouseMoved` + `kCGMouseEventDeltaX/Y` 与 `CGEventPost`（支持 `hid` / `session` / `annotated`）实现相对位移与 `CFRelease` 资源释放。

---

## 2. Windows 10/11 x64 独立 `SendInput` 对照测试程序

源码位于 `viewer/cmd/win-mouse-probe/`，编译产物为单文件可执行程序 `cs2-win-mouse-probe.exe`。

### 2.1 启动环境、权限与安全机制

1. **普通用户直接运行（`asInvoker`）**：
   - 内嵌 `viewer/cmd/win-mouse-probe/assets/windows.manifest`（`resources_windows_amd64.syso`），声明 `<requestedExecutionLevel level="asInvoker" uiAccess="false"/>` 与 `PerMonitorV2` DPI 感知。
   - 普通标准用户在资源管理器双击即可直接启动，**不触发 UAC 管理员提权弹窗**，进程运行在用户自身的交互式桌面会话与 Medium Integrity 权限下（父进程通常为 `explorer.exe`）。
2. **默认保持完全静止**：
   - 启动图形界面或执行 `--check` / `--self-test` 时，控制器处于待命状态，**不调用 `SendInput`**。
3. **用户主动触发、倒计时、有限位移与随时停止**：
   - 图形界面提供 `← 水平左移 (-dx)`、`→ 水平右移 (+dx)`、`↑ 垂直上移 (-dy)`、`↓ 垂直下移 (+dy)` 四个方向触发按钮。
   - 参数强制限制在有限区间：图形界面倒计时 `1–10 秒`（默认 `3 秒`）、单次总位移 `4–400`（默认 `60`）、持续时间 `50–1000 ms`（默认 `200 ms`）。
   - 支持勾选对比 `MOUSEEVENTF_MOVE_NOCOALESCE` 与「移动期间前台窗口切换自动停止」。
   - 提供窗口 **「■ 立即停止 (Stop / F12)」** 按钮及系统级 **`F12` 全局紧急停止热键**（命令行模式支持 `Ctrl+C`），在倒计时期间取消保证 **0 事件发出**，在移动途中触发立即阻断后续步进；关闭窗口自动停止并释放句柄。
4. **三路对照观测**：
   - 测试触发后同时记录并对比：
     1. `SendInput` API 实际成功提交的 `(dx, dy)`；
     2. `GetCursorPos` 桌面光标前后坐标变化；
     3. 通过 `RegisterRawInputDevices`（`RIDEV_INPUTSINK`）被动观测到的 `WM_INPUT`（`RAWMOUSE.lLastX/lLastY`）总线相对位移，并分别统计设备句柄为零和非零的报告，设备句柄本身不足以判定输入来源。
   - 若目标前台窗口以管理员身份运行（High Integrity），工具会在触发前通过 UIPI 检查直接提示拦截原因，避免误判为 API 失效。

---

## 3. Windows 虚拟 HID 研究状态

本版使用 Windows `SendInput` 和 macOS `CGEvent`。Windows VHF 驱动仍处于研究阶段，尚无可安装驱动产物。

Microsoft 公布的 VHF HID 源驱动使用内核态 KMDF/WDM、`VhfKm.lib` 和 `vhf.h`。原资料中的 UMDF 2 + `VhfUm.lib` / `VhfUm.dll` 方案缺少官方依据，已移除。正式分发内核驱动还需要对应的驱动包签名和安装权限。[Microsoft VHF 文档](https://learn.microsoft.com/en-us/windows-hardware/drivers/hid/virtual-hid-framework--vhf-)

`SendInput` 返回值只反映系统接收的合成事件数，目标应用是否处理这些事件需要单独观察。Raw Input 报告和桌面光标变化应按测试结果记录。`RAWINPUTHEADER.hDevice` 为零也可能来自精确式触摸板，不能直接归类为合成输入。[SendInput](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput) · [RAWINPUTHEADER](https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-rawinputheader)

独立对照工具保留系统输入路径的观测信息。客户端接受输入的效果仍需在对应系统、客户端版本和前台窗口下验证。

## 4. 双平台构建方式

以下命令均在仓库根目录执行（需 Go 1.24+；macOS 另需 Xcode Command Line Tools / Swift 6）：

```sh
# 1. 一键运行测试并构建 macOS viewer、Windows viewer 与 Windows SendInput 测试程序
./viewer/build.sh

# 2. 单独交叉构建 Windows 10/11 x64 组件（纯 Go，无需 cgo）
(
  cd viewer
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/cs2-remote-viewer.exe .
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/cs2-win-mouse-probe.exe ./cmd/win-mouse-probe
)

# 3. 单独构建 macOS arm64 组件
(
  cd viewer
  GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/cs2-remote-viewer-macos-arm64 .
)
swiftc -swift-version 6 -warnings-as-errors -O scripts/gfn_mouse_probe.swift -o build/gfn-mouse-probe
./macos-vhid-mouse/build.sh
```

在 Windows 10/11 x64 本机直接构建（PowerShell）：

```powershell
cd viewer
$env:CGO_ENABLED = "0"
go test -count=1 -v ./...
go vet ./...
go build -trimpath -ldflags "-s -w" -o dist\cs2-remote-viewer.exe .
go build -trimpath -ldflags "-s -w" -o dist\cs2-win-mouse-probe.exe .\cmd\win-mouse-probe

# 无输入自检与自身权限检查（普通用户 PowerShell 直接执行）
.\dist\cs2-win-mouse-probe.exe --self-test
.\dist\cs2-win-mouse-probe.exe --check

# 或在资源管理器中直接双击运行图形界面（默认保持静止）
.\dist\cs2-win-mouse-probe.exe
```

---

## 5. 双平台构建、自测与运行验证记录（2026-11-28）

当前阶段按要求**暂停 GeForce NOW 实测**。Windows 10/11 x64 与 macOS arm64 的实际验证状态分别记录如下：

| 平台与模块 | 构建结果 | 自测与静态检查结果 | 实机运行结果 | GeForce NOW 实测 |
|---|---|---|---|---|
| **Windows 10/11 x64 Viewer (`cs2-remote-viewer.exe`) + `mousectl` (`win32-sendinput`)** | **已验证（通过）**<br>`GOOS=windows GOARCH=amd64 CGO_ENABLED=0` 交叉构建生成 `PE32+ x86-64` 可执行文件 | **已验证（通过）**<br>• `GOOS=windows GOARCH=amd64 go vet ./...` 零警告通过<br>• `viewer.test.exe` / `mousectl.test.exe` 编译期 x64 ABI 校验通过（`INPUT=40B`, `MOUSEINPUT=32B`, `TOKEN_MANDATORY_LABEL=16B`）<br>• 共享状态机、步进插值、停止与释放单元测试通过 | **未实测（待 Windows 10/11 x64 实机验证）**<br>当前在 macOS arm64 开发机完成交叉构建与 PE/ABI 校验，尚未在原生 Windows 10/11 x64 系统启动运行 | **已暂停 / 未实测** |
| **Windows 10/11 x64 独立 `SendInput` 对照测试 (`cs2-win-mouse-probe.exe`)** | **已验证（通过）**<br>`GOOS=windows GOARCH=amd64 CGO_ENABLED=0` 生成单文件 `PE32+ x86-64` 程序，内嵌 `RT_MANIFEST`（`asInvoker` + `PerMonitorV2`）经 PE 资源表解析校验通过 | **已验证（通过）**<br>• 编译期 Win32 x64 ABI 校验通过（`WNDCLASSEXW=80B`, `MSG=48B`, `RAWINPUTDEVICE=16B`, `RAWINPUTHEADER=24B`, `RAWMOUSE=24B` 且 `lLastX@12` / `lLastY@16`）<br>• CLI 参数边界、四方向分步无漂移插值、默认静止、倒计时取消（零事件）、中途停止与幂等释放测试通过 | **未实测（待 Windows 10/11 x64 实机验证）**<br>待在 Windows 10/11 x64 普通用户桌面环境下运行 `--self-test`、`--check` 及图形界面触发水平/垂直相对位移对照观测 | **已暂停 / 未实测** |
| **macOS arm64 Viewer (`cs2-remote-viewer-macos-arm64`) + `mousectl` (`darwin-cgevent`)** | **已验证（通过）**<br>macOS 27.2.1 arm64 原生构建 `Mach-O 64-bit arm64` 可执行文件通过 | **已验证（通过）**<br>`go test -count=1 -race -v ./...` 与 `go vet ./...` 全部通过，含 `darwin-cgevent` 控制器零输入初始化、权限预检（`CGPreflightPostEventAccess`）、`(0,0)` 空操作、`Stop()`、`Resume()` 与 `Close()` 生命周期实测 | **零输入控制器生命周期已在本机运行验证**；本轮未触发实际桌面移动 | **已暂停实测**（历史探测记录见 `viewer/README.md`） |
| **macOS 独立实验工具 (`scripts/gfn_mouse_probe.swift` 与 `macos-vhid-mouse/`)** | **已验证（通过）**<br>Swift 6.4 `-warnings-as-errors` 编译与 `.app` 签名校验通过 | **已验证（通过）**<br>`--self-test` 与独立进程 `--check-status` 通过 | `CoreHID` 未持有 Apple 受限 Entitlement 时的安全拦截路径已验证；具备受限描述文件后的真实虚拟设备桌面位移**未验证** | **已暂停 / 未实测** |
