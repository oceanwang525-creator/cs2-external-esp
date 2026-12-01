# CS2 应用宝 Host

适用于 Apple Silicon Mac，通过腾讯应用宝的 Wine 环境启动后台 Host，并由 Mac 原生 Viewer 绘制透明叠加。需要已安装的应用宝、Steam 和 CS2。

1. 将 DMG 中的 **CS2 YYB Host.app** 拖入 Applications。
2. 通过腾讯应用宝启动 CS2，进入主菜单。
3. 打开 **CS2 YYB Host.app**。程序自动沿用正在运行的应用宝 Steam 环境，启动后台 Host、创建共享房间，再连接内置的 Mac Viewer。数据使用现有中继服务传输。
4. 回到游戏，叠加层自动跟随 CS2 窗口。Command+P 打开显示控制台，F6 切换叠加显示。通过菜单栏 CS2 菜单退出，后台 Host 随显示端退出。

本机配置保存在 `~/Library/Application Support/CS2 YYB Host/`。`runtime.log` 保存后台 Host 日志，`viewer.log` 保存显示端日志。会话文件在退出时清除。显示控制台沿用 Viewer 的本机外观设置。

应用包使用 ad-hoc 签名。实际游戏数据、透明叠加、全屏行为和热键效果需要在应用宝中验证，此版本作为预览版发布。

在终端中检查游戏进程和模块读取可运行以下命令。

```sh
"/Applications/CS2 YYB Host.app/Contents/MacOS/cs2-yyb-host" --probe-game
```

输出应包含 `CS2 process opened`、`client.dll module found, memory readable` 和 `engine2.dll module found, memory readable`。
