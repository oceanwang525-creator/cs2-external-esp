import AppKit
import ApplicationServices
import CoreGraphics
import Foundation
import IOKit.hid
import Security

enum HIDAccessStatus: String, Codable, Sendable {
    case granted = "granted"
    case denied = "denied"
    case unknown = "unknown"

    init(_ raw: IOHIDAccessType) {
        switch raw {
        case kIOHIDAccessTypeGranted:
            self = .granted
        case kIOHIDAccessTypeDenied:
            self = .denied
        default:
            self = .unknown
        }
    }

    var localizedLabel: String {
        switch self {
        case .granted: return "已授权"
        case .denied: return "已拒绝"
        case .unknown: return "未请求 / 待定"
        }
    }
}

struct PermissionSnapshot: Codable, Equatable, Sendable {
    static let virtualHIDEntitlementKey = "com.apple.developer.hid.virtual.device"

    let bundleIdentifier: String
    let bundlePath: String
    let executablePath: String
    let isBundledApp: Bool
    let pid: Int32
    let parentPID: Int32
    let parentProcessName: String
    let parentBundleIdentifier: String?

    let isCodeSigned: Bool
    let isAdHocSigned: Bool
    let signingIdentifier: String?
    let hasTeamIdentifier: Bool
    let hasEmbeddedProvisioningProfile: Bool
    let hasVirtualHIDEntitlement: Bool

    let accessibilityTrusted: Bool
    let postEventPreflight: Bool
    let hidPostEventAccess: HIDAccessStatus
    let hidListenEventAccess: HIDAccessStatus

    var isLaunchedFromDesktopServices: Bool {
        parentPID == 1 || parentBundleIdentifier == "com.apple.finder" || parentProcessName == "launchd"
    }

    var launchContextSummary: String {
        if isLaunchedFromDesktopServices && isBundledApp {
            return "独立桌面应用启动（父进程 \(parentProcessName) [PID \(parentPID)]，已脱离终端与开发宿主）"
        }
        if isBundledApp {
            return "由外部宿主直接拉起 .app 可执行文件（父进程 \(parentProcessName) [PID \(parentPID)]；正式实验请从 Finder 双击打开 .app）"
        }
        return "命令行裸二进制启动（父进程 \(parentProcessName) [PID \(parentPID)]；正式实验请从 Finder 双击打开 .app）"
    }

    var signingSummary: String {
        guard isCodeSigned else {
            return "未签名"
        }
        if isAdHocSigned {
            return "Ad-hoc 本地签名（无 Apple Team 证书）"
        }
        if hasTeamIdentifier {
            return "Apple 证书已签名（含 Team ID，标识 \(signingIdentifier ?? "unknown")）"
        }
        return "已签名（标识 \(signingIdentifier ?? "unknown")，无 Team ID）"
    }

    var virtualHIDReadinessSummary: String {
        if hasVirtualHIDEntitlement && hasEmbeddedProvisioningProfile && !isAdHocSigned {
            return "已具备受限 Entitlement 与 Provisioning Profile，可向 CoreHID 申请创建设备"
        }
        if hasVirtualHIDEntitlement && !hasEmbeddedProvisioningProfile {
            return "二进制包含 Entitlement 声明，但缺少 embedded.provisionprofile（正常 SIP/AMFI 环境下需匹配描述文件）"
        }
        return "缺少 \(Self.virtualHIDEntitlementKey) 受限签名授权（CoreHID 创建虚拟设备将被系统拦截返回 nil）"
    }

    var missingRequirements: [String] {
        var items: [String] = []
        if !isBundledApp || !isLaunchedFromDesktopServices {
            items.append("当前进程由宿主「\(parentProcessName)」启动；正式测试请从 Finder / 应用程序直接打开独立 .app，以脱离 ChatGPT、Codex、终端及远程控制工具权限链。")
        }
        if !hasVirtualHIDEntitlement || !hasEmbeddedProvisioningProfile || isAdHocSigned {
            items.append("缺少 Apple 批准的 \(Self.virtualHIDEntitlementKey) 受限 Entitlement 及配套 Provisioning Profile + Apple Developer 签名证书。")
        }
        if !accessibilityTrusted || !postEventPreflight {
            items.append("当前独立应用尚未获得 macOS「辅助功能 / 发送事件」授权（可在系统设置 → 隐私与安全性 → 辅助功能中授权此 App）。")
        }
        return items
    }
}

enum PermissionInspector {
    @MainActor
    static func inspectCurrentProcess() -> PermissionSnapshot {
        let bundle = Bundle.main
        let bundleURL = bundle.bundleURL.standardizedFileURL
        let executablePath = bundle.executableURL?.standardizedFileURL.path ?? CommandLine.arguments.first ?? "unknown"
        let isBundledApp = bundleURL.pathExtension.lowercased() == "app"
        let bundleID = bundle.bundleIdentifier ?? VirtualMouseIdentity.defaultBundleIdentifier

        let pid = ProcessInfo.processInfo.processIdentifier
        let ppid = getppid()
        let parentApp = NSRunningApplication(processIdentifier: ppid)
        let parentName: String
        if let localized = parentApp?.localizedName, !localized.isEmpty {
            parentName = localized
        } else if ppid == 1 {
            parentName = "launchd"
        } else {
            parentName = processNameFallback(pid: ppid) ?? "pid-\(ppid)"
        }

        let profileURL = bundleURL
            .appendingPathComponent("Contents", isDirectory: true)
            .appendingPathComponent("embedded.provisionprofile", isDirectory: false)
        let hasEmbeddedProfile = isBundledApp && FileManager.default.fileExists(atPath: profileURL.path)

        let signingInfo = inspectSelfCodeSignature()

        let axTrusted = AXIsProcessTrusted()
        let postPreflight = CGPreflightPostEventAccess()
        let hidPost = HIDAccessStatus(IOHIDCheckAccess(kIOHIDRequestTypePostEvent))
        let hidListen = HIDAccessStatus(IOHIDCheckAccess(kIOHIDRequestTypeListenEvent))

        return PermissionSnapshot(
            bundleIdentifier: bundleID,
            bundlePath: bundleURL.path,
            executablePath: executablePath,
            isBundledApp: isBundledApp,
            pid: pid,
            parentPID: ppid,
            parentProcessName: parentName,
            parentBundleIdentifier: parentApp?.bundleIdentifier,
            isCodeSigned: signingInfo.isSigned,
            isAdHocSigned: signingInfo.isAdHoc,
            signingIdentifier: signingInfo.identifier,
            hasTeamIdentifier: signingInfo.hasTeamID,
            hasEmbeddedProvisioningProfile: hasEmbeddedProfile,
            hasVirtualHIDEntitlement: signingInfo.hasVirtualHIDEntitlement,
            accessibilityTrusted: axTrusted,
            postEventPreflight: postPreflight,
            hidPostEventAccess: hidPost,
            hidListenEventAccess: hidListen
        )
    }

    @MainActor
    @discardableResult
    static func requestAccessibilityAuthorizationPrompt() -> Bool {
        let options = ["AXTrustedCheckOptionPrompt": true] as CFDictionary
        let trusted = AXIsProcessTrustedWithOptions(options)
        if !CGPreflightPostEventAccess() {
            _ = CGRequestPostEventAccess()
        }
        return trusted
    }

    @MainActor
    @discardableResult
    static func openSystemAccessibilitySettings() -> Bool {
        guard let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility") else {
            return false
        }
        return NSWorkspace.shared.open(url)
    }

    private struct SignatureDetails {
        var isSigned = false
        var isAdHoc = false
        var identifier: String?
        var hasTeamID = false
        var hasVirtualHIDEntitlement = false
    }

    private static func inspectSelfCodeSignature() -> SignatureDetails {
        var selfCode: SecCode?
        guard SecCodeCopySelf(SecCSFlags(), &selfCode) == errSecSuccess,
              let selfCode else {
            return SignatureDetails()
        }

        var staticCode: SecStaticCode?
        guard SecCodeCopyStaticCode(selfCode, SecCSFlags(), &staticCode) == errSecSuccess,
              let staticCode else {
            return SignatureDetails()
        }

        var rawInfo: CFDictionary?
        let flags = SecCSFlags(rawValue: kSecCSSigningInformation)
        guard SecCodeCopySigningInformation(staticCode, flags, &rawInfo) == errSecSuccess,
              let info = rawInfo as? [String: Any] else {
            return SignatureDetails()
        }

        var details = SignatureDetails()
        details.identifier = info[kSecCodeInfoIdentifier as String] as? String
        details.isSigned = details.identifier != nil

        if let codeFlags = info[kSecCodeInfoFlags as String] as? UInt32 {
            let adhocMask: UInt32 = 0x0002 // kSecCodeSignatureAdhoc
            details.isAdHoc = (codeFlags & adhocMask) != 0
        }

        if let teamID = info[kSecCodeInfoTeamIdentifier as String] as? String, !teamID.isEmpty {
            details.hasTeamID = true
        }

        if let entitlements = info[kSecCodeInfoEntitlementsDict as String] as? [String: Any],
           let virtualHID = entitlements[PermissionSnapshot.virtualHIDEntitlementKey] as? Bool {
            details.hasVirtualHIDEntitlement = virtualHID
        }

        return details
    }

    private static func processNameFallback(pid: Int32) -> String? {
        var buffer = [CChar](repeating: 0, count: 256)
        let length = proc_name(pid, &buffer, UInt32(buffer.count))
        guard length > 0 else { return nil }
        let bytes = buffer.prefix { $0 != 0 }.map { UInt8(bitPattern: $0) }
        return String(decoding: bytes, as: UTF8.self)
    }
}

@_silgen_name("proc_name")
private func proc_name(_ pid: Int32, _ buffer: UnsafeMutableRawPointer?, _ buffersize: UInt32) -> Int32
