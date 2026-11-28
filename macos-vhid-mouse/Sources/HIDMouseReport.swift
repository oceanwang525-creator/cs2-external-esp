import Foundation

/// Explicit experimental identity for the virtual HID mouse device.
enum VirtualMouseIdentity {
    static let appDisplayName = "CS2 Virtual HID Mouse Lab"
    static let defaultBundleIdentifier = "local.research.cs2-virtual-hid-mouse-lab"

    static let productName = "CS2 Input Research Virtual HID Mouse"
    static let manufacturerName = "CS2 Input Compatibility Lab"
    static let modelNumber = "CS2-VHID-MOUSE-EXP-1"
    static let serialNumber = "CS2-VHID-EXP-0001"
    static let uniqueID = "local.research.cs2-virtual-hid-mouse.exp1"

    /// pid.codes generic local testing VID/PID pair (non-commercial local hardware/HID research).
    static let vendorID: UInt32 = 0x1209
    static let productID: UInt32 = 0x0001
    static let versionNumber: UInt64 = 1

    static let reportID: UInt8 = 0x01
    static let inputReportLength = 5

    /// Standard USB HID 1.11 Generic Desktop Relative Mouse descriptor with Report ID 1.
    /// Layout (5 bytes total):
    ///   Byte 0: Report ID (0x01)
    ///   Byte 1: Buttons 1..3 (bits 0..2) + 5-bit constant padding (bits 3..7)
    ///   Byte 2: Relative X (-127...127)
    ///   Byte 3: Relative Y (-127...127)
    ///   Byte 4: Relative Wheel (-127...127)
    static let reportDescriptorBytes: [UInt8] = [
        0x05, 0x01,       // Usage Page (Generic Desktop)
        0x09, 0x02,       // Usage (Mouse)
        0xA1, 0x01,       // Collection (Application)
        0x85, reportID,   //   Report ID (1)
        0x09, 0x01,       //   Usage (Pointer)
        0xA1, 0x00,       //   Collection (Physical)
        0x05, 0x09,       //     Usage Page (Button)
        0x19, 0x01,       //     Usage Minimum (Button 1)
        0x29, 0x03,       //     Usage Maximum (Button 3)
        0x15, 0x00,       //     Logical Minimum (0)
        0x25, 0x01,       //     Logical Maximum (1)
        0x95, 0x03,       //     Report Count (3)
        0x75, 0x01,       //     Report Size (1)
        0x81, 0x02,       //     Input (Data, Variable, Absolute)
        0x95, 0x01,       //     Report Count (1)
        0x75, 0x05,       //     Report Size (5)
        0x81, 0x01,       //     Input (Constant) - 5-bit padding
        0x05, 0x01,       //     Usage Page (Generic Desktop)
        0x09, 0x30,       //     Usage (X)
        0x09, 0x31,       //     Usage (Y)
        0x09, 0x38,       //     Usage (Wheel)
        0x15, 0x81,       //     Logical Minimum (-127)
        0x25, 0x7F,       //     Logical Maximum (127)
        0x75, 0x08,       //     Report Size (8)
        0x95, 0x03,       //     Report Count (3)
        0x81, 0x06,       //     Input (Data, Variable, Relative)
        0xC0,             //   End Collection (Physical)
        0xC0,             // End Collection (Application)
    ]

    static var reportDescriptor: Data {
        Data(reportDescriptorBytes)
    }
}

enum MoveDirection: String, CaseIterable, Sendable {
    case up
    case down
    case left
    case right

    var title: String {
        switch self {
        case .up: return "上移"
        case .down: return "下移"
        case .left: return "左移"
        case .right: return "右移"
        }
    }

    var buttonLabel: String {
        switch self {
        case .up: return "↑ 上移"
        case .down: return "↓ 下移"
        case .left: return "← 左移"
        case .right: return "→ 右移"
        }
    }

    var unitVector: (dx: Int, dy: Int) {
        switch self {
        case .up: return (0, -1)
        case .down: return (0, 1)
        case .left: return (-1, 0)
        case .right: return (1, 0)
        }
    }
}

enum MovementSafetyPolicy {
    static let countdownRange = 1...10
    static let defaultCountdownSeconds = 3

    static let distanceRange = 4...120
    static let defaultDistanceCounts = 32

    static let durationMsRange = 50...1000
    static let defaultDurationMs = 240

    static let stepsRange = 1...40
    static let defaultSteps = 16

    static let perReportAxisRange = -127...127
}

struct MovementParameters: Equatable, Sendable {
    var countdownSeconds: Int
    var distanceCounts: Int
    var durationMs: Int
    var steps: Int

    static let standard = MovementParameters(
        countdownSeconds: MovementSafetyPolicy.defaultCountdownSeconds,
        distanceCounts: MovementSafetyPolicy.defaultDistanceCounts,
        durationMs: MovementSafetyPolicy.defaultDurationMs,
        steps: MovementSafetyPolicy.defaultSteps
    )

    func validate() throws {
        guard MovementSafetyPolicy.countdownRange.contains(countdownSeconds) else {
            throw HIDReportValidationError.invalidCountdown(countdownSeconds)
        }
        guard MovementSafetyPolicy.distanceRange.contains(distanceCounts) else {
            throw HIDReportValidationError.invalidDistance(distanceCounts)
        }
        guard MovementSafetyPolicy.durationMsRange.contains(durationMs) else {
            throw HIDReportValidationError.invalidDuration(durationMs)
        }
        guard MovementSafetyPolicy.stepsRange.contains(steps) else {
            throw HIDReportValidationError.invalidSteps(steps)
        }
    }
}

enum HIDReportValidationError: LocalizedError, Equatable, Sendable {
    case invalidCountdown(Int)
    case invalidDistance(Int)
    case invalidDuration(Int)
    case invalidSteps(Int)
    case axisOutOfBounds(dx: Int, dy: Int)
    case invalidButtonMask(UInt8)
    case malformedDescriptor(String)

    var errorDescription: String? {
        switch self {
        case .invalidCountdown(let value):
            return "倒计时 \(value) 秒超出允许范围（\(MovementSafetyPolicy.countdownRange.lowerBound)–\(MovementSafetyPolicy.countdownRange.upperBound) 秒）"
        case .invalidDistance(let value):
            return "单次位移 \(value) 超出安全上限（\(MovementSafetyPolicy.distanceRange.lowerBound)–\(MovementSafetyPolicy.distanceRange.upperBound) HID 计数）"
        case .invalidDuration(let value):
            return "持续时间 \(value) ms 超出安全上限（\(MovementSafetyPolicy.durationMsRange.lowerBound)–\(MovementSafetyPolicy.durationMsRange.upperBound) ms）"
        case .invalidSteps(let value):
            return "拆分步数 \(value) 超出允许范围（\(MovementSafetyPolicy.stepsRange.lowerBound)–\(MovementSafetyPolicy.stepsRange.upperBound) 步）"
        case .axisOutOfBounds(let dx, let dy):
            return "单帧 HID 相对位移 (dx=\(dx), dy=\(dy)) 超出 -127…127 编码范围"
        case .invalidButtonMask(let mask):
            return "按钮掩码 0x\(String(mask, radix: 16)) 超出 3 键范围（0x00–0x07）"
        case .malformedDescriptor(let detail):
            return "HID 报告描述符校验失败：\(detail)"
        }
    }
}

struct MouseInputReport: Equatable, Sendable {
    let buttons: UInt8
    let dx: Int8
    let dy: Int8
    let wheel: Int8

    static let idle = MouseInputReport(buttons: 0, dx: 0, dy: 0, wheel: 0)

    init(buttons: UInt8 = 0, dx: Int8, dy: Int8, wheel: Int8 = 0) {
        self.buttons = buttons & 0x07
        self.dx = dx
        self.dy = dy
        self.wheel = wheel
    }

    init(validatingButtons buttons: UInt8 = 0, dx: Int, dy: Int, wheel: Int = 0) throws {
        guard buttons <= 0x07 else {
            throw HIDReportValidationError.invalidButtonMask(buttons)
        }
        guard MovementSafetyPolicy.perReportAxisRange.contains(dx),
              MovementSafetyPolicy.perReportAxisRange.contains(dy),
              MovementSafetyPolicy.perReportAxisRange.contains(wheel) else {
            throw HIDReportValidationError.axisOutOfBounds(dx: dx, dy: dy)
        }
        self.buttons = buttons
        self.dx = Int8(dx)
        self.dy = Int8(dy)
        self.wheel = Int8(wheel)
    }

    var encodedData: Data {
        Data([
            VirtualMouseIdentity.reportID,
            buttons & 0x07,
            UInt8(bitPattern: dx),
            UInt8(bitPattern: dy),
            UInt8(bitPattern: wheel),
        ])
    }

    var hexString: String {
        encodedData.map { String(format: "%02X", $0) }.joined(separator: " ")
    }
}

struct MovementPlan: Equatable, Sendable {
    let direction: MoveDirection
    let parameters: MovementParameters
    let totalDX: Int
    let totalDY: Int
    let stepIntervalMs: Int
    let stepReports: [MouseInputReport]

    static func build(direction: MoveDirection, parameters: MovementParameters) throws -> MovementPlan {
        try parameters.validate()
        let vector = direction.unitVector
        let targetDX = vector.dx * parameters.distanceCounts
        let targetDY = vector.dy * parameters.distanceCounts

        var reports: [MouseInputReport] = []
        reports.reserveCapacity(parameters.steps)

        var sentX = 0
        var sentY = 0
        for step in 1...parameters.steps {
            let nextX = Int((Double(targetDX) * Double(step) / Double(parameters.steps)).rounded())
            let nextY = Int((Double(targetDY) * Double(step) / Double(parameters.steps)).rounded())
            let stepX = nextX - sentX
            let stepY = nextY - sentY
            let report = try MouseInputReport(validatingButtons: 0, dx: stepX, dy: stepY, wheel: 0)
            reports.append(report)
            sentX = nextX
            sentY = nextY
        }

        let intervalMs = max(1, parameters.durationMs / parameters.steps)
        return MovementPlan(
            direction: direction,
            parameters: parameters,
            totalDX: sentX,
            totalDY: sentY,
            stepIntervalMs: intervalMs,
            stepReports: reports
        )
    }
}

enum HIDDescriptorValidator {
    /// Parses short-item tags in `VirtualMouseIdentity.reportDescriptorBytes` to verify collection balance
    /// and input bit width matching `VirtualMouseIdentity.inputReportLength`.
    static func validateMouseDescriptor(_ bytes: [UInt8] = VirtualMouseIdentity.reportDescriptorBytes) throws {
        guard !bytes.isEmpty else {
            throw HIDReportValidationError.malformedDescriptor("描述符为空")
        }

        var index = 0
        var openCollections = 0
        var reportIDCount = 0
        var currentReportSize = 0
        var currentReportCount = 0
        var totalInputBits = 0
        var sawGenericDesktopMouse = false
        var currentUsagePage: UInt32 = 0
        var lastUsage: UInt32 = 0

        while index < bytes.count {
            let prefix = bytes[index]
            if prefix == 0xFE {
                throw HIDReportValidationError.malformedDescriptor("不应包含长条目 0xFE")
            }
            let sizeCode = Int(prefix & 0x03)
            let dataLength = (sizeCode == 3) ? 4 : sizeCode
            let itemType = (prefix >> 2) & 0x03
            let itemTag = (prefix >> 4) & 0x0F

            guard index + 1 + dataLength <= bytes.count else {
                throw HIDReportValidationError.malformedDescriptor("偏移 \(index) 处数据截断")
            }

            var unsignedValue: UInt32 = 0
            for offset in 0..<dataLength {
                unsignedValue |= UInt32(bytes[index + 1 + offset]) << (offset * 8)
            }

            switch (itemType, itemTag) {
            case (0, 0x0A): // Collection
                openCollections += 1
                if openCollections == 1 && currentUsagePage == 0x01 && lastUsage == 0x02 {
                    sawGenericDesktopMouse = true
                }
            case (0, 0x0C): // End Collection
                openCollections -= 1
                guard openCollections >= 0 else {
                    throw HIDReportValidationError.malformedDescriptor("End Collection 多于 Collection")
                }
            case (0, 0x08): // Input
                totalInputBits += currentReportSize * currentReportCount
            case (1, 0x00): // Usage Page
                currentUsagePage = unsignedValue
            case (1, 0x07): // Report Size
                currentReportSize = Int(unsignedValue)
            case (1, 0x08): // Report ID
                reportIDCount += 1
                guard unsignedValue == UInt32(VirtualMouseIdentity.reportID) else {
                    throw HIDReportValidationError.malformedDescriptor("Report ID \(unsignedValue) 与预期不符")
                }
            case (1, 0x09): // Report Count
                currentReportCount = Int(unsignedValue)
            case (2, 0x00): // Usage
                lastUsage = unsignedValue
            default:
                break
            }

            index += 1 + dataLength
        }

        guard openCollections == 0 else {
            throw HIDReportValidationError.malformedDescriptor("Collection 未闭合（剩余 \(openCollections)）")
        }
        guard sawGenericDesktopMouse else {
            throw HIDReportValidationError.malformedDescriptor("缺少 Generic Desktop Mouse 顶层集合")
        }
        guard reportIDCount == 1 else {
            throw HIDReportValidationError.malformedDescriptor("应包含唯一 Report ID 声明")
        }
        let expectedPayloadBits = (VirtualMouseIdentity.inputReportLength - 1) * 8
        guard totalInputBits == expectedPayloadBits else {
            throw HIDReportValidationError.malformedDescriptor("Input 位宽为 \(totalInputBits) bits，预期 \(expectedPayloadBits) bits")
        }
    }
}
