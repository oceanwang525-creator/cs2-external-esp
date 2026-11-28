import Foundation

enum ExperimentPhase: Equatable, Sendable {
    case unregistered
    case registering
    case readyIdle
    case countdown(direction: MoveDirection, remainingSeconds: Int)
    case moving(direction: MoveDirection, completedSteps: Int, totalSteps: Int)
    case releasing
    case registrationFailed(String)

    var statusText: String {
        switch self {
        case .unregistered:
            return "未注册（静止）"
        case .registering:
            return "正在注册虚拟 HID 鼠标…"
        case .readyIdle:
            return "已注册 · 静止待命（等待主动触发）"
        case .countdown(let direction, let remainingSeconds):
            return "准备发送「\(direction.title)」：倒计时 \(remainingSeconds) 秒（可随时取消）"
        case .moving(let direction, let completedSteps, let totalSteps):
            return "正在发送「\(direction.title)」：第 \(completedSteps)/\(totalSteps) 步"
        case .releasing:
            return "正在停止并释放虚拟设备…"
        case .registrationFailed:
            return "未注册（设备创建被拒绝或失败）"
        }
    }

    var isBusyWithMovement: Bool {
        switch self {
        case .countdown, .moving:
            return true
        default:
            return false
        }
    }
}

struct ControllerSnapshot: Equatable, Sendable {
    let permissions: PermissionSnapshot
    let phase: ExperimentPhase
    let registrationInfo: VirtualDeviceRegistrationInfo?
    let lastErrorMessage: String?
    let lastActionMessage: String
    let logLines: [String]
}

@MainActor
final class ExperimentController {
    typealias SleepMillisecondsFn = @Sendable (Int) async throws -> Void
    typealias PermissionProviderFn = @MainActor () -> PermissionSnapshot

    private let backend: any VirtualMouseBackend
    private let permissionProvider: PermissionProviderFn
    private let sleepMilliseconds: SleepMillisecondsFn
    private let countdownTickMs: Int

    private(set) var permissions: PermissionSnapshot
    private(set) var phase: ExperimentPhase = .unregistered
    private(set) var registrationInfo: VirtualDeviceRegistrationInfo?
    private(set) var lastErrorMessage: String?
    private(set) var lastActionMessage: String = "应用已启动，默认保持静止，未创建虚拟设备且未发送任何输入。"
    private(set) var logLines: [String] = []

    private var activeTask: Task<Void, Never>?
    private var activeRunToken: UInt64 = 0
    private var isShuttingDown = false

    var onChange: ((ControllerSnapshot) -> Void)?

    init(
        backend: any VirtualMouseBackend = CoreHIDVirtualMouseBackend(),
        permissionProvider: @escaping PermissionProviderFn = { PermissionInspector.inspectCurrentProcess() },
        countdownTickMs: Int = 1000,
        sleepMilliseconds: @escaping SleepMillisecondsFn = { ms in
            try await Task.sleep(for: .milliseconds(ms))
        }
    ) {
        self.backend = backend
        self.permissionProvider = permissionProvider
        self.countdownTickMs = max(1, countdownTickMs)
        self.sleepMilliseconds = sleepMilliseconds
        self.permissions = permissionProvider()
        appendLog("已初始化实验控制器：默认静止，未注册设备。")
    }

    var snapshot: ControllerSnapshot {
        ControllerSnapshot(
            permissions: permissions,
            phase: phase,
            registrationInfo: registrationInfo,
            lastErrorMessage: lastErrorMessage,
            lastActionMessage: lastActionMessage,
            logLines: logLines
        )
    }

    func refreshPermissions() {
        permissions = permissionProvider()
        lastActionMessage = "已刷新权限、签名与 Entitlement 状态。"
        appendLog("刷新状态：签名=\(permissions.signingSummary)，VirtualHID Entitlement=\(permissions.hasVirtualHIDEntitlement ? "已具备" : "缺失")，辅助功能=\(permissions.accessibilityTrusted ? "已授权" : "未授权")。")
        notify()
    }

    func requestAccessibilityPrompt() {
        let trusted = PermissionInspector.requestAccessibilityAuthorizationPrompt()
        permissions = permissionProvider()
        if trusted {
            lastErrorMessage = nil
            lastActionMessage = "当前独立应用已具备辅助功能权限。"
            appendLog("辅助功能检查：已授权。")
        } else {
            lastActionMessage = "已发起系统辅助功能授权请求，请在系统设置中勾选当前独立应用后点击「刷新状态」。"
            appendLog("已调用系统辅助功能授权提示（AXTrustedCheckOptionPrompt）。")
        }
        notify()
    }

    func openAccessibilitySettings() {
        if PermissionInspector.openSystemAccessibilitySettings() {
            lastActionMessage = "已打开系统设置 → 隐私与安全性 → 辅助功能。"
            appendLog("已打开系统辅助功能设置面板。")
        } else {
            lastErrorMessage = "无法打开系统设置面板，请手动前往「系统设置 → 隐私与安全性 → 辅助功能」。"
            appendLog("打开系统设置失败。")
        }
        notify()
    }

    func registerDevice() async {
        guard !isShuttingDown else { return }

        switch phase {
        case .registering:
            lastErrorMessage = "正在注册虚拟设备，请勿重复点击。"
            appendLog("忽略重复注册请求：当前正在注册中。")
            notify()
            return
        case .releasing:
            lastErrorMessage = "正在释放虚拟设备，请等待释放完成后再试。"
            appendLog("忽略注册请求：当前正在释放设备。")
            notify()
            return
        case .readyIdle, .countdown, .moving:
            lastErrorMessage = VirtualMouseBackendError.alreadyRegistered.localizedDescription
            appendLog("忽略重复注册请求：设备已处于激活状态。")
            notify()
            return
        case .unregistered, .registrationFailed:
            break
        }

        permissions = permissionProvider()
        lastErrorMessage = nil
        phase = .registering
        lastActionMessage = "正在通过 CoreHID 请求创建「\(VirtualMouseIdentity.productName)」…"
        appendLog("开始注册虚拟设备：\(VirtualMouseIdentity.productName) (VID=0x\(String(format: "%04X", VirtualMouseIdentity.vendorID)), PID=0x\(String(format: "%04X", VirtualMouseIdentity.productID)))")
        notify()

        do {
            let info = try await backend.registerDevice(
                hasVirtualHIDEntitlement: permissions.hasVirtualHIDEntitlement
            )
            guard !isShuttingDown else {
                await backend.releaseDevice()
                return
            }
            registrationInfo = info
            lastErrorMessage = nil
            phase = .readyIdle
            lastActionMessage = "虚拟鼠标已注册并保持静止（\(info.deviceReferenceDescription)）。不会自动发送任何移动报告。"
            appendLog("注册成功：\(info.productName) [\(info.deviceReferenceDescription)]，当前静止待命。")
            notify()
        } catch {
            registrationInfo = nil
            let detail = error.localizedDescription
            lastErrorMessage = detail
            phase = .registrationFailed(detail)
            lastActionMessage = "虚拟鼠标注册未成功，未产生任何系统输入。"
            appendLog("注册失败：\(detail)")
            notify()
        }
    }

    func startDirectionalTest(direction: MoveDirection, parameters: MovementParameters) {
        guard !isShuttingDown else { return }

        switch phase {
        case .unregistered, .registrationFailed:
            let message = "请先点击「注册虚拟鼠标」并确认注册成功，再触发方向测试。"
            lastErrorMessage = message
            appendLog("拒绝触发「\(direction.title)」：设备尚未注册。")
            notify()
            return
        case .registering:
            let message = "设备正在注册中，请等待注册完成。"
            lastErrorMessage = message
            appendLog("拒绝触发「\(direction.title)」：设备正在注册。")
            notify()
            return
        case .releasing:
            let message = "设备正在释放中，无法启动位移测试。"
            lastErrorMessage = message
            appendLog("拒绝触发「\(direction.title)」：设备正在释放。")
            notify()
            return
        case .countdown, .moving:
            let message = "已有位移测试正在进行中，请先等待完成或点击「停止 / 取消」。"
            lastErrorMessage = message
            appendLog("拒绝重复触发「\(direction.title)」：当前已有活动测试。")
            notify()
            return
        case .readyIdle:
            break
        }

        let plan: MovementPlan
        do {
            plan = try MovementPlan.build(direction: direction, parameters: parameters)
        } catch {
            let detail = error.localizedDescription
            lastErrorMessage = detail
            appendLog("参数校验未通过：\(detail)")
            notify()
            return
        }

        lastErrorMessage = nil
        activeRunToken &+= 1
        let runToken = activeRunToken
        phase = .countdown(direction: direction, remainingSeconds: plan.parameters.countdownSeconds)
        lastActionMessage = "已触发「\(direction.title)」测试（总计 dx=\(plan.totalDX), dy=\(plan.totalDY)，\(plan.parameters.durationMs) ms / \(plan.parameters.steps) 步），\(plan.parameters.countdownSeconds) 秒后开始发送。"
        appendLog("启动倒计时：方向=\(direction.title)，总位移=(dx=\(plan.totalDX), dy=\(plan.totalDY))，步数=\(plan.parameters.steps)，持续=\(plan.parameters.durationMs) ms，倒计时=\(plan.parameters.countdownSeconds) s。")
        notify()

        let tickMs = countdownTickMs
        let sleepFn = sleepMilliseconds
        activeTask = Task { @MainActor [weak self] in
            guard let self else { return }
            await self.executePlannedMovement(plan: plan, runToken: runToken, tickMs: tickMs, sleepFn: sleepFn)
        }
    }

    func cancelActiveMovement(reason: String = "用户主动取消") async {
        guard phase.isBusyWithMovement else {
            lastActionMessage = "当前没有正在执行的位移测试。"
            appendLog("收到取消指令（\(reason)）：当前处于空闲状态，无需取消。")
            notify()
            return
        }

        let wasMoving: Bool
        if case .moving = phase {
            wasMoving = true
        } else {
            wasMoving = false
        }

        activeRunToken &+= 1
        activeTask?.cancel()
        activeTask = nil

        if wasMoving {
            try? await backend.dispatchInputReport(.idle)
            lastActionMessage = "已中途停止位移测试并发送归零静止报告（\(reason)）。"
            appendLog("已停止正在发送的位移测试（\(reason)），已补发归零报告。")
        } else {
            lastActionMessage = "已在倒计时阶段取消本次测试，未发送任何 HID 位移报告（\(reason)）。"
            appendLog("已在倒计时阶段取消测试（\(reason)），零报告发出。")
        }

        if registrationInfo != nil {
            phase = .readyIdle
        } else {
            phase = .unregistered
        }
        notify()
    }

    func stopAndReleaseDevice() async {
        if case .releasing = phase {
            lastErrorMessage = "正在释放虚拟设备，请勿重复点击。"
            appendLog("忽略重复释放请求：当前已在释放流程中。")
            notify()
            return
        }

        let hadTask = activeTask != nil || phase.isBusyWithMovement
        activeRunToken &+= 1
        activeTask?.cancel()
        activeTask = nil

        let backendRegistered = await backend.isCurrentlyRegistered()
        guard registrationInfo != nil || backendRegistered else {
            phase = .unregistered
            if hadTask {
                lastActionMessage = "已取消挂起操作；当前无已注册虚拟设备。"
            } else {
                lastActionMessage = "当前没有已注册的虚拟设备，无需释放。"
            }
            appendLog("请求停止并释放：当前无活动设备。")
            notify()
            return
        }

        phase = .releasing
        lastErrorMessage = nil
        lastActionMessage = "正在停止测试并释放虚拟 HID 鼠标设备…"
        appendLog("开始释放虚拟 HID 鼠标设备…")
        notify()

        await backend.releaseDevice()
        registrationInfo = nil
        phase = .unregistered
        lastActionMessage = "虚拟 HID 鼠标设备已释放并从系统注销，恢复初始静止状态。"
        appendLog("虚拟 HID 鼠标设备释放完成。")
        notify()
    }

    func shutdownForTermination() async {
        guard !isShuttingDown else { return }
        isShuttingDown = true
        activeRunToken &+= 1
        activeTask?.cancel()
        activeTask = nil
        await backend.releaseDevice()
        registrationInfo = nil
        phase = .unregistered
        appendLog("应用退出清理完成：已停止任务并释放虚拟设备。")
    }

    private func executePlannedMovement(
        plan: MovementPlan,
        runToken: UInt64,
        tickMs: Int,
        sleepFn: SleepMillisecondsFn
    ) async {
        // 1. Countdown before any HID report is sent
        var remaining = plan.parameters.countdownSeconds
        while remaining > 0 {
            guard isRunCurrent(runToken) else { return }
            phase = .countdown(direction: plan.direction, remainingSeconds: remaining)
            notify()
            do {
                try await sleepFn(tickMs)
            } catch {
                return
            }
            remaining -= 1
        }

        guard isRunCurrent(runToken) else { return }

        // 2. Bounded step-by-step relative HID report dispatch
        var sentDX = 0
        var sentDY = 0
        let totalSteps = plan.stepReports.count

        for (index, report) in plan.stepReports.enumerated() {
            guard isRunCurrent(runToken) else { return }
            let stepNumber = index + 1
            phase = .moving(direction: plan.direction, completedSteps: stepNumber, totalSteps: totalSteps)
            notify()

            do {
                try await backend.dispatchInputReport(report)
                sentDX += Int(report.dx)
                sentDY += Int(report.dy)
            } catch {
                guard isRunCurrent(runToken) else { return }
                activeTask = nil
                let detail = error.localizedDescription
                lastErrorMessage = detail
                phase = (registrationInfo != nil) ? .readyIdle : .unregistered
                lastActionMessage = "第 \(stepNumber) 步报告发送失败（已发送 dx=\(sentDX), dy=\(sentDY)）。"
                appendLog("发送失败：\(detail)（已完成 \(index)/\(totalSteps) 步）")
                notify()
                return
            }

            if stepNumber < totalSteps {
                do {
                    try await sleepFn(plan.stepIntervalMs)
                } catch {
                    return
                }
            }
        }

        guard isRunCurrent(runToken) else { return }

        // 3. Explicit neutral idle report at end of movement burst
        try? await backend.dispatchInputReport(.idle)

        guard isRunCurrent(runToken) else { return }
        activeTask = nil
        phase = .readyIdle
        lastActionMessage = "已完成「\(plan.direction.title)」位移报告提交（累计 dx=\(sentDX), dy=\(sentDY)，共 \(totalSteps) 步 + 归零帧），设备恢复静止。"
        appendLog("完成位移测试：方向=\(plan.direction.title)，累计 dx=\(sentDX), dy=\(sentDY)，步数=\(totalSteps)，尾帧=\(MouseInputReport.idle.hexString)。")
        notify()
    }

    private func isRunCurrent(_ token: UInt64) -> Bool {
        !isShuttingDown && !Task.isCancelled && activeRunToken == token
    }

    private func appendLog(_ message: String) {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let timestamp = formatter.string(from: Date())
        logLines.append("[\(timestamp)] \(message)")
        if logLines.count > 200 {
            logLines.removeFirst(logLines.count - 200)
        }
    }

    private func notify() {
        onChange?(snapshot)
    }
}
