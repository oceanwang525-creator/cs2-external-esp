#pragma once

#include <algorithm>

// Damage tracking for the layered Host window. The Host still renders a full
// transparent frame, but only the changed pixels are copied back and composited.
namespace overlay_damage {

struct Rect {
    int left = 0;
    int top = 0;
    int right = 0;
    int bottom = 0;

    bool Empty() const { return right <= left || bottom <= top; }
    int Width() const { return Empty() ? 0 : right - left; }
    int Height() const { return Empty() ? 0 : bottom - top; }
};

inline Rect Union(const Rect& first, const Rect& second) {
    if (first.Empty()) return second;
    if (second.Empty()) return first;
    return {
        std::min(first.left, second.left),
        std::min(first.top, second.top),
        std::max(first.right, second.right),
        std::max(first.bottom, second.bottom)
    };
}

inline Rect Clamp(Rect rect, int width, int height, int padding = 0) {
    if (width <= 0 || height <= 0) return {};
    rect.left = std::max(0, rect.left - padding);
    rect.top = std::max(0, rect.top - padding);
    rect.right = std::min(width, rect.right + padding);
    rect.bottom = std::min(height, rect.bottom + padding);
    if (rect.Empty()) return {};
    return rect;
}

inline bool FullScreenIsCheaper(const Rect& rect, int width, int height) {
    if (rect.Empty() || width <= 0 || height <= 0) return true;
    const long long damage = static_cast<long long>(rect.Width()) * rect.Height();
    const long long screen = static_cast<long long>(width) * height;
    return damage * 100 >= screen * 65;
}

} // namespace overlay_damage
