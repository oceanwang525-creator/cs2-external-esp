#include "gui/renderer/OverlayDamage.hpp"

#include <cassert>
#include <iostream>

int main() {
    using overlay_damage::Rect;
    assert(Rect{}.Empty());
    assert((Rect{ 10, 10, 20, 20 }.Width() == 10));
    assert((Rect{ 10, 10, 20, 20 }.Height() == 10));

    const Rect united = overlay_damage::Union({ 10, 12, 20, 24 }, { 18, 4, 30, 18 });
    assert(united.left == 10 && united.top == 4 && united.right == 30 && united.bottom == 24);
    assert(overlay_damage::Union({}, { 3, 4, 5, 6 }).right == 5);
    assert(overlay_damage::Union({ 3, 4, 5, 6 }, {}).left == 3);

    const Rect clamped = overlay_damage::Clamp({ -10, -8, 30, 20 }, 100, 50, 2);
    assert(clamped.left == 0 && clamped.top == 0 && clamped.right == 32 && clamped.bottom == 22);
    assert(overlay_damage::Clamp({ 120, 60, 130, 70 }, 100, 50, 2).Empty());
    assert(overlay_damage::Clamp({ 10, 10, 20, 20 }, 0, 50).Empty());

    assert(!overlay_damage::FullScreenIsCheaper({ 10, 10, 60, 50 }, 100, 100));
    assert(overlay_damage::FullScreenIsCheaper({ 0, 0, 90, 80 }, 100, 100));
    assert(overlay_damage::FullScreenIsCheaper({}, 100, 100));
    std::cout << "Overlay damage tests passed\n";
}
