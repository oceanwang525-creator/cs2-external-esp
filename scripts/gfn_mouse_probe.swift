import AppKit
import CoreGraphics
import Foundation

// Build with swiftc -O scripts/gfn_mouse_probe.swift -o /tmp/gfn-mouse-probe
// --check only inspects permissions. --run explicitly enables event posting.
struct ProbeOptions {
    var run = false
    var activate = false
    var dx = 40
    var dy = 0
    var steps = 20
    var delay = 5.0
    var tap = CGEventTapLocation.cghidEventTap
    var tapName = "hid"

    init(arguments: [String]) throws {
        var index = 0
        while index < arguments.count {
            let flag = arguments[index]
            switch flag {
            case "--run": run = true
            case "--activate": activate = true
            case "--check": break
            case "--dx", "--dy", "--steps", "--delay", "--tap":
                index += 1
                guard index < arguments.count else {
                    throw ProbeError.message("\(flag) 缺少数值")
                }
                let value = arguments[index]
                switch flag {
                case "--dx": dx = try Self.integer(value)
                case "--dy": dy = try Self.integer(value)
                case "--steps": steps = try Self.integer(value)
                case "--tap":
                    let taps: [String: CGEventTapLocation] = [
                        "hid": .cghidEventTap,
                        "session": .cgSessionEventTap,
                        "annotated": .cgAnnotatedSessionEventTap,
                    ]
                    guard let location = taps[value] else {
                        throw ProbeError.message("tap 必须为 hid、session 或 annotated")
                    }
                    tap = location
                    tapName = value
                default:
                    guard let seconds = Double(value), seconds.isFinite else {
                        throw ProbeError.message("倒计时必须是有限数值")
                    }
                    delay = seconds
                }
            default: throw ProbeError.message("未知参数 \(flag)")
            }
            index += 1
        }
        guard (-400...400).contains(dx), (-400...400).contains(dy),
              (1...100).contains(steps), (0...30).contains(delay) else {
            throw ProbeError.message("dx/dy 范围为 -400…400，steps 为 1…100，delay 为 0…30 秒")
        }
        guard !run || dx != 0 || dy != 0 else {
            throw ProbeError.message("测试位移不能同时为零")
        }
    }

    private static func integer(_ value: String) throws -> Int {
        guard let number = Int(value) else {
            throw ProbeError.message("无效整数 \(value)")
        }
        return number
    }
}

enum ProbeError: Error {
    case message(String)
}

@MainActor
func runProbe(_ options: ProbeOptions) throws {
    let permitted = CGPreflightPostEventAccess()
    print("鼠标事件发送权限 \(permitted ? "已授权" : "待授权")")
    guard options.run else { return }
    guard permitted else {
        throw ProbeError.message("请在系统设置的隐私与安全性 → 辅助功能（部分系统为设备控制和数据访问）中授权实际启动此工具的 App 或终端，再重试")
    }

    if options.activate {
        guard let application = NSWorkspace.shared.runningApplications.first(where: {
            $0.bundleIdentifier == "com.nvidia.gfnpc.mall"
        }), application.activate(options: []) else {
            throw ProbeError.message("无法激活 GeForce NOW，请手动切到游戏后重试")
        }
        RunLoop.current.run(until: Date(timeIntervalSinceNow: 0.5))
    }

    print("\(options.delay) 秒后发送 dx=\(options.dx)，dy=\(options.dy)，共 \(options.steps) 步。请切到 GeForce NOW 游戏画面。")
    fflush(stdout)
    Thread.sleep(forTimeInterval: options.delay)

    guard let target = NSWorkspace.shared.frontmostApplication,
          ["com.nvidia.gfnpc.mall", "com.nvidia.nvcontainer"].contains(target.bundleIdentifier ?? "") else {
        throw ProbeError.message("GeForce NOW 当前不在前台，测试已停止")
    }
    guard let source = CGEventSource(stateID: .hidSystemState) else {
        throw ProbeError.message("无法创建鼠标事件源")
    }
    print("前台进程 \(target.bundleIdentifier ?? "unknown")，PID=\(target.processIdentifier)，投递位置 \(options.tapName)")
    var sentX = 0
    var sentY = 0
    for step in 1...options.steps {
        guard NSWorkspace.shared.frontmostApplication?.processIdentifier == target.processIdentifier,
              !target.isTerminated else {
            throw ProbeError.message("前台应用已切换，已发送 dx=\(sentX)，dy=\(sentY)，测试停止")
        }
        let nextX = Int((Double(options.dx) * Double(step) / Double(options.steps)).rounded())
        let nextY = Int((Double(options.dy) * Double(step) / Double(options.steps)).rounded())
        let stepX = nextX - sentX
        let stepY = nextY - sentY
        if stepX != 0 || stepY != 0 {
            guard let cursor = CGEvent(source: nil)?.location else {
                throw ProbeError.message("无法读取鼠标位置")
            }
            let position = CGPoint(x: cursor.x + Double(stepX), y: cursor.y + Double(stepY))
            guard let event = CGEvent(mouseEventSource: source, mouseType: .mouseMoved,
                                      mouseCursorPosition: position, mouseButton: .left) else {
                throw ProbeError.message("无法创建鼠标移动事件")
            }
            event.setIntegerValueField(.mouseEventDeltaX, value: Int64(stepX))
            event.setIntegerValueField(.mouseEventDeltaY, value: Int64(stepY))
            event.post(tap: options.tap)
        }
        sentX = nextX
        sentY = nextY
        Thread.sleep(forTimeInterval: 0.01)
    }
    print("事件已提交 dx=\(sentX)，dy=\(sentY)。请观察游戏视角是否转动，客户端接收结果需通过画面确认。")
}

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments.contains("--help") || arguments.contains("-h") {
    print("""
    GeForce NOW macOS 鼠标位移实验工具
    编译 swiftc -O scripts/gfn_mouse_probe.swift -o /tmp/gfn-mouse-probe
    检查 /tmp/gfn-mouse-probe --check
    右移 /tmp/gfn-mouse-probe --run --dx 40 --dy 0 --delay 5
    左移 /tmp/gfn-mouse-probe --run --dx -40 --dy 0 --delay 5
    下移 /tmp/gfn-mouse-probe --run --dx 0 --dy 40 --delay 5
    可选 --steps 20，每步间隔 10 ms。dx/dy 为事件位移单位。
    可选 --tap hid|session|annotated，默认 hid，用于比较系统事件投递位置。
    可选 --activate，发送前将已运行的 GeForce NOW 切到前台。
    默认只检查权限。运行前进入练习地图并关闭菜单，倒计时内切回游戏。
    输出“事件已提交”后，仍需观察游戏视角确认是否生效。
    """)
    exit(0)
}
do {
    try runProbe(ProbeOptions(arguments: arguments))
} catch ProbeError.message(let message) {
    FileHandle.standardError.write(Data((message + "\n").utf8))
    exit(1)
} catch {
    FileHandle.standardError.write(Data((error.localizedDescription + "\n").utf8))
    exit(1)
}
