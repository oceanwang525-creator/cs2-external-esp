#pragma once

#include <filesystem>
#include <imgui.h>

namespace fonts
{
    inline ImFont* LoadSystemFont(ImFontAtlas& atlas, const char* path, float size)
    {
        std::error_code error;
        if (std::filesystem::is_regular_file(path, error))
        {
            if (ImFont* font = atlas.AddFontFromFileTTF(path, size))
                return font;
        }

        ImFontConfig config{};
        config.SizePixels = size;
        return atlas.AddFontDefault(&config);
    }
}
