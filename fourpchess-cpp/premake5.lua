workspace "fourpchess"
    configurations { "Debug", "Release" }
    location "build"
    language "C++"
    cppdialect "C++20"
    warnings "Extra"
    targetdir "build/bin/%{cfg.buildcfg}"
    objdir "build/obj/%{cfg.buildcfg}/%{prj.name}"

    filter "configurations:Debug"
        symbols "On"

    filter "configurations:Release"
        optimize "Speed"

    filter {}

project "fourpchess_core"
    kind "StaticLib"
    files {
        "src/board.cpp",
        "src/game.cpp",
        "src/game.hpp",
        "src/moves.cpp",
        "src/session.cpp",
        "src/session.hpp"
    }

project "fourpchess_tests"
    kind "ConsoleApp"
    files { "tests/game_test.cpp" }
    includedirs { "src" }
    links { "fourpchess_core" }
