import Foundation

enum SelfTestError: LocalizedError {
    case assertionFailed(String)

    var errorDescription: String? {
        switch self {
        case .assertionFailed(let detail):
            return "自测断言失败：\(detail)"
        }
    }
}

enum SelfTestRunner {
    @MainActor
    static func runAll() async throws -> [String] {
        var passedChecks: [String] = []

        // 1. HID Descriptor structural validation
        try HIDDescriptorValidator.validateMouseDescriptor()
        try expect(VirtualMouseIdentity.reportDescriptor.count == 54, "HID 鼠标描述符长度应为 54 字节")
        passedChecks.append("HID 报告描述符结构校验通过（Generic Desktop Mouse, Report ID=1, 5 字节帧长, 54 字节描述符）")

        // 2. Report byte encoding & boundary checks
        let idle = MouseInputReport.idle
        try expect(idle.encodedData == Data([0x01, 0x00, 0x00, 0x00, 0x00]), "静止归零报告编码应为 01 00 00 00 00")

        let upReport = try MouseInputReport(validatingButtons: 0, dx: 0, dy: -8, wheel: 0)
        try expect(upReport.encodedData == Data([0x01, 0x00, 0x00, 0xF8, 0x00]), "上移 -8 编码应为 01 00 00 F8 00")

        let downReport = try MouseInputReport(validatingButtons: 0, dx: 0, dy: 8, wheel: 0)
        try expect(downReport.encodedData == Data([0x01, 0x00, 0x00, 0x08, 0x00]), "下移 +8 编码应为 01 00 00 08 00")

        let leftReport = try MouseInputReport(validatingButtons: 0, dx: -15, dy: 0, wheel: 0)
        try expect(leftReport.encodedData == Data([0x01, 0x00, 0xF1, 0x00, 0x00]), "左移 -15 编码应为 01 00 F1 00 00")

        let rightReport = try MouseInputReport(validatingButtons: 0, dx: 15, dy: 0, wheel: 0)
        try expect(rightReport.encodedData == Data([0x01, 0x00, 0x0F, 0x00, 0x00]), "右移 +15 编码应为 01 00 0F 00 00")

        try expectThrows {
            _ = try MouseInputReport(validatingButtons: 0, dx: 128, dy: 0, wheel: 0)
        }
        try expectThrows {
            _ = try MouseInputReport(validatingButtons: 0, dx: 0, dy: -128, wheel: 0)
        }
        try expectThrows {
            _ = try MouseInputReport(validatingButtons: 0x08, dx: 0, dy: 0, wheel: 0)
        }
        passedChecks.append("上下左右及归零 HID 输入报告二进制补码编码与越界拦截校验通过")

        // 3. Movement plan safety caps & exact displacement sum across all 4 directions
        for direction in MoveDirection.allCases {
            let params = MovementParameters(countdownSeconds: 3, distanceCounts: 37, durationMs: 250, steps: 13)
            let plan = try MovementPlan.build(direction: direction, parameters: params)
            let sumX = plan.stepReports.reduce(0) { $0 + Int($1.dx) }
            let sumY = plan.stepReports.reduce(0) { $0 + Int($1.dy) }
            try expect(sumX == direction.unitVector.dx * 37, "\(direction.title) 累计 dx 应精确等于目标值")
            try expect(sumY == direction.unitVector.dy * 37, "\(direction.title) 累计 dy 应精确等于目标值")
            try expect(plan.stepReports.allSatisfy { $0.buttons == 0 && $0.wheel == 0 }, "测试报告不应包含按键或滚轮输入")
        }

        try expectThrows {
            _ = try MovementPlan.build(direction: .right, parameters: MovementParameters(countdownSeconds: 0, distanceCounts: 32, durationMs: 240, steps: 16))
        }
        try expectThrows {
            _ = try MovementPlan.build(direction: .right, parameters: MovementParameters(countdownSeconds: 3, distanceCounts: 121, durationMs: 240, steps: 16))
        }
        try expectThrows {
            _ = try MovementPlan.build(direction: .right, parameters: MovementParameters(countdownSeconds: 3, distanceCounts: 32, durationMs: 1001, steps: 16))
        }
        passedChecks.append("四方向分步轨迹求和精度与倒计时/位移量/持续时间上限拦截校验通过")

        // 4. Controller lifecycle & edge-case state machine tests (zero OS HID calls)
        try await runControllerStateMachineChecks()
        passedChecks.append("控制器状态机（默认静止、缺权限拒绝、重复操作防护、倒计时取消、中途停止释放、退出清理）自测通过")

        return passedChecks
    }

    @MainActor
    private static func runControllerStateMachineChecks() async throws {
        let unentitledPerm = makeSyntheticPermission(hasEntitlement: false)
        let entitledPerm = makeSyntheticPermission(hasEntitlement: true)

        // 4a. Missing entitlement rejection & pre-registration trigger guard
        let simFailure = SimulatedVirtualMouseBackend()
        let failingController = ExperimentController(
            backend: simFailure,
            permissionProvider: { unentitledPerm },
            countdownTickMs: 2,
            sleepMilliseconds: { _ in try await Task.sleep(for: .milliseconds(1)) }
        )
        try expect(failingController.phase == .unregistered, "初始状态必须为未注册静止")
        let initialDispatched = await simFailure.dispatchedReports
        try expect(initialDispatched.isEmpty, "启动时不得发送任何报告")

        failingController.startDirectionalTest(direction: .up, parameters: .standard)
        try expect(failingController.phase == .unregistered, "未注册时触发移动必须被拒绝")
        try expect(failingController.lastErrorMessage != nil, "未注册触发应提示明确错误")

        await failingController.registerDevice()
        if case .registrationFailed = failingController.phase {
            // expected
        } else {
            throw SelfTestError.assertionFailed("缺少 Entitlement 时应进入 registrationFailed 状态")
        }

        // 4b. Normal registration, duplicate guard, countdown cancellation, full run, stop & release, termination
        let simBackend = SimulatedVirtualMouseBackend()
        let controller = ExperimentController(
            backend: simBackend,
            permissionProvider: { entitledPerm },
            countdownTickMs: 5,
            sleepMilliseconds: { ms in try await Task.sleep(for: .milliseconds(max(1, min(ms, 5)))) }
        )

        await controller.registerDevice()
        try expect(controller.phase == .readyIdle, "具备条件时注册后应进入 readyIdle 静止待命")

        // Duplicate registration must be rejected without calling backend twice
        await controller.registerDevice()
        let regCalls = await simBackend.registerCallCount
        try expect(regCalls == 1, "重复点击注册不得重复创建底层虚拟设备")

        // Start countdown with long ticks & cancel before completion -> 0 reports sent
        let slowControllerBackend = SimulatedVirtualMouseBackend()
        let slowController = ExperimentController(
            backend: slowControllerBackend,
            permissionProvider: { entitledPerm },
            countdownTickMs: 80,
            sleepMilliseconds: { ms in try await Task.sleep(for: .milliseconds(ms)) }
        )
        await slowController.registerDevice()
        slowController.startDirectionalTest(
            direction: .left,
            parameters: MovementParameters(countdownSeconds: 3, distanceCounts: 20, durationMs: 200, steps: 10)
        )
        try expect(slowController.phase.isBusyWithMovement, "触发后应处于倒计时状态")

        // Duplicate directional trigger during countdown must be rejected
        slowController.startDirectionalTest(direction: .right, parameters: .standard)
        try expect(slowController.lastErrorMessage != nil, "倒计时期间重复触发应返回明确错误提示")

        await slowController.cancelActiveMovement(reason: "自测取消倒计时")
        try expect(slowController.phase == .readyIdle, "取消倒计时后应回到 readyIdle")
        let cancelledReports = await slowControllerBackend.dispatchedReports
        try expect(cancelledReports.isEmpty, "倒计时阶段取消不得发出任何 HID 报告")

        // Mid-movement stop check: start 10-step movement with short countdown, cancel mid-flight
        let midStopBackend = SimulatedVirtualMouseBackend()
        let midStopController = ExperimentController(
            backend: midStopBackend,
            permissionProvider: { entitledPerm },
            countdownTickMs: 2,
            sleepMilliseconds: { ms in try await Task.sleep(for: .milliseconds(ms)) }
        )
        await midStopController.registerDevice()
        midStopController.startDirectionalTest(
            direction: .down,
            parameters: MovementParameters(countdownSeconds: 1, distanceCounts: 40, durationMs: 400, steps: 10)
        )
        for _ in 0..<40 {
            if case .moving = midStopController.phase { break }
            try await Task.sleep(for: .milliseconds(5))
        }
        if case .moving = midStopController.phase {
            await midStopController.cancelActiveMovement(reason: "自测中途停止")
            try expect(midStopController.phase == .readyIdle, "中途停止后应回到 readyIdle")
            let midReports = await midStopBackend.dispatchedReports
            try expect(!midReports.isEmpty && midReports.count < 11, "中途停止应提前终止剩余步数")
            try expect(midReports.last == .idle, "中途停止后最后一帧必须补发归零静止报告")
        } else {
            throw SelfTestError.assertionFailed("自测未能在预期时间内观察到 moving 阶段")
        }
        await midStopController.stopAndReleaseDevice()

        // Full movement execution on fast controller
        let testParams = MovementParameters(countdownSeconds: 1, distanceCounts: 16, durationMs: 80, steps: 4)
        controller.startDirectionalTest(direction: .right, parameters: testParams)
        for _ in 0..<60 {
            if controller.phase == .readyIdle { break }
            try await Task.sleep(for: .milliseconds(5))
        }
        try expect(controller.phase == .readyIdle, "完成单次测试后应自动回到 readyIdle 静止状态")
        let sentReports = await simBackend.dispatchedReports
        // 4 step reports + 1 trailing idle report = 5 reports
        try expect(sentReports.count == 5, "4 步位移加尾帧归零应共提交 5 帧报告，实际 \(sentReports.count)")
        let totalDX = sentReports.reduce(0) { $0 + Int($1.dx) }
        try expect(totalDX == 16, "累计提交 dx 应为 16")
        try expect(sentReports.last == .idle, "最后一帧必须为归零静止报告")

        // Stop & release idempotency
        await controller.stopAndReleaseDevice()
        try expect(controller.phase == .unregistered, "释放设备后应回到 unregistered")
        let isStillReg = await simBackend.isCurrentlyRegistered()
        try expect(!isStillReg, "释放后底层设备必须处于已注销状态")

        // Repeat release should succeed cleanly without error crash
        await controller.stopAndReleaseDevice()
        try expect(controller.phase == .unregistered, "重复释放调用应安全保持 unregistered")

        // Shutdown cleanup during active state
        await slowController.shutdownForTermination()
        let slowStillReg = await slowControllerBackend.isCurrentlyRegistered()
        try expect(!slowStillReg, "退出清理必须注销已注册的虚拟设备")
    }

    private static func makeSyntheticPermission(hasEntitlement: Bool) -> PermissionSnapshot {
        PermissionSnapshot(
            bundleIdentifier: VirtualMouseIdentity.defaultBundleIdentifier,
            bundlePath: "/Applications/CS2 Virtual HID Mouse Lab.app",
            executablePath: "/Applications/CS2 Virtual HID Mouse Lab.app/Contents/MacOS/cs2-vhid-mouse-lab",
            isBundledApp: true,
            pid: 1000,
            parentPID: 1,
            parentProcessName: "launchd",
            parentBundleIdentifier: nil,
            isCodeSigned: true,
            isAdHocSigned: !hasEntitlement,
            signingIdentifier: VirtualMouseIdentity.defaultBundleIdentifier,
            hasTeamIdentifier: hasEntitlement,
            hasEmbeddedProvisioningProfile: hasEntitlement,
            hasVirtualHIDEntitlement: hasEntitlement,
            accessibilityTrusted: true,
            postEventPreflight: true,
            hidPostEventAccess: .granted,
            hidListenEventAccess: .unknown
        )
    }

    private static func expect(_ condition: @autoclosure () -> Bool, _ message: String) throws {
        if !condition() {
            throw SelfTestError.assertionFailed(message)
        }
    }

    private static func expectThrows(_ block: () throws -> Void) throws {
        do {
            try block()
        } catch {
            return
        }
        throw SelfTestError.assertionFailed("预期抛出错误但实际未抛出")
    }
}
