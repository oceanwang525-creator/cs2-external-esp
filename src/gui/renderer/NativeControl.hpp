#pragma once

#include <cstdint>
#include <sstream>
#include <string>

// The Mac launcher writes complete snapshots with an atomic file replacement.
class NativeControl {
public:
    bool Update(const std::string& text, std::uint64_t now) {
        std::istringstream input(text);
        std::string protocol;
        std::uint64_t heartbeat = 0;
        std::uint64_t commands = 0;
        int focus = 0;
        if (!(input >> protocol >> heartbeat >> commands >> focus)
            || protocol != "CS2HC1" || focus < 0 || focus > 1
            || heartbeat <= lastHeartbeat || commands < lastCommands)
            return false;
        input >> std::ws;
        if (!input.eof())
            return false;
        pendingToggle = pendingToggle != ((commands - lastCommands) % 2 != 0);
        lastHeartbeat = heartbeat;
        lastCommands = commands;
        lastUpdate = now;
        focused = focus == 1;
        connected = true;
        return true;
    }

    bool IsActive(std::uint64_t now) const {
        return connected && now - lastUpdate < 1000;
    }

    bool TakeToggle() {
        const bool toggle = pendingToggle;
        pendingToggle = false;
        return toggle;
    }

    bool focused = false;

private:
    std::uint64_t lastHeartbeat = 0;
    std::uint64_t lastCommands = 0;
    std::uint64_t lastUpdate = 0;
    bool connected = false;
    bool pendingToggle = false;
};
