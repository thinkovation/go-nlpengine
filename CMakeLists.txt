cmake_minimum_required(VERSION 3.15)
project(go-nlpengine LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)

if(NOT EXISTS ${CMAKE_CURRENT_SOURCE_DIR}/nlp-engine/CMakeLists.txt)
  message(FATAL_ERROR "nlp-engine submodule missing. Run `git submodule update --init`.")
endif()

# Newer GCC (15+) no longer pulls <cstring>/<cstdint> in transitively, and
# some nlp-engine sources rely on that (e.g. std::strcmp in cs/libconsh/cg.cpp).
# Force-include them rather than patching the submodule.
if(NOT MSVC)
  add_compile_options("$<$<COMPILE_LANGUAGE:CXX>:SHELL:-include cstring>"
                      "$<$<COMPILE_LANGUAGE:CXX>:SHELL:-include cstdint>")
endif()

# Same structure as py-package-nlpengine/CMakeLists.txt.
add_subdirectory(nlp-engine)
include_directories(nlp-engine/cs/include)
include_directories(nlp-engine/include)
include_directories(nlp-engine/include/Api)
include_directories(nlp-engine/include/Api/lite)
include_directories(${ICU_INCLUDE_DIR})

if(WIN32)
  add_definitions(-DMSVC_VERSION=${MSVC_VERSION} -D_CRT_SECURE_NO_WARNINGS)
else()
  add_definitions(-DLINUX -Wno-write-strings -Wno-deprecated)
endif()

foreach(t prim kbm consh words lite)
  set_property(TARGET ${t} PROPERTY POSITION_INDEPENDENT_CODE ON)
endforeach()

# Linux: static archive that cgo links together with the engine archives and
#        the system ICU, producing a self-contained Go binary (ICU aside).
# Windows: a single DLL with a pure C ABI. MinGW (used by cgo) cannot link
#        MSVC-built C++ static libraries, but it can call a C-ABI DLL.
if(WIN32)
  add_library(nlpengine_c SHARED capi/nlpengine_c.cpp)
else()
  add_library(nlpengine_c STATIC capi/nlpengine_c.cpp)
endif()
target_include_directories(nlpengine_c PUBLIC capi)
target_link_libraries(nlpengine_c PRIVATE lite words consh kbm prim ${ICU_LIBRARIES})

# `cmake --install build --prefix .` drops everything cgo needs into
# lib/<goos>_<goarch>/.
if(WIN32)
  set(GO_LIB_DIR lib/windows_amd64)
  install(TARGETS nlpengine_c RUNTIME DESTINATION ${GO_LIB_DIR}
                              ARCHIVE DESTINATION ${GO_LIB_DIR})
else()
  set(GO_LIB_DIR lib/linux_amd64)
  install(TARGETS nlpengine_c lite words consh kbm prim
          ARCHIVE DESTINATION ${GO_LIB_DIR})
endif()

# Small C smoke test: `ctest --test-dir build`.
add_executable(capi_smoke capi/smoke.c)
target_link_libraries(capi_smoke PRIVATE nlpengine_c)
if(NOT WIN32)
  target_link_libraries(capi_smoke PRIVATE lite words consh kbm prim ${ICU_LIBRARIES} dl pthread)
endif()
enable_testing()
add_test(NAME capi_smoke
         COMMAND capi_smoke ${CMAKE_CURRENT_SOURCE_DIR}
         WORKING_DIRECTORY ${CMAKE_CURRENT_BINARY_DIR})
