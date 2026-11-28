//go:build !windows

package main

import (
	"context"
	"fmt"
	"runtime"

	"github.com/koboshchan/cs2-remote-viewer/mousectl"
)

func runPlatformZeroInputSelfTest() error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	ctrl, err := mousectl.NewController(mousectl.Options{})
	if err != nil {
		return fmt.Errorf("macOS 控制器零输入自检失败: %w", err)
	}
	defer ctrl.Close()
	if err := ctrl.MoveRelative(0, 0); err != nil {
		return err
	}
	if err := ctrl.Stop(); err != nil {
		return err
	}
	return ctrl.Close()
}

func runPlatformCheck(_ probeOptions) error {
	return fmt.Errorf("win-mouse-probe 为 Windows 10/11 x64 专用工具（当前主机 %s/%s，请使用 GOOS=windows GOARCH=amd64 CGO_ENABLED=0 构建并在 Windows 运行）", runtime.GOOS, runtime.GOARCH)
}

func runPlatformCLI(_ context.Context, _ probeOptions) error {
	return fmt.Errorf("win-mouse-probe 为 Windows 10/11 x64 专用工具（当前主机 %s/%s）", runtime.GOOS, runtime.GOARCH)
}

func runPlatformGUI(_ context.Context, _ probeOptions) error {
	return fmt.Errorf("win-mouse-probe 图形界面需在 Windows 10/11 x64 运行（当前主机 %s/%s）", runtime.GOOS, runtime.GOARCH)
}
