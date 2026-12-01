#include "Window.hpp"
#include "gui/renderer/OverlayDamage.hpp"
#include <cstring>
#include <cmath>
#include <climits>
#include <chrono>
#include <algorithm>

ID3D11Device* Window::device = nullptr;
ID3D11DeviceContext* Window::device_context = nullptr;
IDXGISwapChain* Window::swap_chain = nullptr;
ID3D11RenderTargetView* Window::render_targetview = nullptr;

bool Window::vsync = false;
HWND Window::hwnd = nullptr;
HWND Window::viewport = nullptr;
WNDCLASSEX Window::wc = { };

extern LRESULT CALLBACK window_procedure(HWND window, UINT msg, WPARAM wParam, LPARAM lParam);

namespace
{
	ID3D11Texture2D* layered_target = nullptr;
	ID3D11Texture2D* layered_readback = nullptr;
	ID3D11Texture2D* layered_dirty_readback = nullptr;
	HDC layered_dc = nullptr;
	HBITMAP layered_dib = nullptr;
	HGDIOBJ layered_previous_bitmap = nullptr;
	void* layered_pixels = nullptr;
	UINT layered_width = 0;
	UINT layered_height = 0;
	UINT dirty_readback_width = 0;
	UINT dirty_readback_height = 0;
	overlay_damage::Rect last_damage{};
	bool has_last_damage = false;
	std::chrono::steady_clock::time_point frame_started{};

	void DestroyLayeredSurface()
	{
		if (Window::device_context)
			Window::device_context->OMSetRenderTargets(0, nullptr, nullptr);
		if (Window::render_targetview)
		{
			Window::render_targetview->Release();
			Window::render_targetview = nullptr;
		}
		if (layered_target) layered_target->Release();
		if (layered_readback) layered_readback->Release();
		if (layered_dirty_readback) layered_dirty_readback->Release();
		if (layered_previous_bitmap && layered_dc) SelectObject(layered_dc, layered_previous_bitmap);
		if (layered_dib) DeleteObject(layered_dib);
		if (layered_dc) DeleteDC(layered_dc);
		layered_target = nullptr;
		layered_readback = nullptr;
		layered_dirty_readback = nullptr;
		layered_dc = nullptr;
		layered_dib = nullptr;
		layered_previous_bitmap = nullptr;
		layered_pixels = nullptr;
		layered_width = layered_height = 0;
		dirty_readback_width = dirty_readback_height = 0;
		last_damage = {};
		has_last_damage = false;
	}

	bool CreateLayeredSurface(UINT width, UINT height)
	{
		if (width == layered_width && height == layered_height)
			return true;
		DestroyLayeredSurface();
		D3D11_TEXTURE2D_DESC texture{};
		texture.Width = width;
		texture.Height = height;
		texture.MipLevels = 1;
		texture.ArraySize = 1;
		texture.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
		texture.SampleDesc.Count = 1;
		texture.Usage = D3D11_USAGE_DEFAULT;
		texture.BindFlags = D3D11_BIND_RENDER_TARGET;
		if (FAILED(Window::device->CreateTexture2D(&texture, nullptr, &layered_target))
			|| FAILED(Window::device->CreateRenderTargetView(layered_target, nullptr, &Window::render_targetview)))
		{
			DestroyLayeredSurface();
			return false;
		}
		texture.Usage = D3D11_USAGE_STAGING;
		texture.BindFlags = 0;
		texture.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
		if (FAILED(Window::device->CreateTexture2D(&texture, nullptr, &layered_readback)))
		{
			DestroyLayeredSurface();
			return false;
		}
		BITMAPINFO bitmap{};
		bitmap.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
		bitmap.bmiHeader.biWidth = static_cast<LONG>(width);
		bitmap.bmiHeader.biHeight = -static_cast<LONG>(height);
		bitmap.bmiHeader.biPlanes = 1;
		bitmap.bmiHeader.biBitCount = 32;
		bitmap.bmiHeader.biCompression = BI_RGB;
		layered_dc = CreateCompatibleDC(nullptr);
		layered_dib = CreateDIBSection(layered_dc, &bitmap, DIB_RGB_COLORS, &layered_pixels, nullptr, 0);
		if (!layered_dc || !layered_dib || !layered_pixels)
		{
			DestroyLayeredSurface();
			return false;
		}
		layered_previous_bitmap = SelectObject(layered_dc, layered_dib);
		if (!layered_previous_bitmap || layered_previous_bitmap == HGDI_ERROR)
		{
			layered_previous_bitmap = nullptr;
			DestroyLayeredSurface();
			return false;
		}
		layered_width = width;
		layered_height = height;
		std::memset(layered_pixels, 0, static_cast<size_t>(width) * height * 4);
		Window::force_full_update = true;
		return true;
	}

	bool CreateDirtyReadback(UINT width, UINT height)
	{
		if (width == 0 || height == 0)
			return false;
		if (layered_dirty_readback && dirty_readback_width >= width && dirty_readback_height >= height)
			return true;

		if (layered_dirty_readback)
		{
			layered_dirty_readback->Release();
			layered_dirty_readback = nullptr;
		}

		// Round the staging area up so small ESP movements do not recreate it
		// every frame. The mapped region is still limited to the dirty rectangle.
		width = ((width + 63) / 64) * 64;
		height = ((height + 63) / 64) * 64;
		D3D11_TEXTURE2D_DESC texture{};
		texture.Width = width;
		texture.Height = height;
		texture.MipLevels = 1;
		texture.ArraySize = 1;
		texture.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
		texture.SampleDesc.Count = 1;
		texture.Usage = D3D11_USAGE_STAGING;
		texture.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
		if (FAILED(Window::device->CreateTexture2D(&texture, nullptr, &layered_dirty_readback)))
		{
			layered_dirty_readback = nullptr;
			dirty_readback_width = dirty_readback_height = 0;
			return false;
		}
		dirty_readback_width = width;
		dirty_readback_height = height;
		return true;
	}

	bool UpdateLayeredRegion(const overlay_damage::Rect& damage, bool full)
	{
		if (full)
		{
			Window::device_context->CopyResource(layered_readback, layered_target);
			D3D11_MAPPED_SUBRESOURCE mapped{};
			if (FAILED(Window::device_context->Map(layered_readback, 0, D3D11_MAP_READ, 0, &mapped)))
				return false;
			const size_t row_bytes = static_cast<size_t>(layered_width) * 4;
			for (UINT row = 0; row < layered_height; ++row)
				std::memcpy(static_cast<unsigned char*>(layered_pixels) + row * row_bytes,
					static_cast<const unsigned char*>(mapped.pData) + row * mapped.RowPitch, row_bytes);
			Window::device_context->Unmap(layered_readback, 0);
		}
		else
		{
			const UINT width = static_cast<UINT>(damage.Width());
			const UINT height = static_cast<UINT>(damage.Height());
			if (!CreateDirtyReadback(width, height))
				return false;
			D3D11_BOX source_box{
				static_cast<UINT>(damage.left),
				static_cast<UINT>(damage.top),
				0,
				static_cast<UINT>(damage.right),
				static_cast<UINT>(damage.bottom),
				1
			};
			Window::device_context->CopySubresourceRegion(
				layered_dirty_readback, 0, 0, 0, 0, layered_target, 0, &source_box);
			D3D11_MAPPED_SUBRESOURCE mapped{};
			if (FAILED(Window::device_context->Map(layered_dirty_readback, 0, D3D11_MAP_READ, 0, &mapped)))
				return false;
			const size_t row_bytes = static_cast<size_t>(width) * 4;
			for (UINT row = 0; row < height; ++row)
				std::memcpy(
					static_cast<unsigned char*>(layered_pixels)
						+ (damage.top + row) * static_cast<size_t>(layered_width) * 4
						+ damage.left * 4,
					static_cast<const unsigned char*>(mapped.pData) + row * mapped.RowPitch,
					row_bytes);
			Window::device_context->Unmap(layered_dirty_readback, 0);
		}

		BLENDFUNCTION blend{ AC_SRC_OVER, 0, 255, AC_SRC_ALPHA };
		UPDATELAYEREDWINDOWINFO info{};
		info.cbSize = sizeof(info);
		info.hdcSrc = layered_dc;
		info.pblend = &blend;
		info.dwFlags = ULW_ALPHA;
		// Do not pass pptDst/psize here. Wine clears SWP_NOMOVE/SWP_NOSIZE
		// whenever those fields are present, even when the values are
		// unchanged. The renderer positions the window separately, so omitting
		// them avoids a native window reorder on every single frame.
		RECT dirty{ damage.left, damage.top, damage.right, damage.bottom };
		if (!full)
			info.prcDirty = &dirty;
		if (!UpdateLayeredWindowIndirect(Window::hwnd, &info))
			return false;

		if (!full)
			Window::layered_partial_valid = true;
		Window::frame_ready = true;
		Window::SetVisible(Window::visibility_requested);
		return true;
	}

	bool GetDrawDamage(int width, int height, overlay_damage::Rect& damage)
	{
		const ImDrawData* draw = ImGui::GetDrawData();
		if (!draw || draw->CmdListsCount <= 0)
			return false;

		float min_x = static_cast<float>(INT_MAX);
		float min_y = static_cast<float>(INT_MAX);
		float max_x = static_cast<float>(INT_MIN);
		float max_y = static_cast<float>(INT_MIN);
		bool any = false;
		for (int list_index = 0; list_index < draw->CmdListsCount; ++list_index)
		{
			const ImDrawList* list = draw->CmdLists[list_index];
			for (const ImDrawVert& vertex : list->VtxBuffer)
			{
				if (!std::isfinite(vertex.pos.x) || !std::isfinite(vertex.pos.y))
					continue;
				min_x = std::min(min_x, vertex.pos.x);
				min_y = std::min(min_y, vertex.pos.y);
				max_x = std::max(max_x, vertex.pos.x);
				max_y = std::max(max_y, vertex.pos.y);
				any = true;
			}
		}
		if (!any || max_x < 0.f || max_y < 0.f || min_x > static_cast<float>(width) || min_y > static_cast<float>(height))
			return false;

		const auto clamp_x = [width](float value) {
			return std::max(-4.f, std::min(value, static_cast<float>(width) + 4.f));
		};
		const auto clamp_y = [height](float value) {
			return std::max(-4.f, std::min(value, static_cast<float>(height) + 4.f));
		};
		overlay_damage::Rect bounds{
			static_cast<int>(std::floor(clamp_x(min_x))),
			static_cast<int>(std::floor(clamp_y(min_y))),
			static_cast<int>(std::ceil(clamp_x(max_x))) + 1,
			static_cast<int>(std::ceil(clamp_y(max_y))) + 1
		};
		damage = overlay_damage::Clamp(bounds, width, height, 2);
		return !damage.Empty();
	}

	bool PresentLayeredFrame()
	{
		const int width = static_cast<int>(layered_width);
		const int height = static_cast<int>(layered_height);
		const bool first_frame = !Window::frame_ready;
		overlay_damage::Rect current{};
		const bool has_current = GetDrawDamage(width, height, current);

		bool full = Window::force_full_update || !Window::frame_ready;
		overlay_damage::Rect damage{};
		if (full)
		{
			damage = has_current ? current : overlay_damage::Rect{ 0, 0, width, height };
		}
		else
		{
			damage = overlay_damage::Union(has_last_damage ? last_damage : overlay_damage::Rect{}, has_current ? current : overlay_damage::Rect{});
			if (damage.Empty())
			{
				Window::SetVisible(Window::visibility_requested);
				return true;
			}
			full = overlay_damage::FullScreenIsCheaper(damage, width, height);
		}

		if (!UpdateLayeredRegion(damage, full))
		{
			// A partial update should never leave stale pixels behind. Retry with
			// the complete surface before reporting a rendering failure.
			if (full || !UpdateLayeredRegion({}, true))
				return false;
			damage = { 0, 0, width, height };
			full = true;
		}

		if (first_frame)
		{
			size_t transparent = 0;
			const auto* pixels = static_cast<const unsigned char*>(layered_pixels);
			const size_t count = static_cast<size_t>(layered_width) * layered_height;
			for (size_t i = 0; i < count; ++i)
				transparent += pixels[i * 4 + 3] == 0;
			Window::layered_transparency_valid = transparent > 0 && transparent < count;
			LOGF(INFO, "Host layered drawing active: {}x{}, {} transparent pixels of {}", layered_width, layered_height, transparent, count);
		}
		Window::frame_ready = true;
		Window::force_full_update = false;
		has_last_damage = has_current;
		last_damage = has_current ? current : overlay_damage::Rect{};
		return true;
	}
}

bool Window::CreateDevice()
{
	if (layered_bitmap)
	{
		const D3D_FEATURE_LEVEL levels[] = { D3D_FEATURE_LEVEL_11_0, D3D_FEATURE_LEVEL_10_0 };
		D3D_FEATURE_LEVEL selected{};
		HRESULT result = D3D11CreateDevice(nullptr, D3D_DRIVER_TYPE_HARDWARE, nullptr,
			D3D11_CREATE_DEVICE_BGRA_SUPPORT, levels, 2, D3D11_SDK_VERSION, &device, &selected, &device_context);
		if (FAILED(result))
			result = D3D11CreateDevice(nullptr, D3D_DRIVER_TYPE_WARP, nullptr,
				D3D11_CREATE_DEVICE_BGRA_SUPPORT, levels, 2, D3D11_SDK_VERSION, &device, &selected, &device_context);
		if (FAILED(result))
		{
			LOGF(FATAL, "Could not create the Host layered drawing device (HRESULT {})", static_cast<unsigned long>(result));
			return false;
		}
		return true;
	}
	// First we setup our swap chain, this basically just holds a bunch of descriptors for the swap chain.
	DXGI_SWAP_CHAIN_DESC sd;
	ZeroMemory(&sd, sizeof(sd));

	sd.BufferCount = 2;
	sd.BufferDesc.Width = 0;
	sd.BufferDesc.Height = 0;
	//sd.BufferDesc.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
	sd.BufferDesc.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
	sd.BufferDesc.RefreshRate.Numerator = 0;
	sd.BufferDesc.RefreshRate.Denominator = 1;
	sd.Flags = DXGI_SWAP_CHAIN_FLAG_ALLOW_MODE_SWITCH;
	sd.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
	sd.OutputWindow = hwnd;
	sd.SampleDesc.Count = 1;
	sd.SampleDesc.Quality = 0;
	sd.Windowed = TRUE;
	sd.SwapEffect = DXGI_SWAP_EFFECT_DISCARD;

	D3D_FEATURE_LEVEL featureLevel;
	const D3D_FEATURE_LEVEL featureLevelArray[2] = { D3D_FEATURE_LEVEL_11_0, D3D_FEATURE_LEVEL_10_0, };

	// create device and swap chain
	HRESULT result = D3D11CreateDeviceAndSwapChain(
		nullptr,
		D3D_DRIVER_TYPE_HARDWARE,
		nullptr,
		0U,
		featureLevelArray,
		2,
		D3D11_SDK_VERSION,
		&sd,
		&swap_chain,
		&device,
		&featureLevel,
		&device_context);

	// if the hardware isn't supported create with WARP (basically just a different renderer)
	if (result == DXGI_ERROR_UNSUPPORTED) {
		result = D3D11CreateDeviceAndSwapChain(
			nullptr,
			D3D_DRIVER_TYPE_WARP,
			nullptr,
			0U,
			featureLevelArray,
			2, D3D11_SDK_VERSION,
			&sd,
			&swap_chain,
			&device,
			&featureLevel,
			&device_context);

		LOGF(FATAL, "DXGI_ERROR | Created with D3D_DRIVER_TYPE_WARP");
	}

	if (result != S_OK) {
		LOGF(FATAL, "Device Not Okay");
		return false;
	}

	ID3D11Texture2D* back_buffer{ nullptr };
	swap_chain->GetBuffer(0U, IID_PPV_ARGS(&back_buffer));

	if (back_buffer)
	{
		device->CreateRenderTargetView(back_buffer, nullptr, &render_targetview);
		back_buffer->Release();

		LOGF(VERBOSE, "Created Device");
		return true;
	}

	LOGF(FATAL, "Failed to Create Device");
	return false;
}

void Window::DestroyDevice()
{
	if (layered_bitmap)
	{
		DestroyLayeredSurface();
		if (device_context) device_context->Release();
		if (device) device->Release();
		device_context = nullptr;
		device = nullptr;
		return;
	}
	if (device)
	{
		device->Release();
		device_context->Release();
		swap_chain->Release();
		render_targetview->Release();

		device = nullptr; // If not might cause a crash due to dangling pointers

		LOGF(VERBOSE, "Released Device");
	}
	else
		LOGF(WARNING, "Device Not Found to destroy.");
}

bool Window::SpawnWindow(HWND owner)
{
	frame_ready = false;
	layered_partial_valid = false;
	visibility_requested = true;
	char safe_mode[2]{};
	safe_window = GetEnvironmentVariableA("CS2_HOST_SAFE_WINDOW", safe_mode, sizeof(safe_mode)) == 1
		&& safe_mode[0] == '1';
	char requested[2]{};
	layered_bitmap = GetProcAddress(GetModuleHandleA("ntdll.dll"), "wine_get_version") != nullptr
		|| (GetEnvironmentVariableA("CS2_LAYERED_BITMAP", requested, sizeof(requested)) == 1 && requested[0] == '1');
	ImGui_ImplWin32_EnableDpiAwareness();
	wc.cbSize = sizeof(wc);
	//wc.style = CS_CLASSDC;
	wc.style = 0;
	wc.hInstance = GetModuleHandle(0);
	wc.lpszClassName = "wa";
	wc.lpfnWndProc = window_procedure;
	//wc.cbClsExtra = 0;
	//wc.cbWndExtra = 0;

	//wc.hIcon = 0;
	//wc.hIconSm = 0;
	//wc.hCursor = 0;
	//wc.hbrBackground = 0;
	//wc.lpszMenuName = 0;

	// register our class
	RegisterClassEx(&wc);

	int width = GetSystemMetrics(SM_CXSCREEN);
	int height = GetSystemMetrics(SM_CYSCREEN);

	hwnd = CreateWindowEx(
		WS_EX_TRANSPARENT | WS_EX_LAYERED | WS_EX_TOOLWINDOW
			| ((owner && !safe_window) ? 0 : WS_EX_TOPMOST),
		"wa",
		"wa",
		WS_POPUP | (layered_bitmap ? 0 : WS_VISIBLE),
		0, 0, width, height,
		(owner && !safe_window) ? owner : nullptr,
		NULL,
		wc.hInstance,
		NULL
	);

	if (hwnd == NULL) {
		LOGF(FATAL, "Failed to create Window");
		return false;
	}
	
	if (!layered_bitmap && !SetLayeredWindowAttributes(hwnd, RGB(0, 0, 0), BYTE(255), LWA_ALPHA)) {
		LOGF(FATAL, "Failed to set layered window attributes");
		return false;
	}

	MARGINS margins = { -1 };
	if (!layered_bitmap)
		DwmExtendFrameIntoClientArea(hwnd, &margins);

	// show + update window
	if (!layered_bitmap)
	{
		ShowWindow(hwnd, SW_SHOW);
		UpdateWindow(hwnd);
		SetForeground(hwnd);
	}

	LOGF(VERBOSE, "Window Created with HWND {} dimensions {}w {}h", (uintptr_t)hwnd, width, height);
	return true;
}

void Window::SetOwner(HWND owner)
{
	if (safe_window || !hwnd || !owner || owner == hwnd)
		return;
	const auto current = reinterpret_cast<HWND>(GetWindowLongPtrW(hwnd, GWLP_HWNDPARENT));
	if (current == owner)
		return;
	const LONG_PTR ex_style = GetWindowLongPtrW(hwnd, GWL_EXSTYLE);
	if (ex_style & WS_EX_TOPMOST)
		SetWindowLongPtrW(hwnd, GWL_EXSTYLE, ex_style & ~WS_EX_TOPMOST);
	SetLastError(0);
	if (!SetWindowLongPtrW(hwnd, GWLP_HWNDPARENT, reinterpret_cast<LONG_PTR>(owner))
		&& GetLastError() != 0)
	{
		LOGF(WARNING, "Could not attach the overlay to the game window (Windows error {})", GetLastError());
		return;
	}
	// Owned windows are ordered above their owner. Do not use HWND_TOPMOST:
	// the YYB Wine topmost patch increments the native window level on every
	// reorder and causes the fullscreen flashing.
	SetWindowPos(hwnd, HWND_TOP, 0, 0, 0, 0, SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_NOOWNERZORDER);
	LOGF(INFO, "Overlay attached to game window {}", (uintptr_t)owner);
}

void Window::DespawnWindow()
{
	DestroyWindow(hwnd);
	UnregisterClass(wc.lpszClassName, wc.hInstance);
	LOGF(VERBOSE, "Window Despawned");
}

bool Window::CreateImGui()
{
	ImGui::CreateContext();
	ImGui::StyleColorsDark();

	// Set the ImGui IO to the Win32 window
	ImGuiIO& io = ImGui::GetIO(); (void)io;
	io.IniFilename = nullptr;
	io.ConfigFlags |= ImGuiConfigFlags_NavEnableKeyboard;
	//io.ConfigFlags |= ImGuiConfigFlags_ViewportsEnable;
	
	io.IniFilename = nullptr; // Disable saving to .ini file

	io.ConfigViewportsNoTaskBarIcon = true; // Disable showing in taskbar completely
	io.ConfigViewportsNoAutoMerge = true;

	// Initialize ImGui for the Win32 library
	if (!ImGui_ImplWin32_Init(hwnd)) {
		LOGF(FATAL, "Failed ImGui_ImplWin32_Init");
		return false;
	}

	// Initialize ImGui for DirectX 11.
	if (!ImGui_ImplDX11_Init(device, device_context)) {
		LOGF(FATAL, "Failed ImGui_ImplDX11_Init");
		return false;
	}

	LOGF(VERBOSE, "ImGui Initialized");
	return true;
}

void Window::DestroyImGui()
{
	// Cleanup ImGui by shutting down DirectX11, the Win32 Platform and Destroying the ImGui context.
	ImGui_ImplDX11_Shutdown();
	ImGui_ImplWin32_Shutdown();
	ImGui::DestroyContext();

	LOGF(VERBOSE, "Imgui Destroyed");
}

void Window::StartRender()
{
	frame_started = std::chrono::steady_clock::now();
	// handle windows messages
	MSG msg;
	while (PeekMessage(&msg, nullptr, 0U, 0U, PM_REMOVE)) {
		TranslateMessage(&msg);
		DispatchMessage(&msg);

		if (msg.message == WM_QUIT)
			shouldRun = false;
	}

	// begin a new frame
	ImGui_ImplDX11_NewFrame();
	ImGui_ImplWin32_NewFrame();
	ImGui::NewFrame();
}

void Window::EndRender()
{
	// Render ImGui
	ImGui::Render();
	if (layered_bitmap)
	{
		RECT client{};
		if (!GetClientRect(hwnd, &client) || client.right <= 0 || client.bottom <= 0)
			return;
		if (!CreateLayeredSurface(static_cast<UINT>(client.right), static_cast<UINT>(client.bottom)))
		{
			LOGF(FATAL, "Could not allocate the Host layered drawing surface");
			shouldRun = false;
			return;
		}
	}

	// Make a color that's clear / transparent
	float color[4]{ 0, 0, 0, 0 };

	// Set the render target and then clear it
	device_context->OMSetRenderTargets(1, &render_targetview, nullptr);
	device_context->ClearRenderTargetView(render_targetview, color);

	// Render ImGui draw data.
	ImGui_ImplDX11_RenderDrawData(ImGui::GetDrawData());
	if (layered_bitmap)
	{
		if (!PresentLayeredFrame())
		{
			LOGF(FATAL, "Could not present the Host layered drawing (Windows error {})", GetLastError());
			shouldRun = false;
		}
		// UpdateLayeredWindow already synchronizes with the compositor on Wine.
		// Never queue an unbounded number of updates: with VSync disabled the
		// old loop could saturate a core and make the overlay trail the game.
		const auto budget = std::chrono::milliseconds(vsync ? 8 : 4);
		const auto deadline = frame_started + budget;
		const auto now = std::chrono::steady_clock::now();
		if (now < deadline)
			std::this_thread::sleep_until(deadline);
		return;
	}

	auto io = ImGui::GetIO();

	if (io.ConfigFlags & ImGuiConfigFlags_ViewportsEnable)
	{
		ImGui::UpdatePlatformWindows();
		ImGui::RenderPlatformWindowsDefault();
	}
	
	if (vsync) // Present rendered frame with V-Sync
		swap_chain->Present(1U, 0U);
	else // Present rendered frame without V-Sync
		swap_chain->Present(0U, 0U);
}

void Window::SetTopMost(HWND window, bool up_down) {
	SetWindowPos(
		window,
		up_down ? HWND_TOPMOST : HWND_NOTOPMOST,
		0, 0, 0, 0,
		SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_NOOWNERZORDER
	);
}

void Window::SetClickthrough(HWND window, bool clickthrough)
{
	LONG_PTR style = GetWindowLongPtr(window, GWL_EXSTYLE);

	style |= WS_EX_LAYERED;

	if (clickthrough)
		style |= WS_EX_TRANSPARENT;
	else
		style &= ~WS_EX_TRANSPARENT;

	SetWindowLongPtr(window, GWL_EXSTYLE, style);
}

void Window::SetVisible(bool visible)
{
	visibility_requested = visible;
	if (layered_bitmap && !frame_ready)
		return;
	const bool was_visible = static_cast<bool>(IsWindowVisible(hwnd));
	if (was_visible == visible)
		return;
	if (visible)
		force_full_update = true;
	// SW_SHOW activates Wine's native window and causes an endless focus loop.
	ShowWindow(hwnd, visible ? SW_SHOWNOACTIVATE : SW_HIDE);
}

void Window::RequestFullFrame()
{
	force_full_update = true;
}

void Window::SetBounds(HWND window, RECT bounds) {
	SetWindowPos(
		window,
		nullptr,
		bounds.left, bounds.top,
		bounds.right - bounds.left,
		bounds.bottom - bounds.top,
		SWP_NOZORDER | SWP_NOACTIVATE
	);

	bounds = bounds;
	RequestFullFrame();
	UpdateWindow(window);
}

bool Window::SetAffinity(HWND window, WindowAffinity afi) {
	auto mode = WDA_NONE;
	std::string mode_str = "Disabled";

	switch (afi) {
	case WindowAffinity::Black:
		mode = WDA_MONITOR;
		mode_str = "Black";
		break;
	case WindowAffinity::Invisible:
		mode = WDA_EXCLUDEFROMCAPTURE;
		mode_str = "Invisible";
		break;
	default:
		mode = WDA_NONE;
		mode_str = "Disabled";
		break;
	}

	auto status = SetWindowDisplayAffinity(window, mode);

	if (status)
		LOGF(VERBOSE, "Set Window Affinity to " + mode_str);
	else
		LOGF(FATAL, "Failed to set Window Affinity to " + mode_str);

	return status;
}

void Window::SetForeground(HWND window) {
	if (!IsWindowInForeground(window))
		BringToForeground(window);
}

void Window::SetVSync(bool enable) {
	vsync = enable;
	LOGF(VERBOSE, "VSync is now {}", (enable ? "Enabled" : "Disabled"));
}


// declaration of the ImGui_ImplWin32_WndProcHandler function
// basically integrates ImGui with the Windows message loop so ImGui can process input and events
extern IMGUI_IMPL_API LRESULT ImGui_ImplWin32_WndProcHandler(HWND hWnd, UINT msg, WPARAM wParam, LPARAM lParam);

LRESULT CALLBACK window_procedure(HWND window, UINT msg, WPARAM wParam, LPARAM lParam)
{
	// set up ImGui window procedure handler
	if (ImGui_ImplWin32_WndProcHandler(window, msg, wParam, lParam))
		return true;

	// switch that disables alt application and checks for if the user tries to close the window.
	switch (msg)
	{
	case WM_SYSCOMMAND:
		if ((wParam & 0xfff0) == SC_KEYMENU) // Disable ALT application menu (imgui uses it in their example :shrug:)
			return 0;
		break;
	case WM_DESTROY: // We dont handle this event
		LOGF(VERBOSE, "Window procedure WM_DESTROY event triggered"); // We dont want to exit if a child window is closed, as they are when changing tabs
		break;
	case WM_CLOSE:
		LOGF(VERBOSE, "Window procedure WM_CLOSE event triggered");
		//DestroyWindow(window); // Redirect the event to WM_DESTROY
		Window::shouldRun = false; // Exit render thread, it will cleanup on exit
		break;
	case WM_SIZE:
		//DEBUG_LOG(out, "Window procedure WM_SIZE event triggered");
		if (Window::device != nullptr && Window::swap_chain != nullptr && wParam != SIZE_MINIMIZED)
		{
			if (Window::render_targetview != nullptr) {
				Window::render_targetview->Release();
				Window::render_targetview = nullptr;
			}

			// Resize the swap chain
			Window::swap_chain->ResizeBuffers(0, (UINT)LOWORD(lParam), (UINT)HIWORD(lParam), DXGI_FORMAT_UNKNOWN, 0);

			// Recreate the render target view
			ID3D11Texture2D* back_buffer{ nullptr };
			Window::swap_chain->GetBuffer(0U, IID_PPV_ARGS(&back_buffer));

			// if back buffer is obtained then we can create render target view and release the back buffer again
			if (back_buffer)
			{
				Window::device->CreateRenderTargetView(back_buffer, nullptr, &Window::render_targetview);
				back_buffer->Release();

				return true;
			}
		}
		return 0;
	case WM_DPICHANGED:
		LOGF(VERBOSE, "Window procedure WM_DPICHANGED event triggered");
		if (ImGui::GetIO().ConfigFlags & ImGuiConfigFlags_DpiEnableScaleViewports)
		{
			const RECT* suggested_rect = (RECT*)lParam;

			SetWindowPos(
				Window::hwnd, 
				nullptr, 
				suggested_rect->left, suggested_rect->top, 
				suggested_rect->right - suggested_rect->left, 
				suggested_rect->bottom - suggested_rect->top, 
				SWP_NOZORDER | SWP_NOACTIVATE
			);
		}
		break;
	}

	return DefWindowProc(window, msg, wParam, lParam);
}
