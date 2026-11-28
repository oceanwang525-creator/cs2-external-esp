import AppKit
import Foundation

@MainActor
final class LabAppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate {
    private let controller: ExperimentController
    private var window: NSWindow?

    private var parameters = MovementParameters.standard

    // Status labels
    private let deviceIdentityLabel = NSTextField(wrappingLabelWithString: "")
    private let launchContextLabel = NSTextField(wrappingLabelWithString: "")
    private let signingStatusLabel = NSTextField(wrappingLabelWithString: "")
    private let entitlementStatusLabel = NSTextField(wrappingLabelWithString: "")
    private let accessibilityStatusLabel = NSTextField(wrappingLabelWithString: "")
    private let missingSummaryLabel = NSTextField(wrappingLabelWithString: "")

    private let registrationStateLabel = NSTextField(wrappingLabelWithString: "")
    private let actionSummaryLabel = NSTextField(wrappingLabelWithString: "")
    private let errorBannerLabel = NSTextField(wrappingLabelWithString: "")

    // Parameter labels & steppers
    private let countdownValueLabel = NSTextField(labelWithString: "")
    private let countdownStepper = NSStepper()

    private let distanceValueLabel = NSTextField(labelWithString: "")
    private let distanceStepper = NSStepper()

    private let durationValueLabel = NSTextField(labelWithString: "")
    private let durationStepper = NSStepper()

    private let stepsValueLabel = NSTextField(labelWithString: "")
    private let stepsStepper = NSStepper()

    // Action buttons
    private let registerButton = NSButton(title: "注册虚拟鼠标", target: nil, action: nil)
    private let releaseButton = NSButton(title: "停止并释放设备", target: nil, action: nil)

    private let upButton = NSButton(title: MoveDirection.up.buttonLabel, target: nil, action: nil)
    private let downButton = NSButton(title: MoveDirection.down.buttonLabel, target: nil, action: nil)
    private let leftButton = NSButton(title: MoveDirection.left.buttonLabel, target: nil, action: nil)
    private let rightButton = NSButton(title: MoveDirection.right.buttonLabel, target: nil, action: nil)
    private let cancelMoveButton = NSButton(title: "■ 停止 / 取消", target: nil, action: nil)

    // Log view
    private let logTextView = NSTextView()

    init(controller: ExperimentController) {
        self.controller = controller
        super.init()
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        setupMainMenu()
        buildMainWindow()
        controller.onChange = { [weak self] snapshot in
            self?.render(snapshot: snapshot)
        }
        updateParameterLabels()
        render(snapshot: controller.snapshot)
        NSApplication.shared.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        Task { @MainActor in
            await controller.shutdownForTermination()
            sender.reply(toApplicationShouldTerminate: true)
        }
        return .terminateLater
    }

    private func setupMainMenu() {
        let mainMenu = NSMenu()

        let appMenuItem = NSMenuItem()
        mainMenu.addItem(appMenuItem)
        let appMenu = NSMenu()
        let quitItem = NSMenuItem(
            title: "退出 \(VirtualMouseIdentity.appDisplayName)",
            action: #selector(NSApplication.terminate(_:)),
            keyEquivalent: "q"
        )
        appMenu.addItem(quitItem)
        appMenuItem.submenu = appMenu

        let editMenuItem = NSMenuItem()
        mainMenu.addItem(editMenuItem)
        let editMenu = NSMenu(title: "编辑")
        editMenu.addItem(withTitle: "复制", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        editMenu.addItem(withTitle: "全选", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        editMenuItem.submenu = editMenu

        NSApplication.shared.mainMenu = mainMenu
    }

    private func buildMainWindow() {
        let contentRect = NSRect(x: 0, y: 0, width: 680, height: 720)
        let win = NSWindow(
            contentRect: contentRect,
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered,
            defer: false
        )
        win.title = "\(VirtualMouseIdentity.appDisplayName) — CoreHID 虚拟鼠标实验"
        win.minSize = NSSize(width: 620, height: 660)
        win.delegate = self

        let rootStack = NSStackView()
        rootStack.orientation = .vertical
        rootStack.alignment = .leading
        rootStack.spacing = 12
        rootStack.edgeInsets = NSEdgeInsets(top: 14, left: 16, bottom: 14, right: 16)
        rootStack.translatesAutoresizingMaskIntoConstraints = false

        // 1. Permission & Entitlement Box
        let permStack = makeSectionStack()
        configureSelectableLabel(deviceIdentityLabel, font: .monospacedSystemFont(ofSize: 12, weight: .medium))
        configureSelectableLabel(launchContextLabel)
        configureSelectableLabel(signingStatusLabel)
        configureSelectableLabel(entitlementStatusLabel)
        configureSelectableLabel(accessibilityStatusLabel)
        configureSelectableLabel(missingSummaryLabel, color: .secondaryLabelColor)

        let permButtonsRow = NSStackView()
        permButtonsRow.orientation = .horizontal
        permButtonsRow.spacing = 8

        let refreshBtn = makeButton("刷新权限与签名", action: #selector(handleRefreshPermissions))
        let requestAXBtn = makeButton("请求辅助功能授权", action: #selector(handleRequestAccessibility))
        let openAXBtn = makeButton("打开系统辅助功能设置", action: #selector(handleOpenAccessibilitySettings))
        let copyDiagBtn = makeButton("复制诊断摘要", action: #selector(handleCopyDiagnostics))

        permButtonsRow.addArrangedSubview(refreshBtn)
        permButtonsRow.addArrangedSubview(requestAXBtn)
        permButtonsRow.addArrangedSubview(openAXBtn)
        permButtonsRow.addArrangedSubview(copyDiagBtn)

        permStack.addArrangedSubview(deviceIdentityLabel)
        permStack.addArrangedSubview(launchContextLabel)
        permStack.addArrangedSubview(signingStatusLabel)
        permStack.addArrangedSubview(entitlementStatusLabel)
        permStack.addArrangedSubview(accessibilityStatusLabel)
        permStack.addArrangedSubview(missingSummaryLabel)
        permStack.addArrangedSubview(permButtonsRow)

        let permBox = wrapInBox(title: "1. 独立运行环境、签名与系统权限", content: permStack)

        // 2. Virtual Device Lifecycle Box
        let deviceStack = makeSectionStack()
        configureSelectableLabel(registrationStateLabel, font: .systemFont(ofSize: 13, weight: .semibold))
        configureSelectableLabel(actionSummaryLabel)
        configureSelectableLabel(errorBannerLabel, color: .systemRed)

        registerButton.bezelStyle = .rounded
        registerButton.target = self
        registerButton.action = #selector(handleRegisterDevice)

        releaseButton.bezelStyle = .rounded
        releaseButton.target = self
        releaseButton.action = #selector(handleReleaseDevice)

        let deviceBtnRow = NSStackView(views: [registerButton, releaseButton])
        deviceBtnRow.orientation = .horizontal
        deviceBtnRow.spacing = 10

        deviceStack.addArrangedSubview(registrationStateLabel)
        deviceStack.addArrangedSubview(actionSummaryLabel)
        deviceStack.addArrangedSubview(errorBannerLabel)
        deviceStack.addArrangedSubview(deviceBtnRow)

        let deviceBox = wrapInBox(title: "2. CoreHID 虚拟鼠标注册与释放（默认静止）", content: deviceStack)

        // 3. Bounded Directional Movement Box
        let moveStack = makeSectionStack()
        let safetyNote = NSTextField(
            wrappingLabelWithString: "安全约束：启动与注册后均保持静止；每次测试必须人工点击触发，发送前强制倒计时（1–10 秒），单次总位移上限 120 计数，持续时间上限 1000 ms。"
        )
        safetyNote.font = .systemFont(ofSize: 11.5)
        safetyNote.textColor = .secondaryLabelColor

        configureStepper(
            countdownStepper,
            range: MovementSafetyPolicy.countdownRange,
            increment: 1,
            initial: parameters.countdownSeconds,
            action: #selector(handleCountdownChanged)
        )
        configureStepper(
            distanceStepper,
            range: MovementSafetyPolicy.distanceRange,
            increment: 4,
            initial: parameters.distanceCounts,
            action: #selector(handleDistanceChanged)
        )
        configureStepper(
            durationStepper,
            range: MovementSafetyPolicy.durationMsRange,
            increment: 20,
            initial: parameters.durationMs,
            action: #selector(handleDurationChanged)
        )
        configureStepper(
            stepsStepper,
            range: MovementSafetyPolicy.stepsRange,
            increment: 2,
            initial: parameters.steps,
            action: #selector(handleStepsChanged)
        )

        let paramsRow1 = NSStackView(views: [
            makeStepperPair(label: countdownValueLabel, stepper: countdownStepper),
            makeStepperPair(label: distanceValueLabel, stepper: distanceStepper),
        ])
        paramsRow1.orientation = .horizontal
        paramsRow1.spacing = 24

        let paramsRow2 = NSStackView(views: [
            makeStepperPair(label: durationValueLabel, stepper: durationStepper),
            makeStepperPair(label: stepsValueLabel, stepper: stepsStepper),
        ])
        paramsRow2.orientation = .horizontal
        paramsRow2.spacing = 24

        configureActionButton(upButton, action: #selector(handleMoveUp), width: 120)
        configureActionButton(downButton, action: #selector(handleMoveDown), width: 120)
        configureActionButton(leftButton, action: #selector(handleMoveLeft), width: 120)
        configureActionButton(rightButton, action: #selector(handleMoveRight), width: 120)
        configureActionButton(cancelMoveButton, action: #selector(handleCancelMove), width: 130)

        let dpadTop = NSStackView(views: [upButton])
        dpadTop.orientation = .horizontal
        dpadTop.alignment = .centerY

        let dpadMiddle = NSStackView(views: [leftButton, cancelMoveButton, rightButton])
        dpadMiddle.orientation = .horizontal
        dpadMiddle.spacing = 10

        let dpadBottom = NSStackView(views: [downButton])
        dpadBottom.orientation = .horizontal
        dpadBottom.alignment = .centerY

        let dpadContainer = NSStackView(views: [dpadTop, dpadMiddle, dpadBottom])
        dpadContainer.orientation = .vertical
        dpadContainer.alignment = .centerX
        dpadContainer.spacing = 6

        moveStack.addArrangedSubview(safetyNote)
        moveStack.addArrangedSubview(paramsRow1)
        moveStack.addArrangedSubview(paramsRow2)
        moveStack.addArrangedSubview(dpadContainer)

        let moveBox = wrapInBox(title: "3. 上下左右小幅位移测试（需主动触发）", content: moveStack)

        // 4. Event & Error Log Box
        let scrollView = NSScrollView()
        scrollView.hasVerticalScroller = true
        scrollView.borderType = .bezelBorder
        scrollView.translatesAutoresizingMaskIntoConstraints = false

        logTextView.isEditable = false
        logTextView.isSelectable = true
        logTextView.font = .monospacedSystemFont(ofSize: 11, weight: .regular)
        logTextView.textContainerInset = NSSize(width: 6, height: 6)
        logTextView.autoresizingMask = [.width]
        scrollView.documentView = logTextView

        NSLayoutConstraint.activate([
            scrollView.heightAnchor.constraint(greaterThanOrEqualToConstant: 130),
        ])

        let logStack = makeSectionStack()
        logStack.addArrangedSubview(scrollView)
        scrollView.widthAnchor.constraint(equalTo: logStack.widthAnchor).isActive = true
        let logBox = wrapInBox(title: "4. 运行记录与具体错误日志", content: logStack)

        for box in [permBox, deviceBox, moveBox, logBox] {
            rootStack.addArrangedSubview(box)
            box.widthAnchor.constraint(equalTo: rootStack.widthAnchor, constant: -32).isActive = true
        }

        let containerView = NSView(frame: contentRect)
        containerView.addSubview(rootStack)
        NSLayoutConstraint.activate([
            rootStack.topAnchor.constraint(equalTo: containerView.topAnchor),
            rootStack.leadingAnchor.constraint(equalTo: containerView.leadingAnchor),
            rootStack.trailingAnchor.constraint(equalTo: containerView.trailingAnchor),
            rootStack.bottomAnchor.constraint(equalTo: containerView.bottomAnchor),
        ])

        win.contentView = containerView
        win.center()
        win.makeKeyAndOrderFront(nil)
        self.window = win
    }

    private func render(snapshot: ControllerSnapshot) {
        let perm = snapshot.permissions

        deviceIdentityLabel.stringValue =
            "实验设备名：\(VirtualMouseIdentity.productName)  |  型号：\(VirtualMouseIdentity.modelNumber)  |  VID:PID = \(String(format: "0x%04X:0x%04X", VirtualMouseIdentity.vendorID, VirtualMouseIdentity.productID))"
        launchContextLabel.stringValue =
            "运行身份：BundleID=\(perm.bundleIdentifier) (PID \(perm.pid)) · \(perm.launchContextSummary)"
        signingStatusLabel.stringValue =
            "签名与描述文件：\(perm.signingSummary) · embedded.provisionprofile=\(perm.hasEmbeddedProvisioningProfile ? "已嵌入" : "未嵌入")"
        entitlementStatusLabel.stringValue =
            "虚拟 HID Entitlement (\(PermissionSnapshot.virtualHIDEntitlementKey))：\(perm.hasVirtualHIDEntitlement ? "已具备" : "缺失") — \(perm.virtualHIDReadinessSummary)"
        accessibilityStatusLabel.stringValue =
            "辅助功能与事件权限：AXTrusted=\(perm.accessibilityTrusted ? "已授权" : "未授权") · PostEvent=\(perm.postEventPreflight ? "已授权" : "未授权") · IOHIDPost=\(perm.hidPostEventAccess.localizedLabel)"

        if perm.missingRequirements.isEmpty {
            missingSummaryLabel.stringValue = "前置条件检查：全部满足。"
        } else {
            missingSummaryLabel.stringValue = "待满足项：\n" + perm.missingRequirements.map { "• \($0)" }.joined(separator: "\n")
        }

        let refSuffix = snapshot.registrationInfo.map { " [\($0.deviceReferenceDescription)]" } ?? ""
        registrationStateLabel.stringValue = "设备状态：\(snapshot.phase.statusText)\(refSuffix)"
        actionSummaryLabel.stringValue = "最近操作：\(snapshot.lastActionMessage)"

        if let err = snapshot.lastErrorMessage, !err.isEmpty {
            errorBannerLabel.stringValue = "具体错误：\(err)"
            errorBannerLabel.textColor = .systemRed
        } else {
            errorBannerLabel.stringValue = "具体错误：无"
            errorBannerLabel.textColor = .secondaryLabelColor
        }

        // Update button enablement while keeping defensive guards inside ExperimentController
        let isRegistered = (snapshot.registrationInfo != nil)
        let isBusy = snapshot.phase.isBusyWithMovement
        let isTransitioning: Bool = {
            switch snapshot.phase {
            case .registering, .releasing: return true
            default: return false
            }
        }()

        registerButton.isEnabled = !isRegistered && !isTransitioning
        releaseButton.isEnabled = (isRegistered || isBusy) && !isTransitioning

        let canStartMove = (snapshot.phase == .readyIdle)
        upButton.isEnabled = canStartMove
        downButton.isEnabled = canStartMove
        leftButton.isEnabled = canStartMove
        rightButton.isEnabled = canStartMove
        cancelMoveButton.isEnabled = isBusy

        logTextView.string = snapshot.logLines.joined(separator: "\n")
        logTextView.scrollToEndOfDocument(nil)
    }

    private func updateParameterLabels() {
        countdownValueLabel.stringValue = "发送前倒计时：\(parameters.countdownSeconds) 秒 (1–10)"
        distanceValueLabel.stringValue = "单次总位移：\(parameters.distanceCounts) 计数 (4–120)"
        durationValueLabel.stringValue = "持续时间：\(parameters.durationMs) ms (50–1000)"
        stepsValueLabel.stringValue = "拆分步数：\(parameters.steps) 步 (1–40)"
    }

    // MARK: - Actions

    @objc private func handleRefreshPermissions() {
        controller.refreshPermissions()
    }

    @objc private func handleRequestAccessibility() {
        controller.requestAccessibilityPrompt()
    }

    @objc private func handleOpenAccessibilitySettings() {
        controller.openAccessibilitySettings()
    }

    @objc private func handleCopyDiagnostics() {
        let snap = controller.snapshot
        let report = DiagnosticFormatter.formatTextReport(
            permissions: snap.permissions,
            phaseStatus: snap.phase.statusText,
            lastError: snap.lastErrorMessage
        )
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(report, forType: .string)
    }

    @objc private func handleRegisterDevice() {
        Task { @MainActor in
            await controller.registerDevice()
        }
    }

    @objc private func handleReleaseDevice() {
        Task { @MainActor in
            await controller.stopAndReleaseDevice()
        }
    }

    @objc private func handleMoveUp() {
        controller.startDirectionalTest(direction: .up, parameters: parameters)
    }

    @objc private func handleMoveDown() {
        controller.startDirectionalTest(direction: .down, parameters: parameters)
    }

    @objc private func handleMoveLeft() {
        controller.startDirectionalTest(direction: .left, parameters: parameters)
    }

    @objc private func handleMoveRight() {
        controller.startDirectionalTest(direction: .right, parameters: parameters)
    }

    @objc private func handleCancelMove() {
        Task { @MainActor in
            await controller.cancelActiveMovement(reason: "点击界面停止/取消按钮")
        }
    }

    @objc private func handleCountdownChanged(_ sender: NSStepper) {
        parameters.countdownSeconds = sender.integerValue
        updateParameterLabels()
    }

    @objc private func handleDistanceChanged(_ sender: NSStepper) {
        parameters.distanceCounts = sender.integerValue
        updateParameterLabels()
    }

    @objc private func handleDurationChanged(_ sender: NSStepper) {
        parameters.durationMs = sender.integerValue
        updateParameterLabels()
    }

    @objc private func handleStepsChanged(_ sender: NSStepper) {
        parameters.steps = sender.integerValue
        updateParameterLabels()
    }

    // MARK: - Helpers

    private func makeSectionStack() -> NSStackView {
        let stack = NSStackView()
        stack.orientation = .vertical
        stack.alignment = .leading
        stack.spacing = 6
        stack.edgeInsets = NSEdgeInsets(top: 8, left: 10, bottom: 8, right: 10)
        stack.translatesAutoresizingMaskIntoConstraints = false
        return stack
    }

    private func wrapInBox(title: String, content: NSStackView) -> NSBox {
        let box = NSBox()
        box.title = title
        box.boxType = .primary
        box.translatesAutoresizingMaskIntoConstraints = false
        let wrapper = NSView()
        wrapper.translatesAutoresizingMaskIntoConstraints = false
        wrapper.addSubview(content)
        box.contentView = wrapper
        NSLayoutConstraint.activate([
            content.topAnchor.constraint(equalTo: wrapper.topAnchor),
            content.leadingAnchor.constraint(equalTo: wrapper.leadingAnchor),
            content.trailingAnchor.constraint(equalTo: wrapper.trailingAnchor),
            content.bottomAnchor.constraint(equalTo: wrapper.bottomAnchor),
        ])
        return box
    }

    private func configureSelectableLabel(
        _ label: NSTextField,
        font: NSFont = .systemFont(ofSize: 12),
        color: NSColor = .labelColor
    ) {
        label.font = font
        label.textColor = color
        label.isSelectable = true
        label.maximumNumberOfLines = 0
    }

    private func makeButton(_ title: String, action: Selector) -> NSButton {
        let button = NSButton(title: title, target: self, action: action)
        button.bezelStyle = .rounded
        button.controlSize = .small
        return button
    }

    private func configureActionButton(_ button: NSButton, action: Selector, width: CGFloat) {
        button.bezelStyle = .rounded
        button.target = self
        button.action = action
        button.translatesAutoresizingMaskIntoConstraints = false
        button.widthAnchor.constraint(equalToConstant: width).isActive = true
    }

    private func configureStepper(
        _ stepper: NSStepper,
        range: ClosedRange<Int>,
        increment: Double,
        initial: Int,
        action: Selector
    ) {
        stepper.minValue = Double(range.lowerBound)
        stepper.maxValue = Double(range.upperBound)
        stepper.increment = increment
        stepper.integerValue = initial
        stepper.valueWraps = false
        stepper.target = self
        stepper.action = action
    }

    private func makeStepperPair(label: NSTextField, stepper: NSStepper) -> NSStackView {
        label.font = .monospacedDigitSystemFont(ofSize: 12, weight: .regular)
        let row = NSStackView(views: [label, stepper])
        row.orientation = .horizontal
        row.spacing = 6
        return row
    }
}

enum DiagnosticFormatter {
    static func formatTextReport(
        permissions: PermissionSnapshot,
        phaseStatus: String,
        lastError: String?
    ) -> String {
        var lines: [String] = [
            "=== \(VirtualMouseIdentity.appDisplayName) 状态报告 ===",
            "虚拟设备名称: \(VirtualMouseIdentity.productName)",
            "厂商 / 型号: \(VirtualMouseIdentity.manufacturerName) / \(VirtualMouseIdentity.modelNumber)",
            "VID / PID: \(String(format: "0x%04X / 0x%04X", VirtualMouseIdentity.vendorID, VirtualMouseIdentity.productID))",
            "Bundle ID: \(permissions.bundleIdentifier)",
            "应用包模式: \(permissions.isBundledApp ? "是 (.app)" : "否 (裸二进制)")",
            "启动上下文: \(permissions.launchContextSummary)",
            "代码签名: \(permissions.signingSummary)",
            "嵌入描述文件 (embedded.provisionprofile): \(permissions.hasEmbeddedProvisioningProfile ? "是" : "否")",
            "受限权限 (\(PermissionSnapshot.virtualHIDEntitlementKey)): \(permissions.hasVirtualHIDEntitlement ? "已具备" : "缺失")",
            "辅助功能 (AXIsProcessTrusted): \(permissions.accessibilityTrusted ? "已授权" : "未授权")",
            "事件发送预检 (CGPreflightPostEventAccess): \(permissions.postEventPreflight ? "已授权" : "未授权")",
            "IOHID PostEvent 状态: \(permissions.hidPostEventAccess.localizedLabel)",
            "IOHID ListenEvent 状态: \(permissions.hidListenEventAccess.localizedLabel)",
            "当前设备状态: \(phaseStatus)",
            "最近错误: \(lastError ?? "无")",
        ]
        if !permissions.missingRequirements.isEmpty {
            lines.append("仍需满足项:")
            for req in permissions.missingRequirements {
                lines.append("  - \(req)")
            }
        }
        return lines.joined(separator: "\n")
    }
}
