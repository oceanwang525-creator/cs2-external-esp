# cs2-remote-viewer

Standalone viewer for the remote ESP. It renders an overlay from a host's
snapshots and **never opens a handle to the game** — no offsets, no memory
reads, no injection.

On Windows it uses a layered, click-through, always-on-top window with
per-pixel alpha. On macOS it uses a transparent AppKit overlay. Both platforms
can follow the native GeForce NOW client or a manually selected window.

The host is the C++ application (`cs2-external-esp.exe`, Host tab). This binary
is the viewer.

## 0.6.8 测试版目标锁定与范围圈

修复 macOS 焦点检查把 GeForce NOW 顶部工具栏误认为游戏窗口的问题。焦点检查会识别工具栏后方的映射窗口，并支持全屏高层窗口。回归自测覆盖 44 px 工具栏、普通窗口、高层窗口、前方其他游戏尺寸窗口和切换应用等情况。当前版本仍需验证 GeForce NOW 实际接受鼠标输入及锁定效果。

默认面板显示启用开关、锁定总开关键、触发按键、范围、范围圈开关、瞄准部位、灵敏度和目标保持。其他参数收在默认折叠的「更多设置」中。默认锁定总开关键为 F7，按一下启用、再按一下关闭。启用后按住鼠标右键触发，可在面板选择其他按键并保存，松开即停止。

可在启动页点击「显示控制台」，提前配置参数。连接房间并开始覆盖窗口后，打开控制台（Windows 为 Ctrl+P，macOS 为 ⌘P），点击「锁定设置…」并启用锁定。修改后点击「应用并保存」。参数保存在本机 `target-lock.json`，启动时启用开关恢复关闭。主控制台保留快捷启停开关，F12 随时关闭锁定（macOS 媒体功能键模式下可能需要 Fn+F12）。

| 设置 | 功能与范围 |
| --- | --- |
| 启用锁定 | 默认关闭，按住所选触发键时修正鼠标 |
| 锁定总开关键 | 默认 F7，可选择 F1–F11、A–Z、0–9、鼠标中键或侧键 1/2，也可选择不使用快捷键。按一次切换，长按只切换一次 |
| 触发键 | 鼠标右键、左键、中键、侧键 1/2、Alt / Option、Shift、Ctrl / Control、空格 |
| 瞄准部位 | 头部、颈部、胸部，需要主机提供对应骨骼 |
| 保持当前目标 | 默认开启。关闭后每份新快照选择准星范围内最近的存活敌人 |
| 游戏灵敏度 | 0.1–10，默认 2.5，与实际 CS2 设置匹配 |
| 锁定半径 | 1–30°，默认 5°，以相机前向的圆锥角度筛选 |
| 平滑时间 | 0–500 ms，默认 120。0 为直接修正，位移上限始终生效 |
| 单帧位移上限 | 1–100 counts，默认 24 |
| 中心死区 | 0–2°，默认 0，须小于半径。进入死区后保持目标并停止修正 |
| 数据过期时间 | 50–500 ms，默认 150，自最新快照接收时刻计时 |
| 水平、垂直系数 | 0.001–1，默认 m_yaw = m_pitch = 0.022 |
| 显示范围圈 | 独立开关，默认开启，可在锁定关闭时预览范围 |
| 标记当前目标 | 独立开关，在所选部位显示圆形标记和短十字 |
| 显示锁定状态 | 独立控制叠加层状态文字，详细设置面板保留运行状态 |
| 范围圈外观 | #RRGGBB 颜色、0–100% 不透明度、1–4 显示像素线宽 |

更改总开关键后点击「应用并保存」，关闭设置和控制台后使用。查看端编辑面板内、组合键按下期间和映射未启动时会跳过快捷键。Windows 的 F8/F9 已用于切换视角和启动页，选择这些键会显示冲突提示。锁定总开关键和自定义映射总开关键相同时会提示重新选择。F12 始终用于关闭锁定。macOS 媒体功能键模式下使用 F 键可能需要同时按 Fn。

Windows 使用骨骼投影数组复用、窗口位置缓存和约 30 FPS 按需绘制，锁定输入独立轮询。

范围圈以映射视口中心为准，随当前玩家的 FOV、开镜、画面比例和窗口尺寸重新计算。圆锥筛选与投影范围使用相同角度定义，横纵投影比例不一致时范围显示为椭圆。关闭范围圈后锁定逻辑继续使用已设置半径。关闭目标保持会在候选排序变化时切换到更靠近准星的目标。

松开触发键、切换窗口、打开控制台、隐藏映射、玩家死亡、中继断开或数据过期时停止输出。每个主机快照只消费一次，重复包也会跳过。目标死亡、缺失或离开范围时重新选择。恢复默认按钮填入默认参数，点击应用后生效。输入无效时保留上次应用的配置并显示错误。

Windows viewer 通过 SendInput 输出，ZIP 附带独立 Windows Mouse Probe。macOS viewer 通过 CGEvent 输出，需要为独立的 CS2 Remote Viewer 应用授予辅助功能权限，读取按键可能还需要输入监控权限。授权后重新启动应用。运行不依赖 ChatGPT 控制窗口。

目标筛选使用队伍、存活状态、所选骨骼和角度，当前主机数据缺少逐视角遮挡信息，可能选中墙后的目标。网络与视频延迟、缩放灵敏度、指针加速和修改过的游戏系数均需实机校准。Windows/macOS 真实鼠标移动、实时主机联动与 GeForce NOW 接受输入及游戏内锁定效果仍待验证，历史 macOS CGEvent 探测未观察到明确镜头转动。

自动测试包含开关键去重、面板/组合键门控、改键时保持状态、配置兼容加载与校验、目标保持/重新选择、部位选择、平滑、位移上限、死区、超时、重复包和范围绘制开关。几何测试覆盖多种视场角、仰俯角及宽高比，核对圆锥边界与绘制范围。打包阶段执行双平台原生设置控件往返、全部触发与总开关按键选项及展开/折叠自测，macOS 另执行窗口跟随自测，全程零鼠标输出。

macOS 安装包为 ad-hoc 签名且未经公证，Windows 程序未签名。DMG 附带的独立 CoreHID Lab（macOS 15+）仍需 Apple 批准的虚拟设备 entitlement、匹配描述文件与签名才能注册真实设备。Windows VHF 驱动仍在研究阶段。验证报告与 SHA256 清单随 Release 提供。

## Run (Windows, GeForce NOW viewer 0.6.8)

Build for Windows 10/11 x64 with `GOOS=windows GOARCH=amd64 CGO_ENABLED=0`.
The native GeForce NOW application is the automatic overlay target.

1. Enter **Server**, **Room code** and **Viewer key** from the Windows host.
2. Click **Connect**, choose the camera player, then **Start overlay**.
3. Automatic GeForce NOW detection is enabled by default. The mapping session
   waits while its target is missing, minimized or on another virtual desktop.
4. **Ctrl+P** opens display controls. Choose the camera player in the persistent
   list, toggle boxes/health/skeleton/names/teammates, set opacity and edit RGB colors.
5. **F8** cycles camera players. **F9** restores the launcher. **End** exits.

The minimized launcher remains available in the Windows taskbar. Restoring it
returns to connection and target settings. Its **显示控制台** button provides
access when a shortcut is occupied. Closing the launcher exits the viewer.

Camera selection uses the chosen player's EyePos, EyeAngles and Fov from
received snapshots. The selection follows SteamID across slot changes.
Missing players retain a waiting selection until they return.

The overlay follows the target client rectangle and centered aspect-fit stream.
Choose an explicit aspect ratio or top inset when the stream uses different
cropping. Changes to target and ratio settings apply on **Start overlay**.
Uncheck automatic targeting to use the manual window list and **Refresh**.

Appearance is saved to `%APPDATA%\cs2-remote-viewer\appearance.json`.
The existing connection settings continue to use `config.json` in that folder.
Colors accept six-digit RGB values such as `#50A0FF`. Click **应用颜色** to apply.
Opacity changes apply immediately and are saved after dragging pauses.
The **隐藏映射 / 显示映射** button toggles the entire overlay. Controls remain
available while the overlay is hidden. The toggle state lasts for the current run.
**F6** is the default global overlay master shortcut. In the controls panel,
click the **映射总开关键** field, press the desired key combination, and click
**保存按键**. The binding is saved to `hotkeys.json` and restored on the next run.
Occupied or reserved shortcuts show an error. Holding the shortcut toggles once.

On macOS, open controls with **Command+P** and click the shortcut button beside
**映射总开关键**. Press the desired combination to save it, or **Escape** to cancel.
The macOS default is also **F6**, which may require **fn+F6** depending on keyboard
settings. Its binding is stored in the app's preferences.

The **数据同步延迟** slider buffers camera and bone snapshots together using host
timestamps. Its range is 0–250 ms, with a 35 ms experimental default. Increasing
the value adds display latency. A value of 0 displays the latest received frame.
Windows saves this setting in `display-sync.json`; macOS uses the app preference
`DisplaySyncDelayMS`. Actual GeForce NOW alignment needs gameplay verification.
The protocol currently carries another player's EyePos, EyeAngles and Fov.
Reproducing that player's full firing camera motion requires additional rendered
camera data. Synthetic interpolation tests cover timing and projection behavior.

Local Windows builds can be cross-compiled on macOS. GitHub verification runs
viewer tests and builds natively on Windows x64 and macOS arm64, alongside relay
and C++ protocol tests. Release packaging depends on these checks passing.
Windows mouse interaction, global hotkeys, virtual desktops, multiple monitors
and GeForce NOW fullscreen behavior still require gameplay runtime verification.

## Run (macOS)

Same flow, native AppKit controls:

1. **Server / Room code / Viewer key** — `Cmd+V` pastes.
2. **Connect**.
3. **Camera player** — choose the player's viewpoint to render.
4. Automatic GeForce NOW targeting is enabled by default. Disable it to select
   an overlay window manually.
5. **Start overlay**.

The overlay is a borderless, transparent, click-through window at
`NSScreenSaverWindowLevel`. Its frame is re-read from the chosen window every
frame, so it follows moves and resizes live (a brief lookup miss keeps the
last rect instead of flashing full screen). A **CS2** menu bar
item brings the launcher back or quits.

CS2 does not run on macOS, so this overlays other windows (streams, captures);
the Windows build is the one that overlays the game.

On Windows `F9` reopens the connect window (to change room), `END` quits.
The overlay itself is click-through, which is why the connect window exists.

Command-line flags are optional, for scripting:

```sh
./cs2-remote-viewer --room ABC234 --key <viewerKey>          # skip the window
./cs2-remote-viewer --room ... --key ... --me 76561198000000000
./cs2-remote-viewer --room ... --key ... --me "player name"
./cs2-remote-viewer --room ... --key ... --me-index 4
./cs2-remote-viewer --pick 3            # testing: auto-select the 4th player
```

Saved settings live in:

- Windows: `%APPDATA%\cs2-remote-viewer\config.json`
- macOS: `~/Library/Application Support/cs2-remote-viewer/config.json`

Controls:

| | Windows overlay | macOS window |
|---|---|---|
| next player | `F8` | select in the Command+P controls panel |
| quit | `END` | CS2 menu bar item |

On Windows the overlay targets GeForce NOW automatically. The launcher can
switch to manual targeting, and `--rect` selects a fixed rectangle:

```sh
./cs2-remote-viewer --room ... --key ... --rect 0,0,1920,1080
```

Relay URL defaults to `wss://cs2.kjt.lol/ws`; set `CS2ESPSERVER` or pass
`--server` to override:

```sh
CS2ESPSERVER=ws://192.168.1.110:8080/ws ./cs2-remote-viewer --room ... --key ...
```

## Smoke test

`--seconds N` quits on its own and prints counters plus a projection summary:

```sh
./cs2-remote-viewer --seconds 10 --room ABC234 --key ...
```

```
summary: frames=150 bytes=283800 gaps=0 players=10 you="selftest0" projected=9 on_screen=6 camera_error=0.000000
```

`camera_error` compares the matrix built from the host's camera block with the
host's real `view_matrix` (rows 0, 1 and 3). It should be 0 when the host is
the C++ implementation.

## Build

### Experimental macOS mouse input probe

The standalone probe works without a host connection. Build and inspect it with:

```sh
swiftc -O scripts/gfn_mouse_probe.swift -o /tmp/gfn-mouse-probe
/tmp/gfn-mouse-probe --check
/tmp/gfn-mouse-probe --help
```

Run these commands from the repository root. To test, enter a CS2 practice map,
close the game menus, then run `/tmp/gfn-mouse-probe --run --dx 40 --delay 5`
and switch back to GeForce NOW during the countdown. Use `--dx -40` for the
opposite direction or `--dx 0 --dy 40` for vertical movement. Event posting needs
macOS Accessibility permission. The probe stops if the foreground process changes.
Confirm movement by observing the game camera. A successful event submission
only confirms that the tool called the event posting API. Gameplay acceptance,
movement calibration and target tracking still require runtime verification.

`--tap hid|session|annotated` selects the Quartz event posting location.
`--activate` asks the program to bring the running GeForce NOW app forward
before the countdown. Permissions belong to the launching app or terminal;
check the actual process ancestry when diagnosing authorization failures.

The November 28, 2026 development-host experiment used macOS 27.2.1 and
GeForce NOW 2.0.90.138 in a CS2 practice map. HID posting with horizontal totals
of 40 and 200, session posting with a horizontal total of 200, and annotated
session posting with a vertical total of 120 completed their API calls.
Visual comparisons showed no clear corresponding camera rotation. Escape
input through the development computer-control tool opened the game menu.
These observations leave the cause of the mouse behavior unresolved.
Independent application launch, virtual HID registration and gameplay acceptance
remain pending. The user paused further GeForce NOW testing after this run.

### Experimental standalone macOS virtual HID mouse lab

For host-independent virtual HID mouse compatibility testing using Apple's
`CoreHID` (`HIDVirtualDevice`), see [`macos-vhid-mouse/README.md`](../macos-vhid-mouse/README.md)
and build with `./macos-vhid-mouse/build.sh`. Real virtual HID device creation on
SIP-enabled macOS requires an Apple-provisioned `com.apple.developer.hid.virtual.device`
entitlement; desktop movement and GeForce NOW runtime effects remain unverified.

### Experimental Windows 10/11 x64 `SendInput` relative mouse probe

`viewer/mousectl` provides a unified cross-platform relative mouse control
interface (`MoveRelative`, `Status`, `Stop`, `Resume`, `Close`) backed by Win32
`SendInput` on Windows (`CGO_ENABLED=0`) and Quartz `CGEvent` on macOS, exposed
to the viewer through `viewer/mouse_control.go`.

Build the standalone Windows 10/11 x64 `SendInput` comparison tool from `viewer/`:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/cs2-win-mouse-probe.exe ./cmd/win-mouse-probe
```

On Windows 10/11 x64, `cs2-win-mouse-probe.exe` embeds an `asInvoker` manifest
so standard users can launch it directly without Administrator elevation:

- Double-click `cs2-win-mouse-probe.exe` for the native Win32 GUI. It starts
  idle (zero mouse input), inspects its own process token / Integrity Level /
  UIPI status, and runs bounded horizontal (`±dx`) or vertical (`±dy`) relative
  movements only when triggered by the user, with countdown (`1–10 s`), finite
  step limits, `F12` / button stop, and 3-way readout (`SendInput`, cursor delta,
  `WM_INPUT` Raw Input).
- CLI verification flags: `cs2-win-mouse-probe.exe --self-test` and
  `cs2-win-mouse-probe.exe --check` perform zero-input self-tests and environment
  checks.

Cross-compilation, Win32 x64 ABI layout assertions, PE manifest verification and
unit self-tests passed on the macOS build host; native Windows 10/11 x64 runtime
execution and GeForce NOW gameplay tests (currently paused) remain pending. For
full architecture details, Windows Virtual HID Framework (VHF) driver signing /
installation / privilege requirements, and the dual-platform verification table,
see [`docs/windows-mouse-input-and-vhf.md`](../docs/windows-mouse-input-and-vhf.md).

### Viewer build

```sh
./build.sh
# or
go build -o cs2-remote-viewer .
```

Cross-compiles:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o cs2-remote-viewer.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o cs2-win-mouse-probe.exe ./cmd/win-mouse-probe
GOOS=darwin  GOARCH=arm64 go build -o cs2-remote-viewer-macos-arm64 .
```

`darwin/amd64` needs an Intel Mac or a matching cgo cross-compilation setup
for the native AppKit bridge.

## Layout

```
protocol.go            CS2R v2 parser, mirrors src/net/protocol.hpp
camera.go              view matrix + projection, mirrors src/net/camera.hpp
relay.go               websocket client, reconnect, latest-frame store
scene.go               drawing logic shared by both canvases
canvas_windows.go      layered click-through overlay (Win32 + GDI, no cgo)
canvas_darwin.go       AppKit launcher + Core Graphics overlay (cgo)
ui_darwin.m            Objective-C bridge for the above
mouse_control.go       viewer entry point for unified cross-platform mouse control
mousectl/              Windows (SendInput) + macOS (CGEvent) relative mouse backend & runner
cmd/win-mouse-probe/   standalone Windows 10/11 x64 SendInput comparison GUI/CLI probe
main.go                flags, player selection, summary
*_test.go              golden frame, truncation, mutation fuzz, camera parity, Win32 x64 ABI
```

## Notes

- The Windows overlay draws into a 32-bit DIB and presents it with
  `UpdateLayeredWindow`. GDI text is drawn on black, then its alpha is derived
  from brightness, so glyphs composite correctly over the game.
- Everything received from the relay is treated as hostile: sizes, counts,
  bone masks and floats are validated before use.
