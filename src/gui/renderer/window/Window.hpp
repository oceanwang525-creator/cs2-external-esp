#pragma once

#include <d3d11.h>
#include <dwmapi.h>
#include <imgui/backends/imgui_impl_dx11.h>
#include <imgui/backends/imgui_impl_win32.h>

#pragma comment(lib, "dwmapi.lib")
#pragma comment(lib, "d3d11.lib")

enum class WindowAffinity {
	Disabled,
	Black,
	Invisible,
};

class Window {
public:
	static bool CreateDevice();
	static void DestroyDevice();

	static bool SpawnWindow(HWND owner = nullptr);
	static void DespawnWindow();
	static void SetOwner(HWND owner);

	static bool CreateImGui();
	static void DestroyImGui();

	static void StartRender();
	static void EndRender();

	static bool vsync;
	inline static bool layered_bitmap = false;
	inline static bool layered_transparency_valid = false;
	inline static bool layered_partial_valid = false;
	inline static bool safe_window = false;
	static HWND hwnd;
	static HWND viewport;
	static WNDCLASSEX wc;

	static bool IsWindowInForeground(HWND window) { return GetForegroundWindow() == window; }
	static bool BringToForeground(HWND window) { return SetForegroundWindow(window); }

	static void SetTopMost(HWND window, bool up_down = true);
	static void SetClickthrough(HWND window, bool clickthrough = true);
	static void SetVisible(bool visible);
	static void RequestFullFrame();
	inline static bool visibility_requested = true;
	inline static bool frame_ready = false;
	inline static bool force_full_update = true;
	static void SetBounds(HWND window, RECT bounds);
	static bool SetAffinity(HWND window, WindowAffinity afi);
	static void SetForeground(HWND window);
	static void SetVSync(bool enable = false);
	static void SetParent(HWND window, HWND parent);

	static ID3D11Device* device;
	static ID3D11DeviceContext* device_context;
	static IDXGISwapChain* swap_chain;
	static ID3D11RenderTargetView* render_targetview;

	inline static RECT bounds;
	inline static bool renderMenu = false;
	inline static bool shouldRun = true;

};
