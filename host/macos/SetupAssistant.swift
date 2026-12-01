import AppKit
import Foundation

final class SetupAssistant: NSObject, NSWindowDelegate {
    enum Outcome {
        case start
        case cancel
    }

    private struct State {
        var system = false
        var yyb = false
        var steam = false
        var cs2 = false
        var config = false
        var host = false
    }

    private let resources: URL
    private let support: URL
    private var window: NSWindow!
    private var statusLabel: NSTextField!
    private var detailLabel: NSTextField!
    private var startButton: NSButton!
    private var timer: Timer?
    private var pendingAutoStart = false
    private var isStarting = false
    private var finished = false
    private var outcome: Outcome = .cancel

    init(resources: URL, support: URL) {
        self.resources = resources
        self.support = support
    }

    func run() -> Outcome {
        buildWindow()
        let state = refresh()

        let application = NSApplication.shared
        application.setActivationPolicy(.regular)
        window.center()
        window.makeKeyAndOrderFront(nil)
        application.activate(ignoringOtherApps: true)
        if state.system, state.yyb, state.steam, state.cs2, state.config, state.host {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.6) { [weak self] in
                guard let self, !self.finished, !self.isStarting else { return }
                self.beginStart()
            }
        }
        _ = application.runModal(for: window)

        timer?.invalidate()
        timer = nil
        window.orderOut(nil)
        application.setActivationPolicy(.accessory)
        return outcome
    }

    private func buildWindow() {
        window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 560, height: 430),
            styleMask: [.titled, .closable, .miniaturizable],
            backing: .buffered,
            defer: false
        )
        window.title = "CS2 应用宝 Host"
        window.isReleasedWhenClosed = false
        window.delegate = self

        let title = NSTextField(labelWithString: "一键检查、配置并启动")
        title.font = NSFont.systemFont(ofSize: 24, weight: .semibold)

        let subtitle = NSTextField(wrappingLabelWithString: "向导会检查应用宝、Steam 和 CS2，生成推荐配置，并在游戏就绪后启动 Host。")
        subtitle.textColor = .secondaryLabelColor

        statusLabel = NSTextField(wrappingLabelWithString: "")
        statusLabel.font = NSFont.monospacedSystemFont(ofSize: 13, weight: .regular)
        statusLabel.maximumNumberOfLines = 6

        detailLabel = NSTextField(wrappingLabelWithString: "")
        detailLabel.textColor = .secondaryLabelColor
        detailLabel.maximumNumberOfLines = 3

        startButton = NSButton(title: "一键检查并启动", target: self, action: #selector(startTapped))
        startButton.bezelStyle = .rounded
        startButton.keyEquivalent = "\r"
        startButton.widthAnchor.constraint(greaterThanOrEqualToConstant: 170).isActive = true

        let openYYB = NSButton(title: "打开应用宝", target: self, action: #selector(openYYBTapped))
        openYYB.bezelStyle = .rounded

        let openLog = NSButton(title: "打开日志", target: self, action: #selector(openLogTapped))
        openLog.bezelStyle = .rounded

        let quit = NSButton(title: "退出", target: self, action: #selector(quitTapped))
        quit.bezelStyle = .rounded

        let buttons = NSStackView(views: [startButton, openYYB, openLog, quit])
        buttons.orientation = .horizontal
        buttons.spacing = 10

        let stack = NSStackView(views: [title, subtitle, statusLabel, detailLabel, buttons])
        stack.orientation = .vertical
        stack.alignment = .leading
        stack.spacing = 14
        stack.edgeInsets = NSEdgeInsets(top: 24, left: 26, bottom: 22, right: 26)
        stack.translatesAutoresizingMaskIntoConstraints = false

        let content = NSView(frame: NSRect(x: 0, y: 0, width: 560, height: 430))
        content.addSubview(stack)
        window.contentView = content
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            stack.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            stack.topAnchor.constraint(equalTo: content.topAnchor),
            stack.bottomAnchor.constraint(lessThanOrEqualTo: content.bottomAnchor),
            subtitle.widthAnchor.constraint(equalTo: stack.widthAnchor, constant: -52),
            statusLabel.widthAnchor.constraint(equalTo: stack.widthAnchor, constant: -52),
            detailLabel.widthAnchor.constraint(equalTo: stack.widthAnchor, constant: -52)
        ])

        let timer = Timer(timeInterval: 1.0, repeats: true) { [weak self] _ in
            guard let self else { return }
            let state = self.refresh()
            if self.pendingAutoStart && state.steam && state.cs2 && state.config {
                self.pendingAutoStart = false
                self.beginStart()
            }
        }
        self.timer = timer
        RunLoop.main.add(timer, forMode: .common)
    }

    @discardableResult
    private func refresh() -> State {
        let processes = processList()
        var state = State()
#if arch(arm64)
        state.system = ProcessInfo.processInfo.isOperatingSystemAtLeast(
            OperatingSystemVersion(majorVersion: 13, minorVersion: 0, patchVersion: 0)
        )
#endif
        state.yyb = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.tencent.yybmac") != nil
            || FileManager.default.fileExists(atPath: "/Applications/腾讯应用宝.app")
            || FileManager.default.fileExists(atPath: "/Applications/YYBMacApp.app")
        state.steam = processes.contains { $0.contains("\\steam.exe") || $0.hasSuffix("steam.exe") }
        state.cs2 = processes.contains { $0.contains("\\cs2.exe") || $0.hasSuffix("cs2.exe") }
        state.config = validConfig()
        state.host = FileManager.default.fileExists(
            atPath: resources.appendingPathComponent("host/cs2-external-esp.exe").path
        )

        statusLabel.stringValue = [
            "系统：\(state.system ? "通过（Apple Silicon / macOS 13+）" : "不满足")",
            "腾讯应用宝：\(state.yyb ? "已安装" : "未找到")",
            "Steam：\(state.steam ? "运行中" : "未运行")",
            "CS2：\(state.cs2 ? "运行中" : "未运行")",
            "推荐配置：\(state.config ? "已就绪" : "准备中")",
            "Host 程序：\(state.host ? "完整" : "缺失")"
        ].joined(separator: "\n")

        if isStarting {
            detailLabel.stringValue = "环境检查通过，正在启动 Host。启动后回到游戏，按右侧 Shift 或 Command+P 打开菜单。"
            startButton.isEnabled = false
        } else if !state.system {
            detailLabel.stringValue = "需要 Apple Silicon Mac，并且系统为 macOS 13 或更高版本。"
            startButton.isEnabled = false
        } else if !state.yyb {
            detailLabel.stringValue = "未找到腾讯应用宝。请先安装应用宝，再点击“打开应用宝”。"
            startButton.isEnabled = false
        } else if !state.host {
            detailLabel.stringValue = "安装包中的 Host 程序缺失，请重新下载安装包。"
            startButton.isEnabled = false
        } else if !state.steam {
            detailLabel.stringValue = "请先打开应用宝，并从应用宝启动 Steam。Steam 运行后这里会自动更新。"
            startButton.isEnabled = true
        } else if !state.cs2 {
            detailLabel.stringValue = pendingAutoStart
                ? "已准备启动。请从应用宝启动 CS2，进入主菜单后向导会自动继续。"
                : "请从应用宝启动 CS2，进入主菜单后再点击“一键检查并启动”。"
            startButton.isEnabled = true
        } else {
            detailLabel.stringValue = "环境正常。点击“一键检查并启动”，Host 会自动读取当前游戏环境。"
            startButton.isEnabled = true
        }
        return state
    }

    private func processList() -> [String] {
        let process = Process()
        let output = Pipe()
        process.executableURL = URL(fileURLWithPath: "/bin/ps")
        process.arguments = ["-axo", "comm="]
        process.standardOutput = output
        do {
            try process.run()
            let data = output.fileHandleForReading.readDataToEndOfFile()
            process.waitUntilExit()
            return String(decoding: data, as: UTF8.self)
                .split(separator: "\n")
                .map(String.init)
        } catch {
            return []
        }
    }

    private func validConfig() -> Bool {
        let url = support.appendingPathComponent("config.json")
        guard let data = try? Data(contentsOf: url) else { return false }
        return (try? JSONSerialization.jsonObject(with: data)) != nil
    }

    private func beginStart() {
        guard !isStarting else { return }
        isStarting = true
        startButton.isEnabled = false
        detailLabel.stringValue = "环境检查通过，正在启动 Host。启动后回到游戏，按右侧 Shift 或 Command+P 打开菜单。"
        finish(.start)
    }

    @objc private func startTapped() {
        let state = refresh()
        guard state.system, state.yyb, state.host, state.config else {
            pendingAutoStart = false
            return
        }
        guard state.steam else {
            pendingAutoStart = true
            openYYB()
            detailLabel.stringValue = "已打开应用宝。请从应用宝启动 Steam，Steam 运行后向导会继续检查 CS2。"
            startButton.title = "等待 Steam…"
            return
        }
        guard state.cs2 else {
            pendingAutoStart = true
            openYYB()
            detailLabel.stringValue = "已打开应用宝。请从应用宝启动 CS2，进入主菜单后向导会自动继续。"
            startButton.title = "等待 CS2…"
            return
        }
        beginStart()
    }

    @objc private func openYYBTapped() {
        openYYB()
        pendingAutoStart = true
        refresh()
    }

    private func openYYB() {
        if let url = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.tencent.yybmac") {
            NSWorkspace.shared.open(url)
            return
        }
        for path in ["/Applications/腾讯应用宝.app", "/Applications/YYBMacApp.app"] {
            if FileManager.default.fileExists(atPath: path) {
                NSWorkspace.shared.open(URL(fileURLWithPath: path))
                return
            }
        }
    }

    @objc private func openLogTapped() {
        let log = support.appendingPathComponent("runtime.log")
        if !FileManager.default.fileExists(atPath: log.path) {
            FileManager.default.createFile(atPath: log.path, contents: nil)
        }
        NSWorkspace.shared.open(log)
    }

    @objc private func quitTapped() {
        finish(.cancel)
    }

    private func finish(_ result: Outcome) {
        guard !finished else { return }
        finished = true
        outcome = result
        NSApplication.shared.stopModal(withCode: result == .start ? .OK : .cancel)
    }

    func windowWillClose(_ notification: Notification) {
        finish(.cancel)
    }
}
