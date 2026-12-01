#include "gui/renderer/NativeControl.hpp"
#include <cassert>
#include <iostream>

int main() {
    NativeControl control;
    assert(!control.IsActive(0));
    assert(!control.Update("CS2HC1 1", 10));
    assert(!control.Update("OTHER 1 0 1", 10));
    assert(!control.Update("CS2HC1 1 0 2", 10));
    assert(!control.Update("CS2HC1 1 0 1 extra", 10));
    assert(control.Update("CS2HC1 1 0 1\n", 10));
    assert(control.IsActive(10) && control.focused);
    assert(!control.TakeToggle());
    assert(control.Update("CS2HC1 2 1 1", 20));
    assert(control.TakeToggle());
    assert(!control.TakeToggle());
    assert(!control.Update("CS2HC1 2 1 1", 30));
    assert(!control.TakeToggle());
    assert(control.Update("CS2HC1 3 3 0", 40));
    assert(!control.TakeToggle() && !control.focused);
    assert(control.Update("CS2HC1 4 4 1", 50));
    assert(control.TakeToggle());
    assert(!control.Update("CS2HC1 3 3 0", 60));
    assert(control.IsActive(1049));
    assert(!control.IsActive(1050));
    std::cout << "Native Host control regression tests passed\n";
}
