import AppKit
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

func gameRuntime() throws -> (environment: [String: String], gamePID: Int32) {
    let process = Process()
    let output = Pipe()
    process.executableURL = URL(fileURLWithPath: "/bin/ps")
    process.arguments = ["-axo", "pid=,comm="]
    process.standardOutput = output
    try process.run()
    let text = String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    process.waitUntilExit()
    let rows = text.split(separator: "\n").map { $0.split(maxSplits: 1, whereSeparator: { $0.isWhitespace }) }
    guard let game = rows.first(where: { $0.count == 2 && $0[1].hasSuffix("\\cs2.exe") }),
          let gamePID = Int32(game[0]) else {
        throw LauncherError.message("请先通过腾讯应用宝启动 CS2，进入主菜单后再打开本程序。")
    }
    for row in rows where row.count == 2 && row[1].contains("/com.tencent.yybmac.wine.engine/links/steam.exe") {
        guard let pid = Int32(row[0]), let environment = try? runtimeEnvironment(pid: pid),
              let loader = environment["WINE_LOADER_PATH"],
              let prefix = environment["WINEPREFIX"],
              FileManager.default.isExecutableFile(atPath: loader),
              FileManager.default.fileExists(atPath: prefix) else { continue }
        return (environment, gamePID)
    }
    throw LauncherError.message("找到了 CS2，但未找到应用宝的 Steam 运行环境。请从应用宝重新启动游戏。")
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
    let game = try gameRuntime()
    let runtime = game.environment
    let resources = Bundle.main.resourceURL ?? URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent()
    let executable = resources.appendingPathComponent("host/cs2-external-esp.exe")
    guard FileManager.default.fileExists(atPath: executable.path) else {
        throw LauncherError.message("安装包中缺少 Host 程序，请重新安装此版本。")
    }
    let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        .appendingPathComponent("CS2 YYB Host", isDirectory: true)
    let scripts = support.appendingPathComponent("scripts", isDirectory: true)
    try FileManager.default.createDirectory(at: scripts, withIntermediateDirectories: true)
    let theme = scripts.appendingPathComponent("themes.sl")
    if !FileManager.default.fileExists(atPath: theme.path) {
        try FileManager.default.copyItem(at: resources.appendingPathComponent("host/scripts/themes.sl"), to: theme)
    }

    let diagnostic = arguments.contains("--probe-game") || arguments.contains("--help")
    let lock = open(support.appendingPathComponent("host.lock").path, O_CREAT | O_RDWR | O_CLOEXEC, S_IRUSR | S_IWUSR)
    guard lock >= 0 else { throw LauncherError.message("无法创建 Host 运行锁。") }
    defer { close(lock) }
    if !diagnostic && flock(lock, LOCK_EX | LOCK_NB) != 0 {
        throw LauncherError.message("应用宝 Host 已在运行。使用右 Shift 打开已有菜单，End 退出。")
    }

    let process = Process()
    var environment = ProcessInfo.processInfo.environment
    environment.merge(runtime) { _, runtimeValue in runtimeValue }
    environment["WINEDEBUG"] = "-all"
    process.environment = environment
    process.executableURL = URL(fileURLWithPath: runtime["WINE_LOADER_PATH"]!)
    process.arguments = ["-package", "com.tencent.macexe.com.steampowered.steam", executable.path]
        + (arguments.isEmpty ? ["--mode=host"] : arguments)
    process.currentDirectoryURL = support
    if arguments.isEmpty {
        let viewerURL = resources.appendingPathComponent("CS2 Remote Viewer.app/Contents/MacOS/cs2-remote-viewer")
        guard FileManager.default.isExecutableFile(atPath: viewerURL.path) else {
            throw LauncherError.message("安装包中缺少 Mac 显示端，请重新安装此版本。")
        }
        let session = support.appendingPathComponent("session.json")
        guard FileManager.default.createFile(atPath: session.path, contents: Data(), attributes: [.posixPermissions: 0o600]) else {
            throw LauncherError.message("无法创建本机会话文件。")
        }
        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: session.path)
        defer { try? FileManager.default.removeItem(at: session) }
        process.arguments = ["-package", "com.tencent.macexe.com.steampowered.steam", executable.path,
                             "--mode=host", "--headless", "--session-file=session.json"]
        let log = support.appendingPathComponent("runtime.log")
        FileManager.default.createFile(atPath: log.path, contents: nil, attributes: [.posixPermissions: 0o600])
        let handle = try FileHandle(forWritingTo: log)
        defer { try? handle.close() }
        process.standardOutput = handle
        process.standardError = handle
        try process.run()
        defer {
            if process.isRunning { process.terminate() }
            process.waitUntilExit()
        }
        let deadline = Date().addingTimeInterval(90)
        var ready = false
        while process.isRunning && Date() < deadline {
            if let data = try? Data(contentsOf: session),
               let connection = try? JSONSerialization.jsonObject(with: data) as? [String: String],
               !(connection["server"] ?? "").isEmpty,
               !(connection["room"] ?? "").isEmpty,
               !(connection["key"] ?? "").isEmpty {
                ready = true
                break
            }
            Thread.sleep(forTimeInterval: 0.1)
        }
        guard ready else {
            throw LauncherError.message("Host 未能建立数据会话，请查看 ~/Library/Application Support/CS2 YYB Host/runtime.log。")
        }
        let viewer = Process()
        viewer.executableURL = viewerURL
        viewer.arguments = ["-session-file", session.path, "-target-pid", String(game.gamePID), "-autostart"]
        let viewerLog = support.appendingPathComponent("viewer.log")
        FileManager.default.createFile(atPath: viewerLog.path, contents: nil, attributes: [.posixPermissions: 0o600])
        let viewerHandle = try FileHandle(forWritingTo: viewerLog)
        defer { try? viewerHandle.close() }
        viewer.standardOutput = viewerHandle
        viewer.standardError = viewerHandle
        try viewer.run()
        process.terminationHandler = { _ in
            if viewer.isRunning { viewer.terminate() }
        }
        if !process.isRunning && viewer.isRunning { viewer.terminate() }
        viewer.waitUntilExit()
        if !process.isRunning { return process.terminationStatus }
        return viewer.terminationStatus
    }
    try process.run()
    process.waitUntilExit()
    return process.terminationStatus
}

do {
    let arguments = Array(CommandLine.arguments.dropFirst())
    if arguments == ["--launcher-self-test"] {
        try selfTest()
        exit(0)
    }
    let status = try runHost(arguments: arguments)
    if status != 0 && arguments.isEmpty {
        throw LauncherError.message("Host 已退出，退出码 \(status)。运行日志保存在 ~/Library/Application Support/CS2 YYB Host/runtime.log。")
    }
    exit(status)
} catch {
    if CommandLine.arguments.count > 1 {
        fputs("\(error.localizedDescription)\n", stderr)
    } else {
        NSApplication.shared.setActivationPolicy(.accessory)
        let alert = NSAlert()
        alert.messageText = "CS2 应用宝 Host"
        alert.informativeText = error.localizedDescription
        alert.addButton(withTitle: "好")
        NSApplication.shared.activate(ignoringOtherApps: true)
        alert.runModal()
    }
    exit(1)
}
