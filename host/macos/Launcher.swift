import AppKit
import Carbon
import Darwin
import Foundation

enum LauncherError: LocalizedError {
    case message(String)

    var errorDescription: String? {
        switch self {
        case .message(let text): return text
        }
    }
}

final class HostMenu: NSObject {
    let process: Process
    var requestedQuit = false
    private let gamePID: Int32?
    private let controlURL: URL
    private let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    private var timer: Timer?
    private var handler: EventHandlerRef?
    private var hotKey: EventHotKeyRef?
    private var heartbeat: UInt64 = 0
    private var commands: UInt64 = 0
    private var shiftWasDown = false
    private var lastFocus = false
    private var focusLostAt: Date?
    private var lastWrite = Date.distantPast

    init(process: Process, gamePID: Int32?, controlURL: URL) {
        self.process = process
        self.gamePID = gamePID
        self.controlURL = controlURL
        super.init()
        item.button?.title = "CS2 Host"
        let menu = NSMenu()
        let toggle = NSMenuItem(title: "显示／隐藏辅助菜单", action: #selector(toggleMenu), keyEquivalent: "p")
        toggle.keyEquivalentModifierMask = [.command]
        toggle.target = self
        menu.addItem(toggle)
        menu.addItem(.separator())
        let quit = NSMenuItem(title: "退出 Host", action: #selector(stopHost), keyEquivalent: "")
        quit.target = self
        menu.addItem(quit)
        item.menu = menu

        var event = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
        InstallEventHandler(GetApplicationEventTarget(), { _, _, context in
            guard let context else { return OSStatus(eventNotHandledErr) }
            Unmanaged<HostMenu>.fromOpaque(context).takeUnretainedValue().toggleMenu()
            return noErr
        }, 1, &event, Unmanaged.passUnretained(self).toOpaque(), &handler)
        let timer = Timer(timeInterval: 1.0 / 60.0, repeats: true) { [weak self] _ in self?.updateControl() }
        self.timer = timer
        RunLoop.main.add(timer, forMode: .common)
        updateControl()
    }

    deinit {
        timer?.invalidate()
        if let hotKey { UnregisterEventHotKey(hotKey) }
        if let handler { RemoveEventHandler(handler) }
    }

    private func gameIsFocused() -> Bool {
        guard let front = NSWorkspace.shared.frontmostApplication else { return lastFocus }
        let pid = front.processIdentifier
        return pid == gamePID || pid == process.processIdentifier || pid == getpid()
            || front.bundleIdentifier == "com.tencent.yybmac.app.com.tencent.macexe.com.steampowered.steam.730"
    }

    private func writeControl(focused: Bool) {
        heartbeat += 1
        let text = "CS2HC1 \(heartbeat) \(commands) \(focused ? 1 : 0)\n"
        do {
            try Data(text.utf8).write(to: controlURL, options: .atomic)
            lastWrite = Date()
        } catch {
            NSLog("Host control update failed: %@", error.localizedDescription)
        }
    }

    private func updateControl() {
        let rawFocused = gameIsFocused()
        let now = Date()
        if rawFocused {
            focusLostAt = nil
        } else if lastFocus && focusLostAt == nil {
            focusLostAt = now
        }
        // macOS fullscreen activation briefly changes the frontmost app. Keep
        // the overlay visible through that transition instead of hiding and
        // showing it every few frames.
        let focused = rawFocused || (lastFocus && focusLostAt.map { now.timeIntervalSince($0) < 0.6 } == true)
        if focused && hotKey == nil {
            let key = EventHotKeyID(signature: 0x43533248, id: 1)
            RegisterEventHotKey(UInt32(kVK_ANSI_P), UInt32(cmdKey), key, GetApplicationEventTarget(), 0, &hotKey)
        } else if !focused, let registered = hotKey {
            UnregisterEventHotKey(registered)
            hotKey = nil
        }
        let shiftDown = CGEventSource.keyState(.combinedSessionState, key: CGKeyCode(kVK_RightShift))
        if focused && shiftDown && !shiftWasDown {
            commands += 1
            writeControl(focused: true)
        }
        shiftWasDown = shiftDown
        if focused != lastFocus || now.timeIntervalSince(lastWrite) >= 0.1 {
            writeControl(focused: focused)
        }
        lastFocus = focused
    }

    @objc func toggleMenu() {
        commands += 1
        writeControl(focused: true)
    }

    @objc func stopHost() {
        requestedQuit = true
        if process.isRunning {
            process.terminate()
        } else {
            NSApplication.shared.terminate(nil)
        }
    }
}

func parseEnvironment(_ data: Data) throws -> [String: String] {
    guard data.count >= MemoryLayout<Int32>.size else {
        throw LauncherError.message("无法读取应用宝的运行环境。")
    }
    let argumentCount = data.withUnsafeBytes { $0.loadUnaligned(as: Int32.self) }
    guard argumentCount > 0 else {
        throw LauncherError.message("应用宝的进程参数无效。")
    }
    let bytes = Array(data)
    var cursor = MemoryLayout<Int32>.size
    func skipString() throws {
        guard let end = bytes[cursor...].firstIndex(of: 0) else {
            throw LauncherError.message("应用宝的进程参数不完整。")
        }
        cursor = end + 1
    }
    try skipString()
    while cursor < bytes.count && bytes[cursor] == 0 { cursor += 1 }
    for _ in 0..<argumentCount {
        guard cursor < bytes.count else {
            throw LauncherError.message("应用宝的进程参数不完整。")
        }
        try skipString()
    }
    let prefixes = ["WINE_", "YYB_FONT_", "GST_", "GI_", "GFX_", "TX_", "ROSETTA_"]
    let names = ["WINEPREFIX", "WINEDLLOVERRIDES", "DYLD_FALLBACK_LIBRARY_PATH", "YYB_COMMON_FONT_FILES"]
    var environment: [String: String] = [:]
    for raw in bytes[cursor...].split(separator: 0) {
        let parts = String(decoding: raw, as: UTF8.self).split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
        guard parts.count == 2 else { continue }
        let name = String(parts[0])
        if names.contains(name) || prefixes.contains(where: { name.hasPrefix($0) }) {
            environment[name] = String(parts[1])
        }
    }
    return environment
}

func runtimeEnvironment(pid: Int32) throws -> [String: String] {
    var mib: [Int32] = [CTL_KERN, KERN_PROCARGS2, pid]
    var size = 0
    guard sysctl(&mib, u_int(mib.count), nil, &size, nil, 0) == 0, size > 0 else {
        throw LauncherError.message("无法读取应用宝进程，请重新启动应用宝和 CS2。")
    }
    var data = Data(count: size)
    let result = data.withUnsafeMutableBytes {
        sysctl(&mib, u_int(mib.count), $0.baseAddress, &size, nil, 0)
    }
    guard result == 0 else {
        throw LauncherError.message("应用宝进程已退出，请重新启动 CS2。")
    }
    return try parseEnvironment(data.prefix(size))
}

func gameRuntime(requireGame: Bool = true) throws -> (environment: [String: String], gamePID: Int32?) {
    let process = Process()
    let output = Pipe()
    process.executableURL = URL(fileURLWithPath: "/bin/ps")
    process.arguments = ["-axo", "pid=,comm="]
    process.standardOutput = output
    try process.run()
    let text = String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    process.waitUntilExit()
    let rows = text.split(separator: "\n").map { $0.split(maxSplits: 1, whereSeparator: { $0.isWhitespace }) }
    let game = rows.first(where: { $0.count == 2 && $0[1].hasSuffix("\\cs2.exe") })
    guard !requireGame || game != nil else {
        throw LauncherError.message("请先通过腾讯应用宝启动 CS2，进入主菜单后再打开本程序。")
    }
    for row in rows where row.count == 2 && row[1].contains("/com.tencent.yybmac.wine.engine/links/steam.exe") {
        guard let pid = Int32(row[0]), let environment = try? runtimeEnvironment(pid: pid),
              let loader = environment["WINE_LOADER_PATH"],
              let prefix = environment["WINEPREFIX"],
              FileManager.default.isExecutableFile(atPath: loader),
              FileManager.default.fileExists(atPath: prefix) else { continue }
        return (environment, game.flatMap { Int32($0[0]) })
    }
    throw LauncherError.message("找到了 CS2，但未找到应用宝的 Steam 运行环境。请从应用宝重新启动游戏。")
}

func supportDirectory() throws -> URL {
    try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        .appendingPathComponent("CS2 YYB Host", isDirectory: true)
}

func ensureSupportFiles(resources: URL) throws -> URL {
    let support = try supportDirectory()
    let scripts = support.appendingPathComponent("scripts", isDirectory: true)
    try FileManager.default.createDirectory(at: scripts, withIntermediateDirectories: true)

    let theme = scripts.appendingPathComponent("themes.sl")
    if !FileManager.default.fileExists(atPath: theme.path) {
        try FileManager.default.copyItem(at: resources.appendingPathComponent("host/scripts/themes.sl"), to: theme)
    }

    // The one-click setup creates a complete, non-session-specific profile.
    // Existing user settings are left alone; only a missing or broken file is repaired.
    let config = support.appendingPathComponent("config.json")
    let defaultConfig = resources.appendingPathComponent("host/default-config.json")
    var needsDefault = !FileManager.default.fileExists(atPath: config.path)
    if !needsDefault {
        do {
            let data = try Data(contentsOf: config)
            _ = try JSONSerialization.jsonObject(with: data)
        } catch {
            needsDefault = true
        }
    }
    if needsDefault, FileManager.default.fileExists(atPath: defaultConfig.path) {
        if FileManager.default.fileExists(atPath: config.path) {
            let backup = support.appendingPathComponent("config.invalid.json")
            try? FileManager.default.removeItem(at: backup)
            try? FileManager.default.moveItem(at: config, to: backup)
        }
        try FileManager.default.copyItem(at: defaultConfig, to: config)
    }
    return support
}

func selfTest() throws {
    var sample = Data()
    var count: Int32 = 2
    withUnsafeBytes(of: &count) { sample.append(contentsOf: $0) }
    sample.append(Data("/engine/steam\0\0steam.exe\0-steam\0WINEPREFIX=/path with spaces/wine\0WINE_LOADER_PATH=/engine/wineloader\0WINESERVERSOCKET=586\0WINEPRELOADRESERVE=140000000\0UNRELATED=value\0\0".utf8))
    let environment = try parseEnvironment(sample)
    guard environment["WINEPREFIX"] == "/path with spaces/wine",
          environment["WINE_LOADER_PATH"] == "/engine/wineloader",
          environment.count == 2 else {
        throw LauncherError.message("运行环境解析测试失败。")
    }
    do {
        _ = try parseEnvironment(Data([1, 0, 0, 0]))
        throw LauncherError.message("不完整参数测试失败。")
    } catch LauncherError.message(let text) where text == "应用宝的进程参数不完整。" {}
    print("YYB launcher self-test passed")
}

func runHost(arguments: [String]) throws -> Int32 {
    let context = try gameRuntime(requireGame: !arguments.contains("--render-self-test"))
    let runtime = context.environment
    let resources = Bundle.main.resourceURL ?? URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent()
    let executable = resources.appendingPathComponent("host/cs2-external-esp.exe")
    guard FileManager.default.fileExists(atPath: executable.path) else {
        throw LauncherError.message("安装包中缺少 Host 程序，请重新安装此版本。")
    }
    let support = try ensureSupportFiles(resources: resources)

    let diagnostic = arguments.contains("--probe-game") || arguments.contains("--help") || arguments.contains("--render-self-test")
    let lock = open(support.appendingPathComponent("host.lock").path, O_CREAT | O_RDWR | O_CLOEXEC, S_IRUSR | S_IWUSR)
    guard lock >= 0 else { throw LauncherError.message("无法创建 Host 运行锁。") }
    defer { close(lock) }
    if !diagnostic && flock(lock, LOCK_EX | LOCK_NB) != 0 {
        throw LauncherError.message("应用宝 Host 已在运行。使用右 Shift、Command+P 或菜单栏 CS2 Host 打开辅助菜单。")
    }

    let controlURL = support.appendingPathComponent("host-control.txt")
    if !diagnostic {
        try Data("CS2HC1 1 0 1\n".utf8).write(to: controlURL, options: .atomic)
    }

    let process = Process()
    var environment = ProcessInfo.processInfo.environment
    environment.merge(runtime) { _, runtimeValue in runtimeValue }
    environment["WINEDEBUG"] = "-all"
    environment["CS2_LAYERED_BITMAP"] = "1"
    if !diagnostic { environment["CS2_HOST_CONTROL"] = "Y:" + controlURL.path }
    process.environment = environment
    process.executableURL = URL(fileURLWithPath: runtime["WINE_LOADER_PATH"]!)
    process.arguments = ["-package", "com.tencent.macexe.com.steampowered.steam", executable.path]
        + (arguments.isEmpty ? ["--mode=local"] : arguments)
    process.currentDirectoryURL = support
    if !diagnostic {
        let log = support.appendingPathComponent("runtime.log")
        FileManager.default.createFile(atPath: log.path, contents: nil, attributes: [.posixPermissions: 0o600])
        let handle = try FileHandle(forWritingTo: log)
        try handle.truncate(atOffset: 0)
        defer { try? handle.close() }
        process.standardOutput = handle
        process.standardError = handle
        try process.run()
        if arguments.isEmpty {
            let application = NSApplication.shared
            application.setActivationPolicy(.accessory)
            let controller = HostMenu(process: process, gamePID: context.gamePID, controlURL: controlURL)
            process.terminationHandler = { child in
                DispatchQueue.main.async {
                    if !controller.requestedQuit && child.terminationStatus != 0 {
                        let reason: String
                        switch child.terminationStatus {
                        case 2:
                            reason = "没有找到可读取的 CS2。请从应用宝启动游戏，进入主菜单后再试。"
                        case 3:
                            reason = "叠加窗口初始化失败。请先把游戏切到窗口化，再重新打开 Host。"
                        default:
                            reason = "Windows Host 异常退出。"
                        }
                        let alert = NSAlert()
                        alert.messageText = "CS2 应用宝 Host"
                        alert.informativeText = "\(reason)\n\n退出码 \(child.terminationStatus)。日志：~/Library/Application Support/CS2 YYB Host/runtime.log"
                        alert.addButton(withTitle: "打开日志")
                        alert.addButton(withTitle: "关闭")
                        application.activate(ignoringOtherApps: true)
                        if alert.runModal() == .alertFirstButtonReturn {
                            NSWorkspace.shared.open(support.appendingPathComponent("runtime.log"))
                        }
                    }
                    application.terminate(nil)
                }
            }
            if !process.isRunning {
                return process.terminationStatus
            }
            withExtendedLifetime(controller) { application.run() }
        } else {
            process.waitUntilExit()
        }
    } else {
        try process.run()
        process.waitUntilExit()
    }
    return process.terminationStatus
}
