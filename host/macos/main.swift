import AppKit
import Foundation

do {
    let arguments = Array(CommandLine.arguments.dropFirst())
    if arguments == ["--launcher-self-test"] {
        try selfTest()
        exit(0)
    }
    if arguments.isEmpty {
        let resources = Bundle.main.resourceURL ?? URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent()
        let support = try ensureSupportFiles(resources: resources)
        let setup = SetupAssistant(resources: resources, support: support)
        guard setup.run() == .start else { exit(0) }
    }
    let status = try runHost(arguments: arguments)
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
