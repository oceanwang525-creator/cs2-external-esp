# Mac 应用宝 CS2 Host 使用教程

此安装包适用于 Apple Silicon Mac，最低 macOS 13。需要已安装腾讯应用宝，以及应用宝中的 Steam 和 CS2。

Host 使用原来的本地 ImGui 绘制和辅助菜单。在应用宝 Wine 环境中，绘制结果通过逐像素透明位图显示。默认启动本机模式。

## 安装

1. 打开 `CS2-YYB-Host-arm64-0.7.1.dmg`。
2. 将 **CS2 YYB Host.app** 拖到 **Applications**。
3. 更新已有版本时，先从菜单栏 **CS2 Host → 退出 Host** 关闭旧版本，再替换应用。

安装包采用 ad-hoc 签名，尚未经过 Apple 公证。遇到系统阻止打开的提示时，请保留具体提示，便于排查。

## 启动本地辅助

1. 打开腾讯应用宝，从应用宝启动 CS2。
2. 首次测试建议将游戏设为窗口化或无边框窗口化，进入有机器人的练习地图。
3. 打开 Applications 中的 **CS2 YYB Host.app**。启动器自动查找应用宝正在使用的 Wine 和 Steam 环境。
4. 等待初始化完成，回到游戏。按 **右侧 Shift** 打开或关闭原来的辅助菜单，外接键盘也可使用 **Insert**。
5. 在菜单左下方确认 **Enable** 已勾选。在 **Player** 页设置 **Box**、**Skeleton**、血量和其他显示选项。
6. 调整后再次按右侧 Shift 收起菜单，返回游戏操作。

本地绘制直接由 Host 完成。该流程使用菜单中的 Player、Combat、World、Settings 等原有页面。各功能在应用宝中的运行效果以实测为准。

## 退出

点击 Mac 菜单栏的 **CS2 Host → 退出 Host**。

带 **End** 键的键盘也可沿用原程序的 End 退出方式。修改设置后，先收起一次辅助菜单，使程序按原有逻辑保存配置。

## 按需使用 Host 共享

需要共享数据时，在原辅助菜单中打开 **Host** 页，设置服务器并启动共享。房间号与 Viewer key 提供给原有的 GeForce NOW Viewer。

本版本的 Viewer 沿用此前的 GeForce NOW 功能。

## 配置与排查

本机文件保存在 `~/Library/Application Support/CS2 YYB Host/`。

- `config.json` 保存本机辅助配置。
- `runtime.log` 保存应用宝引擎和 Host 运行日志。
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

Host 自身的无游戏绘制自检已在应用宝 Wine 中通过，验证了 Direct3D 绘制、透明像素和逐像素窗口提交。完整游戏内的方框、骨骼、菜单交互、全屏和各项 Combat 功能尚待验证。本版本以 pre-release 发布。
