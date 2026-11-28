import CoreHID
import Foundation

struct VirtualDeviceRegistrationInfo: Equatable, Sendable {
    let productName: String
    let manufacturerName: String
    let modelNumber: String
    let serialNumber: String
    let vendorID: UInt32
    let productID: UInt32
    let deviceReferenceDescription: String
}

enum VirtualMouseBackendError: LocalizedError, Equatable, Sendable {
    case alreadyRegistered
    case notRegistered
    case creationRejectedMissingEntitlement(detail: String)
    case creationFailed(detail: String)
    case dispatchFailed(detail: String)

    var errorDescription: String? {
        switch self {
        case .alreadyRegistered:
            return "虚拟 HID 鼠标设备已处于注册状态，请勿重复创建。"
        case .notRegistered:
            return "当前尚未注册虚拟 HID 鼠标设备，请先完成注册。"
        case .creationRejectedMissingEntitlement(let detail):
            return "系统拒绝创建 CoreHID 虚拟鼠标：\(detail)"
        case .creationFailed(let detail):
            return "创建虚拟 HID 鼠标失败：\(detail)"
        case .dispatchFailed(let detail):
            return "发送 HID 输入报告失败：\(detail)"
        }
    }
}

protocol VirtualMouseBackend: Sendable {
    func registerDevice(hasVirtualHIDEntitlement: Bool) async throws -> VirtualDeviceRegistrationInfo
    func dispatchInputReport(_ report: MouseInputReport) async throws
    func releaseDevice() async
    func isCurrentlyRegistered() async -> Bool
}

private final class VirtualMouseDelegate: HIDVirtualDeviceDelegate, Sendable {
    func hidVirtualDevice(
        _ device: HIDVirtualDevice,
        receivedSetReportRequestOfType type: HIDReportType,
        id: HIDReportID?,
        data: Data
    ) async throws {
        // Relative mouse has no writable output/feature state; accept cleanly.
    }

    func hidVirtualDevice(
        _ device: HIDVirtualDevice,
        receivedGetReportRequestOfType type: HIDReportType,
        id: HIDReportID?,
        maxSize: Int
    ) async throws -> Data {
        guard type == .input else {
            return Data()
        }
        let idle = MouseInputReport.idle.encodedData
        if maxSize > 0 && idle.count > maxSize {
            return idle.prefix(maxSize)
        }
        return idle
    }
}

/// Production backend backed by Apple's official `CoreHID.HIDVirtualDevice` API.
actor CoreHIDVirtualMouseBackend: VirtualMouseBackend {
    private var virtualDevice: HIDVirtualDevice?
    private let delegate = VirtualMouseDelegate()

    func registerDevice(hasVirtualHIDEntitlement: Bool) async throws -> VirtualDeviceRegistrationInfo {
        guard virtualDevice == nil else {
            throw VirtualMouseBackendError.alreadyRegistered
        }

        try HIDDescriptorValidator.validateMouseDescriptor()

        let properties = HIDVirtualDevice.Properties(
            descriptor: VirtualMouseIdentity.reportDescriptor,
            vendorID: VirtualMouseIdentity.vendorID,
            productID: VirtualMouseIdentity.productID,
            transport: .virtual,
            product: VirtualMouseIdentity.productName,
            manufacturer: VirtualMouseIdentity.manufacturerName,
            modelNumber: VirtualMouseIdentity.modelNumber,
            versionNumber: VirtualMouseIdentity.versionNumber,
            serialNumber: VirtualMouseIdentity.serialNumber,
            uniqueID: VirtualMouseIdentity.uniqueID
        )

        guard let created = HIDVirtualDevice(properties: properties) else {
            if !hasVirtualHIDEntitlement {
                throw VirtualMouseBackendError.creationRejectedMissingEntitlement(
                    detail: "HIDVirtualDevice(properties:) 返回 nil。当前应用缺少 Apple 批准的 com.apple.developer.hid.virtual.device 受限 Entitlement 与配套 Provisioning Profile。"
                )
            }
            throw VirtualMouseBackendError.creationFailed(
                detail: "HIDVirtualDevice(properties:) 返回 nil（请核查签名证书、Provisioning Profile 的 App ID 绑定及系统日志中的 IOHIDUserDevice 权限记录）。"
            )
        }

        await created.activate(delegate: delegate)
        virtualDevice = created

        let refID = created.deviceReference.deviceID
        return VirtualDeviceRegistrationInfo(
            productName: VirtualMouseIdentity.productName,
            manufacturerName: VirtualMouseIdentity.manufacturerName,
            modelNumber: VirtualMouseIdentity.modelNumber,
            serialNumber: VirtualMouseIdentity.serialNumber,
            vendorID: VirtualMouseIdentity.vendorID,
            productID: VirtualMouseIdentity.productID,
            deviceReferenceDescription: "CoreHID DeviceID #\(refID)"
        )
    }

    func dispatchInputReport(_ report: MouseInputReport) async throws {
        guard let device = virtualDevice else {
            throw VirtualMouseBackendError.notRegistered
        }
        do {
            try await device.dispatchInputReport(
                data: report.encodedData,
                timestamp: SuspendingClock.now
            )
        } catch {
            throw VirtualMouseBackendError.dispatchFailed(detail: error.localizedDescription)
        }
    }

    func releaseDevice() async {
        guard let device = virtualDevice else { return }
        // Best-effort neutral report before dropping all strong references to unregister IOHIDUserDevice.
        try? await device.dispatchInputReport(
            data: MouseInputReport.idle.encodedData,
            timestamp: SuspendingClock.now
        )
        virtualDevice = nil
    }

    func isCurrentlyRegistered() async -> Bool {
        virtualDevice != nil
    }
}

/// Deterministic zero-input backend used exclusively by `--self-test` to validate state transitions,
/// cancellation, stop/release cleanup, and error handling without creating any OS HID device.
actor SimulatedVirtualMouseBackend: VirtualMouseBackend {
    var simulatedRegistrationError: VirtualMouseBackendError?
    var simulatedDispatchError: VirtualMouseBackendError?
    private(set) var registered = false
    private(set) var registerCallCount = 0
    private(set) var releaseCallCount = 0
    private(set) var dispatchedReports: [MouseInputReport] = []

    init(
        simulatedRegistrationError: VirtualMouseBackendError? = nil,
        simulatedDispatchError: VirtualMouseBackendError? = nil
    ) {
        self.simulatedRegistrationError = simulatedRegistrationError
        self.simulatedDispatchError = simulatedDispatchError
    }

    func setSimulatedRegistrationError(_ error: VirtualMouseBackendError?) {
        simulatedRegistrationError = error
    }

    func registerDevice(hasVirtualHIDEntitlement: Bool) async throws -> VirtualDeviceRegistrationInfo {
        registerCallCount += 1
        if registered {
            throw VirtualMouseBackendError.alreadyRegistered
        }
        if let error = simulatedRegistrationError {
            throw error
        }
        if !hasVirtualHIDEntitlement {
            throw VirtualMouseBackendError.creationRejectedMissingEntitlement(
                detail: "模拟自测：缺少 com.apple.developer.hid.virtual.device"
            )
        }
        registered = true
        return VirtualDeviceRegistrationInfo(
            productName: VirtualMouseIdentity.productName,
            manufacturerName: VirtualMouseIdentity.manufacturerName,
            modelNumber: VirtualMouseIdentity.modelNumber,
            serialNumber: VirtualMouseIdentity.serialNumber,
            vendorID: VirtualMouseIdentity.vendorID,
            productID: VirtualMouseIdentity.productID,
            deviceReferenceDescription: "SelfTest-Simulated-Device"
        )
    }

    func dispatchInputReport(_ report: MouseInputReport) async throws {
        guard registered else {
            throw VirtualMouseBackendError.notRegistered
        }
        if let error = simulatedDispatchError {
            throw error
        }
        dispatchedReports.append(report)
    }

    func releaseDevice() async {
        releaseCallCount += 1
        if registered {
            dispatchedReports.append(.idle)
            registered = false
        }
    }

    func isCurrentlyRegistered() async -> Bool {
        registered
    }
}
