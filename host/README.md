# Mac 应用宝 CS2 Host 使用教程

此安装包适用于 Apple Silicon Mac，最低 macOS 13。需要已安装腾讯应用宝，以及应用宝中的 Steam 和 CS2。

Host 使用原来的本地 ImGui 绘制和辅助菜单。在应用宝 Wine 环境中，绘制结果通过逐像素透明位图显示。默认启动本机模式。

## 安装

推荐使用一键安装包 `CS2-YYB-Host-arm64-0.8.1.pkg`：

1. 双击 `.pkg`，按安装器提示完成安装。
2. 安装后打开 **CS2 YYB Host.app**。
3. 启动向导会自动检查系统、应用宝、Steam、CS2 和配置。
4. 点击 **一键检查并启动**。如果游戏还没启动，向导会打开应用宝并等待 CS2。

也可以继续使用 `CS2-YYB-Host-arm64-0.8.1.dmg`，把 **CS2 YYB Host.app** 拖到 **Applications**。

更新已有版本时，先从菜单栏 **CS2 Host → 退出 Host** 关闭旧版本，再安装或替换应用。旧配置会保留。

安装包采用 ad-hoc 签名，尚未经过 Apple 公证。遇到系统阻止打开的提示时，请保留具体提示，便于排查。

## 启动本地辅助

1. 打开腾讯应用宝，从应用宝启动 CS2。
2. 进入有机器人的练习地图。
3. 打开 Applications 中的 **CS2 YYB Host.app**。启动向导自动查找应用宝正在使用的 Wine 和 Steam 环境；也可以点击 **打开应用宝**。
4. 点击 **一键检查并启动**，等待初始化完成，回到游戏。按 **右侧 Shift** 或 **Command+P** 打开或关闭原来的辅助菜单，也可以点击菜单栏 **CS2 Host → 显示／隐藏辅助菜单**。外接键盘也可使用 **Insert**。
5. 在菜单左下方确认 **Enable** 已勾选。在 **Player** 页设置 **Box**、**Skeleton**、血量和其他显示选项。
6. 调整后再次按快捷键收起菜单，返回游戏操作。

本地绘制直接由 Host 完成。该流程使用菜单中的 Player、Combat、World、Settings 等原有页面。各功能在应用宝中的运行效果以实测为准。

右侧 Shift 由 Mac 启动器读取，Command+P 使用系统热键。菜单栏入口可在快捷键失效时使用。Command+P 仅在游戏或 Host 获得焦点时注册。

## 全屏与窗口切换

Host 每帧检查游戏客户区的位置和尺寸，并在游戏重建窗口后重新查找窗口。切换游戏内的窗口化、无边框和全屏模式后，可等待窗口切换完成再打开辅助菜单。

0.8.1 不再把叠加窗口设置为全局置顶，而是把叠加窗口挂到游戏窗口下，作为游戏的从属窗口。这样应用宝 Wine 不会把叠加窗口反复提升为 floating window。叠加窗口仍只在游戏客户区稳定 80ms 后移动一次，界面切换期间也不会反复抢焦点。若窗口初始化失败，Host 会自动用兼容窗口模式重试。打开菜单时会强制显示叠加窗口，避免全屏切换后菜单被隐藏。

## 延迟优化

0.8.1 只把 ImGui 实际绘制区域的变化像素回读并提交到透明窗口，不再每帧复制整张屏幕。没有方框或菜单时不会重复提交透明画面。人物位置和骨骼刷新间隔从 5ms 降到 2ms。叠加窗口不再无限制排队：开启 VSync 时按 8ms、关闭时按 4ms 的帧预算运行，减少叠加画面落后人物一帧的情况。

## 退出

点击 Mac 菜单栏的 **CS2 Host → 退出 Host**。

带 **End** 键的键盘也可沿用原程序的 End 退出方式。修改设置后，先收起一次辅助菜单，使程序按原有逻辑保存配置。

## 按需使用 Host 共享

需要共享数据时，在原辅助菜单中打开 **Host** 页，设置服务器并启动共享。房间号与 Viewer key 提供给原有的 GeForce NOW Viewer。

本版本的 Viewer 沿用此前的 GeForce NOW 功能。

## 配置与排查

本机文件保存在 `~/Library/Application Support/CS2 YYB Host/`。

- `config.json` 保存本机辅助配置。
- `config.invalid.json` 是损坏配置的备份，仅在首次修复时生成。
- `runtime.log` 保存应用宝引擎和 Host 运行日志。
- `host-control.txt` 由启动器更新，传递菜单开关和前台状态。
- `scripts/themes.sl` 是随包提供的主题脚本。

提示先启动 CS2 时，请确认游戏是从腾讯应用宝启动，且已进入主菜单。若菜单已出现但人物方框没有显示，请检查 Enable、Box 等开关和当前地图状态。

若仍有黑屏、闪烁或退出问题，先从菜单栏退出 Host，再保留 `runtime.log` 和问题截图。日志可能包含会话连接信息，分享前需脱敏。

可在终端执行以下诊断命令，检查游戏进程、模块和读取权限。

```sh
"/Applications/CS2 YYB Host.app/Contents/MacOS/cs2-yyb-host" --probe-game
```

正常结果包含 `CS2 process opened`、`client.dll module found, memory readable` 和 `engine2.dll module found, memory readable`。

CS2 关闭时，可保持应用宝 Steam 打开，再运行 Host 绘制自检。该检查短暂创建一个小窗口，验证 Host 自身的 Direct3D 绘制、透明像素和逐像素窗口提交。

```sh
"/Applications/CS2 YYB Host.app/Contents/MacOS/cs2-yyb-host" --render-self-test
```

成功时输出 `Host layered rendering self-test passed`。

## 本版本验证范围

已在本机验证应用宝 Wine 中的 Windows Host 启动、CS2 进程打开，以及 client.dll、engine2.dll 的读取。GitHub 验证覆盖 Windows Host 构建与诊断、进程读取回归、缺失字体回退，以及现有 Viewer 和中继测试。

0.8.1 的绘制自检增加隐藏后连续提交、重新显示、调整尺寸和局部重绘检查。控制消息回归测试覆盖菜单切换去重、累计按键、前台状态和消息过期。一键向导覆盖环境检查、推荐配置生成和启动前检查。具体测试结果随 Release 发布说明记录，完整游戏内的方框、骨骼、菜单交互、全屏和各项 Combat 功能以本机实测为准。本版本以 pre-release 发布。
