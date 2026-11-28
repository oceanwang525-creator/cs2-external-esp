import AppKit
import Foundation

private enum CLIMode {
    case gui
    case help
    case selfTest
    case checkStatus(json: Bool)
    case probeRegister
}

private func parseArguments(_ rawArgs: [String]) throws -> CLIMode {
    // Ignore Finder/LaunchServices -psn_* argument when opened as .app
    let args = rawArgs.filter { !$0.hasPrefix("-psn_") }
    guard !args.isEmpty else {
        return .gui
    }

    if args.contains("--help") || args.contains("-h") {
        return .help
    }
    if args == ["--self-test"] {
        return .selfTest
    }
    if args == ["--check-status"] {
        return .checkStatus(json: false)
    }
    if args == ["--check-status", "--json"] || args == ["--json", "--check-status"] {
        return .checkStatus(json: true)
    }
    if args == ["--probe-register"] {
        return .probeRegister
    }

    throw NSError(
        domain: "CS2VirtualHIDMouseLab",
        code: 2,
        userInfo: [NSLocalizedDescriptionKey: "未知命令行参数：\(args.joined(separator: " "))（使用 --help 查看用法）"]
    )
}

private func printHelp() {
    print("""
    \(VirtualMouseIdentity.appDisplayName) — macOS CoreHID 虚拟 HID 鼠标独立实验程序

    用法：
      直接双击打开 "\(VirtualMouseIdentity.appDisplayName).app" 启动独立图形界面（默认保持静止，不自动发送任何输入）。

    无输入诊断与自测参数（均不发送任何鼠标移动事件）：
      --self-test             运行 HID 描述符、上下左右补码报告编码、安全上限及状态机无输入自测
      --check-status          检查当前进程独立性、签名、Provisioning Profile、Entitlement 与辅助功能状态
      --check-status --json   以 JSON 输出权限与签名快照
      --probe-register        仅尝试注册并立即释放 CoreHID 虚拟鼠标（零输入报告），验证系统创建结果
      --help, -h              显示此帮助信息
    """)
}

@MainActor
private func runMain() async -> Int32 {
    let mode: CLIMode
    do {
        mode = try parseArguments(Array(CommandLine.arguments.dropFirst()))
    } catch {
        FileHandle.standardError.write(Data((error.localizedDescription + "\n").utf8))
        return 2
    }

    switch mode {
    case .help:
        printHelp()
        return 0

    case .selfTest:
        do {
            let checks = try await SelfTestRunner.runAll()
            print("SELF-TEST PASSED (\(checks.count) 项检查全部通过，零系统输入):")
            for item in checks {
                print("  [PASS] \(item)")
            }
            return 0
        } catch {
            FileHandle.standardError.write(Data(("SELF-TEST FAILED: \(error.localizedDescription)\n").utf8))
            return 1
        }

    case .checkStatus(let asJSON):
        let snapshot = PermissionInspector.inspectCurrentProcess()
        if asJSON {
            let encoder = JSONEncoder()
            encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
            if let data = try? encoder.encode(snapshot),
               let text = String(data: data, encoding: .utf8) {
                print(text)
            }
        } else {
            let report = DiagnosticFormatter.formatTextReport(
                permissions: snapshot,
                phaseStatus: "未注册（仅诊断检查）",
                lastError: nil
            )
            print(report)
        }
        return 0

    case .probeRegister:
        let controller = ExperimentController()
        await controller.registerDevice()
        let snapAfterRegister = controller.snapshot
        let report = DiagnosticFormatter.formatTextReport(
            permissions: snapAfterRegister.permissions,
            phaseStatus: snapAfterRegister.phase.statusText,
            lastError: snapAfterRegister.lastErrorMessage
        )
        print(report)
        if snapAfterRegister.registrationInfo != nil {
            await controller.stopAndReleaseDevice()
            print("探测结果: CoreHID 虚拟设备创建成功，并已完成零输入立即释放。")
            return 0
        } else {
            print("探测结果: CoreHID 虚拟设备未能创建（符合预期或缺少受限签名授权，未产生任何输入）。")
            return 0
        }

    case .gui:
        let app = NSApplication.shared
        app.setActivationPolicy(.regular)
        let controller = ExperimentController()
        let delegate = LabAppDelegate(controller: controller)
        app.delegate = delegate
        app.run()
        return 0
    }
}

let exitCode = await runMain()
exit(exitCode)
