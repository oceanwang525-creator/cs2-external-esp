#include "Renderer.hpp"
#include "window/Window.hpp"

#include "core/engine/Engine.hpp"
#include "gui/frontend/esp/Esp.hpp"
#include "gui/frontend/menu/Menu.hpp"
#include "gui/frontend/overlays/Overlays.hpp"
#include "core/scripting/Scripting.hpp"
#include "gui/frontend/theme/Theme.hpp"
#include <fstream>
#include <filesystem>
#include <cstdlib>

bool Renderer::Init() {
    return GetInstance().InitImpl();
}

void Renderer::Thread() {
    return GetInstance().ThreadImpl();
}

void Renderer::Destroy() {
    return GetInstance().DestroyImpl();
}   

bool Renderer::IsOpen() {
    return GetInstance().isOpen;
}

bool Renderer::IsFocused() {
    return GetInstance().isFocused.load();
}

bool Renderer::InitImpl() {
    const HWND owner = Engine::GetProcess()->hwnd_;
    if (!Window::SpawnWindow(owner)) {
        LOGF(WARNING, "Overlay creation failed; retrying in compatibility window mode");
        if (Window::hwnd)
            Window::DespawnWindow();
        SetEnvironmentVariableA("CS2_HOST_SAFE_WINDOW", "1");
        if (!Window::SpawnWindow(nullptr)) {
            LOGF(FATAL, "Failed to create window");
            return false;
        }
    }

    if (!Window::CreateDevice()) {
        LOGF(FATAL, "Failed to create device");
        return false;
    }

    if (!Window::CreateImGui()) {
        LOGF(FATAL, "Failed to create ImGui");
        return false;
    }

    Menu::Init();
    Esp::Init();
    Overlays::Init();
    scripting::Scripting::Get().Init();

    // Focus the game
    SetForegroundWindow(Engine::GetProcess()->hwnd_);

    if (cfg::settings::streamproof)
        Window::SetAffinity(Window::hwnd, WindowAffinity::Invisible);

    if (cfg::settings::vsync)
        Window::vsync = true;

    // We want the main thread to call render
    // And lock it
    // std::thread(Thread).detach();

    LOGF(INFO, "Successfully initialized renderer...");
    return true;
}

void Renderer::DestroyImpl() {
    isRunning = false; // Prepare to stop thread loop
    LOGF(VERBOSE, "Successfully programed renderer destruction...");
}

void Renderer::ThreadImpl() {
    while (isRunning) {
        ReadNativeControl();
        HandleWindowOrder();
        if (!isRunning)
            break;
        HandleState();
        if (!isRunning)
            break;
        Render();
		if (!Window::shouldRun)
		{
			isRunning = false;
			break;
		}
    }

    // Once exited, destroy everything
    Window::DestroyImGui();
    Window::DestroyDevice();
    Window::DespawnWindow();
}

void Renderer::Render() {
    theme::ThemeManager::Get().FlushPending();

    Window::StartRender();

    Esp::Render();
    Overlays::Render();

    Menu::RenderStartupHelp();
    if (isOpen) Menu::Render();

    Window::EndRender();
}

bool Renderer::HandleState() {
    isRunning = Window::shouldRun; // From the window event handler
    scripting::Scripting::Get().Update();

    static bool was_holding = false;

    bool pressed_insert = (GetAsyncKeyState(VK_INSERT) & 0x8000);
    // Native input avoids Wine losing modifier state when focus crosses apps.
    bool pressed_rshift = !nativeControl.IsActive(GetTickCount64())
        && (GetAsyncKeyState(VK_RSHIFT) & 0x8000);

    bool pressed_end = (GetAsyncKeyState(VK_END) & 0x8000);

    bool native_toggle = nativeControl.TakeToggle();
    bool should_toggle = native_toggle || (isFocused && !was_holding && (pressed_insert || pressed_rshift));
    pressed_end = isFocused && pressed_end;

    if (should_toggle || pressed_end) { // Toggle when pressing end to trigger the config save :v
        this->isOpen = !isOpen;

        // Release cursor when opening the menu
        // Sometimes flashes the render as its handling the window order
        if (this->isOpen)
            SetForegroundWindow(Window::hwnd);
        else
            SetForegroundWindow(Engine::GetProcess()->hwnd_);

        if (this->isOpen)
            Window::SetVisible(true);
        Window::SetClickthrough(Window::hwnd, !this->isOpen);
        LOGF(INFO, "Host menu {}", this->isOpen ? "opened" : "closed");

        // Not the best way, but wont bother the user
        // As far as i know, no one has complained about the config saving system :D
        std::thread(Config::Write).detach(); // Not needed, but just in case
    }

    if (pressed_end)
        this->isRunning = false;

    was_holding = pressed_insert || pressed_rshift;
    return should_toggle;
}

void Renderer::ReadNativeControl() {
    static std::uint64_t lastRead = 0;
    const auto now = GetTickCount64();
    if (now - lastRead < 25)
        return;
    lastRead = now;
    wchar_t path[32768]{};
    const auto length = GetEnvironmentVariableW(L"CS2_HOST_CONTROL", path, 32768);
    if (!length || length >= 32768)
        return;
    std::ifstream file{ std::filesystem::path(path) };
    std::string line;
    if (std::getline(file, line))
        nativeControl.Update(line, now);
}

bool Renderer::HandleWindowOrder() {
    auto p = Engine::GetProcess();

    if (!p)
        return false;

    // The menu must remain visible even while Wine temporarily reports the
    // game HWND as hidden during a fullscreen transition.
    if (isOpen) {
        isFocused = true;
        Window::SetVisible(true);
        return true;
    }

    // Fullscreen transitions can replace the game HWND without exiting CS2.
    if ((!IsWindow(p->hwnd_) || !IsWindowVisible(p->hwnd_)) && !p->UpdateHWND()) {
        Window::SetVisible(false);
        isFocused = false;
        DWORD exitCode = 0;
        if (GetExitCodeProcess(p->handle_, &exitCode) && exitCode != STILL_ACTIVE)
            isRunning = false;
        return false;
    }
    static HWND attached_window = nullptr;
    if (p->hwnd_ != attached_window) {
        Window::SetOwner(p->hwnd_);
        attached_window = p->hwnd_;
    }

    auto foreground = GetForegroundWindow();
    DWORD foregroundPid = 0;
    GetWindowThreadProcessId(foreground, &foregroundPid);
    bool focused = foreground == Window::hwnd || foregroundPid == p->pid_;
    if (nativeControl.IsActive(GetTickCount64()))
        focused = nativeControl.focused;
    // Wine briefly clears its foreground HWND during fullscreen and activation.
    else if (!foreground)
        focused = isFocused;
    isFocused = focused && !IsIconic(p->hwnd_);
    static ULONGLONG last_focus_log = 0;
    const auto focus_now = GetTickCount64();
    if (focus_now - last_focus_log >= 5000) {
        last_focus_log = focus_now;
        LOGF(INFO, "Overlay focus: foreground={} pid={} game={} gameVisible={} gameIconic={} nativeActive={} nativeFocused={} result={} overlayVisible={}",
            (uintptr_t)foreground, foregroundPid, (uintptr_t)p->hwnd_,
            IsWindowVisible(p->hwnd_) ? 1 : 0, IsIconic(p->hwnd_) ? 1 : 0,
            nativeControl.IsActive(focus_now) ? 1 : 0, nativeControl.focused ? 1 : 0,
            isFocused ? 1 : 0, IsWindowVisible(Window::hwnd) ? 1 : 0);
    }

    RECT client_rect;
    if (!GetClientRect(p->hwnd_, &client_rect))
        return false;

    POINT top_left = { client_rect.left, client_rect.top };
    POINT bottom_right = { client_rect.right, client_rect.bottom };

    if (!ClientToScreen(p->hwnd_, &top_left) || !ClientToScreen(p->hwnd_, &bottom_right))
        return false;

    RECT screen_rect = { top_left.x, top_left.y, bottom_right.x, bottom_right.y };
    if (screen_rect.right <= screen_rect.left || screen_rect.bottom <= screen_rect.top)
        return false;
    static RECT last_rect{};
    static RECT candidate_rect{};
    static ULONGLONG candidate_since = 0;
    static bool initialized = false;
    const auto close_enough = [](const RECT& a, const RECT& b) {
        return std::abs(a.left - b.left) <= 2 && std::abs(a.top - b.top) <= 2
            && std::abs(a.right - b.right) <= 2 && std::abs(a.bottom - b.bottom) <= 2;
    };

    if (initialized && close_enough(screen_rect, last_rect)) {
        candidate_since = 0;
        Window::SetVisible(isFocused);
        return true;
    }

    const auto now = GetTickCount64();
    if (!initialized || !close_enough(screen_rect, candidate_rect)) {
        candidate_rect = screen_rect;
        candidate_since = now;
    }
    // Fullscreen and borderless transitions report intermediate rectangles for
    // a few frames. Wait for the client area to settle before moving the
    // overlay; every extra SetWindowPos on Wine increments the native window
    // level and forces the compositor to reorder the window.
    if (!initialized || now - candidate_since < 80) {
        Window::SetVisible(isFocused);
        return true;
    }

    SetWindowPos(
        Window::hwnd,
        nullptr,
        screen_rect.left,
        screen_rect.top,
        screen_rect.right - screen_rect.left,
        screen_rect.bottom - screen_rect.top,
        SWP_NOZORDER | SWP_NOACTIVATE | SWP_NOOWNERZORDER | SWP_NOREDRAW
    );

    last_rect = screen_rect;
    candidate_since = 0;
    initialized = true;
    Window::RequestFullFrame();
    LOGF(INFO, "Overlay geometry updated: {}x{} at {},{}", screen_rect.right - screen_rect.left,
        screen_rect.bottom - screen_rect.top, screen_rect.left, screen_rect.top);
    Window::SetVisible(isFocused);

    return true;
}
