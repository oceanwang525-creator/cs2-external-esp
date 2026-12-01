# CS2 应用宝 Host

适用于 Apple Silicon Mac，通过腾讯应用宝的 Wine 环境启动 Windows Host。需要已安装的应用宝、Steam 和 CS2。

1. 将 DMG 中的 **CS2 YYB Host.app** 拖入 Applications。
2. 通过腾讯应用宝启动 CS2，进入主菜单。
3. 打开 **CS2 YYB Host.app**。程序自动沿用正在运行的应用宝 Steam 环境，启动 Host 自身的本地 ESP 绘制和辅助菜单。
4. 右 Shift 或 Insert 打开辅助菜单。Host 页可按需开启共享并显示房间信息。End 退出。

本机配置保存在 `~/Library/Application Support/CS2 YYB Host/`。`runtime.log` 保存应用宝引擎的运行日志。房间连接信息只用于当前会话。

应用包使用 ad-hoc 签名。Host 在 Wine 下通过逐像素透明位图显示其自身的 ImGui 绘制。实际游戏数据、透明叠加、全屏行为和热键效果需要在应用宝中验证，此版本作为预览版发布。

在终端中检查游戏进程和模块读取可运行以下命令。

```sh
"/Applications/CS2 YYB Host.app/Contents/MacOS/cs2-yyb-host" --probe-game
```

输出应包含 `CS2 process opened`、`client.dll module found, memory readable` 和 `engine2.dll module found, memory readable`。需要本机显示模式时，可使用 `--mode=local` 启动。
