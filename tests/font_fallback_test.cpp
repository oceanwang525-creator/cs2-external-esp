#include "gui/renderer/Fonts.hpp"
#include "assets/fonts/Icons.h"

#include <cassert>

int main()
{
    ImGui::CreateContext();
    auto& atlas = *ImGui::GetIO().Fonts;
    auto* font = fonts::LoadSystemFont(atlas, "missing-wine-font.ttf", 16.0f);
    assert(font != nullptr);
    assert(atlas.Fonts.Size == 1);

    ImFontConfig config{};
    config.FontDataOwnedByAtlas = false;
    config.MergeMode = true;
    static const ImWchar ranges[] = { 0xE100, 0xE108, 0 };
    auto* merged = atlas.AddFontFromMemoryTTF(icons_font, icons_font_len, 20.0f, &config, ranges);
    assert(merged == font);
    assert(atlas.Fonts.Size == 1);
    unsigned char* pixels = nullptr;
    int width = 0;
    int height = 0;
    atlas.GetTexDataAsRGBA32(&pixels, &width, &height);
    assert(pixels != nullptr && width > 0 && height > 0);
    ImGui::DestroyContext();
}
