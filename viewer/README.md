# cs2-remote-viewer

Standalone viewer for the remote ESP. It renders an overlay from a host's
snapshots and **never opens a handle to the game** — no offsets, no memory
reads, no injection.

On Windows it uses a layered, click-through, always-on-top window with
per-pixel alpha. On macOS it uses a transparent AppKit overlay. Both platforms
can follow the native GeForce NOW client or a manually selected window.

The host is the C++ application (`cs2-external-esp.exe`, Host tab). This binary
is the viewer.

## 0.6.4 测试版目标锁定

启动 viewer，连接中继房间并开始覆盖窗口。打开显示控制台（Windows 为 Ctrl+P，macOS 为 ⌘P），选择你实际控制的玩家视角，勾选「目标锁定」。填写与 CS2 一致的游戏灵敏度，默认 2.5，支持 0.1–10。锁定半径以视角夹角的度数计算，默认 5°，支持 1–30°。

目标窗口在前台时，按住鼠标右键选择半径内最近的存活敌方头部并保持跟随。松开右键释放目标。F12 取消锁定开关（macOS 媒体功能键模式下可能需要 Fn+F12）。窗口切换、隐藏映射、玩家死亡、目标离开半径、数据超过 150 ms 或中继断开时停止输出。每份新快照只修正一次，单步最多 24 counts，采用平滑修正。锁定开关每次启动和返回启动器时恢复关闭。

角度换算采用 CS2 默认 `m_yaw = m_pitch = 0.022`，使用修改过的系数、缩放灵敏度或系统指针加速时需实机校准。服务器的 spotted 标志没有提供逐视角遮挡信息，当前选择器按队伍、存活状态、头骨与角度筛选，可能选择墙后的目标。测试版使用 host 传来的选定玩家眼睛位置和朝向，网络与视频延迟会影响反馈效果。

Windows viewer 通过 `SendInput` 输出，压缩包中附带独立 Windows Mouse Probe。macOS viewer 通过 `CGEvent` 输出，需要为独立的 CS2 Remote Viewer 应用授予辅助功能权限，读取按键状态可能还需要输入监控权限。授权后重新启动应用。

DMG 同时包含独立 CoreHID Lab（macOS 15+）。其默认 ad-hoc 构建用于诊断与自检，创建真实虚拟设备仍需 Apple 批准的 `com.apple.developer.hid.virtual.device` entitlement、匹配的描述文件与签名。viewer 当前使用 CGEvent，Windows 虚拟 HID 驱动尚在研究阶段。

自动测试覆盖锁定选择、持续目标、角度方向与环绕、位移限制、重复快照、失焦/松键/过期/断线停止、输入错误与资源释放，使用模拟鼠标完成。CI 运行 Windows x64 与 macOS arm64 测试、静态检查、打包和工具自检。真实 Windows/macOS 鼠标移动、实时 host 联动、GeForce NOW 接受输入和锁定效果仍待验证。历史 macOS CGEvent 探测未观察到明确的游戏镜头转动。

macOS 安装包为 ad-hoc 签名且未经公证，Windows 可执行文件未签名。附带 `verification-*.json` 与 SHA256 清单记录构建提交和剩余验证范围。

## Run (Windows, GeForce NOW viewer 0.6.4)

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
