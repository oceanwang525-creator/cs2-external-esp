# CS2 Virtual HID Mouse Lab (macOS Experimental)

独立运行的 macOS 虚拟 HID 鼠标实验应用，用于输入兼容性研究。应用以独立 `.app` 包运行，由应用自身检查权限、注册或释放虚拟 HID 鼠标，并在用户主动触发时发送受限的小幅相对位移报告，全程脱离 ChatGPT、Codex、终端及远程电脑控制工具的宿主权限链。

---

## 1. 方案对比与选型结论

针对 Apple 官方 `CoreHID`（`HIDVirtualDevice`）与开源 `pqrs-org/Karabiner-DriverKit-VirtualHIDDevice` 两套公开方案，按签名要求、部署复杂度、普通用户安装条件及实验设备命名要求对比如下：

| 评估维度 | Apple `CoreHID.HIDVirtualDevice`（已选用） | `pqrs-org/Karabiner-DriverKit-VirtualHIDDevice`（未作为主方案） |
|---|---|---|
| 公开 API / 实现层 | macOS 15+ 官方 `CoreHID` 框架（底层对应用户态 `IOHIDUserDevice`） | DriverKit 系统扩展（`.dext`）+ `root` 守护进程 + UNIX 域套接字 |
| 驱动与系统扩展安装 | **无需安装 `.dext` 驱动或 `.pkg`**，无需进入「登录项与扩展 → 驱动程序扩展」审批 | 需安装系统级 `.pkg`、激活 `.dext` 并在系统设置手动批准驱动扩展 |
| 普通用户运行权限 | 普通标准用户直接双击启动单个 `.app`，**无需 `root` / `sudo` 守护进程** | 通信套接字位于 `/Library/Application Support/org.pqrs/tmp/rootonly`（`0700 root`），客户端必须具备 `root` 权限或额外部署特权守护进程 |
| 实验设备命名自定义 | 可在 `HIDVirtualDevice.Properties` 中直接声明明确的实验名称与型号 | 使用 `pqrs.org` 预签名驱动包时设备名固定为 Karabiner 标识；若改名重编 `.dext`，仍需向 Apple 申请 DriverKit + Virtual HID 全套受限签名权限 |
| 签名与 Entitlement 要求 | 应用本身需 Apple 批准 `com.apple.developer.hid.virtual.device` 受限 Entitlement 及匹配 Provisioning Profile | 自编译需 `com.apple.developer.driverkit` + `userclient-access` + `com.apple.developer.hid.virtual.device`（要求更高） |

**选型结论**：选用 **`CoreHID.HIDVirtualDevice`** 构建单包独立 `.app`（`CS2 Virtual HID Mouse Lab.app`）。普通用户安装时只需拷贝并打开单个应用包，无需内核/DriverKit 扩展或 `root` 服务。

---

## 2. 实验设备标识与安全边界

- **应用名称**：`CS2 Virtual HID Mouse Lab`（默认 Bundle ID：`local.research.cs2-virtual-hid-mouse-lab`，随 Provisioning Profile 自动对齐）
- **虚拟 HID 设备名称**：`CS2 Input Research Virtual HID Mouse`
- **厂商 / 型号 / 序列号**：`CS2 Input Compatibility Lab` / `CS2-VHID-MOUSE-EXP-1` / `CS2-VHID-EXP-0001`
- **VID / PID**：`0x1209 / 0x0001`（pid.codes 本地测试保留标识），`transport = .virtual`
- **HID 报告格式**：标准 USB HID Generic Desktop Mouse（54 字节描述符，`Report ID = 1`，5 字节输入帧：`[0x01, buttons(3bit), dx(Int8), dy(Int8), wheel(Int8)]`；测试全程 `buttons = 0, wheel = 0`）
- **行为安全边界**：
  1. 启动后默认处于「未注册（静止）」状态，不自动创建设备、不发送任何输入。
  2. 点击「注册虚拟鼠标」后仅激活空闲设备，保持静止待命。
  3. 每次上下左右位移必须由用户点击按钮主动触发，且发送前强制执行 **1–10 秒倒计时**（默认 3 秒）。
  4. 单次总位移上限 **4–120 HID 计数**（默认 32），单次持续时间上限 **50–1000 ms**（默认 240 ms / 16 步），结束后自动补发归零静止帧 `01 00 00 00 00`。
  5. 支持倒计时取消、中途停止补零、一键停止并释放设备、重复点击拦截及窗口关闭/退出自动注销设备。

---

## 3. 权限、Entitlement、签名与驱动要求说明

### 3.1 各权限层职责区分

1. **虚拟 HID 受限 Entitlement（`com.apple.developer.hid.virtual.device`）—— 决定能否创建虚拟鼠标**
   - `CoreHID.HIDVirtualDevice`（底层 `IOHIDUserDeviceCreateWithProperties`）由内核校验调用进程是否持有 `com.apple.developer.hid.virtual.device = true`。
   - 这是 Apple **受限能力（Restricted Capability）**。在正常开启 SIP / AMFI 的 macOS 上，若在无 Apple 签发描述文件（`embedded.provisionprofile`）的情况下强行将该键写入二进制签名，AMFI 会在启动阶段直接终止进程（`EXC_CRASH (Code Signature Invalid)` / exit 137）。
   - 因此，构建脚本在未传入受限描述文件时使用基础签名，保证 `.app` 可正常独立启动并在界面内明确诊断权限缺项；传入有效描述文件时自动嵌入 `Contents/embedded.provisionprofile` 并签入 `com.apple.developer.hid.virtual.device`。
2. **辅助功能权限（`Accessibility` / `PostEvent`）—— 独立应用级系统授权**
   - 用于系统级事件控制与状态对照（`AXIsProcessTrusted` / `CGPreflightPostEventAccess` / `IOHIDCheckAccess(kIOHIDRequestTypePostEvent)`）。
   - 必须从 Finder 或「应用程序」直接双击启动本 `.app`（父进程为 `launchd [PID 1]`），并在「系统设置 → 隐私与安全性 → 辅助功能」中授权 **`CS2 Virtual HID Mouse Lab.app` 本身**，从而彻底脱离终端、ChatGPT、Codex 或远程控制软件的责任进程（Responsible Process）权限链。
3. **代码签名与分发要求**
   - **本机 / 指定测试机验证**：需付费 Apple Developer Program 账号下的 `Apple Development` 证书 + 包含本机硬件 UDID 与 `com.apple.developer.hid.virtual.device` 授权的 Development Provisioning Profile。
   - **普通用户跨机安装**：需 `Developer ID Application` 证书 + 包含 `com.apple.developer.hid.virtual.device` 授权的 Developer ID Provisioning Profile + Hardened Runtime + Apple Notarization（公证）。
4. **驱动安装要求**
   - 采用 `CoreHID` 方案，**零驱动安装**（无需 `.dext`、无需 `.kext`、无需 `root` 后台服务）。

### 3.2 仍需用户提供的证书、授权与操作步骤

若要完成真实内核虚拟 HID 注册与桌面级位移验证，仍需用户准备以下项目：

1. **向 Apple 申请受限 Entitlement 审批**：
   - 使用付费 Apple Developer Program 账号向 Apple 提交 `com.apple.developer.hid.virtual.device` 能力申请（说明用于 macOS 输入设备兼容性实验工具）。
2. **配置 App ID 与 Provisioning Profile**：
   - 在 Apple Developer Portal 创建显式 App ID（例如 `<前缀>.cs2-virtual-hid-mouse-lab`），勾选已获批的 Virtual HID Device 能力。
   - 生成并下载对应的 macOS Provisioning Profile（本机测试选 `macOS App Development` 并勾选本机 Mac 设备；分发给普通用户选 `Developer ID`）。
3. **使用匹配的签名证书重新构建 `.app`**：
   ```sh
   SIGN_IDENTITY="Apple Development: <证书名称>" \
   PROVISIONING_PROFILE="/path/to/VirtualHID.mobileprovision" \
   ./macos-vhid-mouse/build.sh
   ```
4. **独立启动并完成系统设置授权**：
   - 将生成的 `build/macos-vhid-mouse/CS2 Virtual HID Mouse Lab.app` 拖入 `/Applications`（或直接在 Finder 中双击打开，勿从终端直接运行内部二进制）。
   - 如系统提示辅助功能/输入控制权限，点击界面内「请求辅助功能授权」或前往「系统设置 → 隐私与安全性 → 辅助功能」开启 `CS2 Virtual HID Mouse Lab`。

---

## 4. 可复现构建与命令说明

在仓库根目录执行：

```sh
# 1. 默认可复现构建（Ad-hoc 签名 + 自动执行无输入自测）
./macos-vhid-mouse/build.sh

# 2. 单独运行无输入报告编码与状态机自测
"build/macos-vhid-mouse/CS2 Virtual HID Mouse Lab.app/Contents/MacOS/cs2-vhid-mouse-lab" --self-test

# 3. 通过 macOS LaunchServices 独立进程检查权限与签名状态（无任何鼠标输入）
OUT_LOG="$(mktemp)"
open -W -n --stdout "$OUT_LOG" "build/macos-vhid-mouse/CS2 Virtual HID Mouse Lab.app" --args --check-status
cat "$OUT_LOG"
rm -f "$OUT_LOG"

# 4. 零输入探测 CoreHID 虚拟设备注册结果（注册成功后立即释放，不发送任何移动帧）
OUT_LOG="$(mktemp)"
open -W -n --stdout "$OUT_LOG" "build/macos-vhid-mouse/CS2 Virtual HID Mouse Lab.app" --args --probe-register
cat "$OUT_LOG"
rm -f "$OUT_LOG"
```

---

## 5. 测试与验证记录（2026-11-28，macOS 27.2.1 arm64）

按阶段要求，分别记录编译、无输入自测、设备注册及实际输入效果：

| 验证项目 | 状态 | 实测结果与说明 |
|---|---|---|
| **1. 编译结果** | **已验证（通过）** | 使用 Apple Swift 6.4（`-swift-version 6 -warnings-as-errors -O -target arm64-apple-macos15.0`）零警告编译通过；生成独立 `CS2 Virtual HID Mouse Lab.app` 并通过 `codesign --verify --deep --strict` 严格签名结构校验；构建脚本对未包含 `com.apple.developer.hid.virtual.device` 的描述文件能准确拦截并提示原因。 |
| **2. 无输入自测结果** | **已验证（通过）** | `--self-test` 全部通过（零系统输入）：<br>• 54 字节 USB HID 鼠标报告描述符语法与 5 字节帧位宽校验通过；<br>• 上移/下移/左移/右移/归零报告补码编码及 `±127`、按钮掩码越界拦截通过；<br>• 四方向分步位移累加精度、倒计时 `1–10 s`、位移量 `4–120`、持续时间 `50–1000 ms` 上限校验通过；<br>• 状态机默认静止、未注册拦截、重复点击防护、倒计时取消（零帧发出）、中途停止补零、重复释放幂等及退出清理全部通过。<br>另经 `open -W -n` 独立启动验证父进程为 `launchd [PID 1]`，已脱离宿主进程权限链。 |
| **3. 设备注册结果** | **未授权拦截路径已验证 / 真实内核注册未验证** | • **当前环境零输入探测（已验证）**：通过 LaunchServices 独立启动执行 `--probe-register`，`HIDVirtualDevice(properties:)` 按预期返回 `nil`，应用未崩溃并准确记录原因：缺少 Apple 批准的 `com.apple.developer.hid.virtual.device` 受限 Entitlement 与配套 Provisioning Profile。<br>• **具备受限 Entitlement 后的真实内核设备注册：未验证**（待提供含 `com.apple.developer.hid.virtual.device` 的 Apple Provisioning Profile 后执行）。 |
| **4. 实际输入效果** | **未验证** | • **macOS 桌面级上下左右光标位移效果：未验证**（待具备受限签名描述文件并经用户确认后执行桌面级验证）。<br>• **GeForce NOW (2.0.90.138) 游戏视角响应效果：未验证**（按当前阶段要求已暂停 GeForce NOW 实测）。 |
