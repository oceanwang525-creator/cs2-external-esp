#define NOMINMAX
#include "core/memory/Memory.hpp"

#include <array>
#include <cassert>

int main()
{
    pProcess process{};
    process.handle_ = GetCurrentProcess();
    const uint64_t source = 0x123456789abcdef0;
    uint64_t destination = 0;
    assert(process.read_raw(reinterpret_cast<uintptr_t>(&source), &destination, sizeof(destination)));
    assert(destination == source);
    assert(!process.read_raw(0, &destination, sizeof(destination)));

    SYSTEM_INFO system{};
    GetSystemInfo(&system);
    auto* pages = static_cast<unsigned char*>(VirtualAlloc(nullptr, system.dwPageSize * 2,
        MEM_COMMIT | MEM_RESERVE, PAGE_READWRITE));
    assert(pages != nullptr);
    DWORD previous = 0;
    assert(VirtualProtect(pages + system.dwPageSize, system.dwPageSize, PAGE_NOACCESS, &previous));
    std::array<unsigned char, 16> buffer{};
    assert(!process.read_raw(reinterpret_cast<uintptr_t>(pages + system.dwPageSize - 8), buffer.data(), buffer.size()));
    assert(VirtualFree(pages, 0, MEM_RELEASE));
}
