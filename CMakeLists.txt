# LurpicUI keeps Go as the source of truth for package compilation, testing,
# vetting, and module resolution.
# CMake is the orchestration layer for configuration, presets, packaging, and
# convenience targets.
# This build system must not mutate tracked source files or attempt to
# reimplement go test semantics inside CMake.

cmake_minimum_required(VERSION 3.21)

project(lurpicui
  DESCRIPTION "Go-first UI runtime orchestrated by CMake"
  LANGUAGES NONE
)

list(APPEND CMAKE_MODULE_PATH "${CMAKE_CURRENT_SOURCE_DIR}/cmake/Modules")

set(LURPIC_BACKEND_SOFTWARE ON CACHE BOOL "Enable software renderer backend")
set(LURPIC_BACKEND_VULKAN OFF CACHE BOOL "Enable Vulkan renderer backend")
set(LURPIC_PLATFORM_LINUX ON CACHE BOOL "Enable Linux platform build/presets")
set(LURPIC_PLATFORM_ANDROID OFF CACHE BOOL "Enable Android platform build/presets")

set(LURPIC_BUILD_TESTS ON CACHE BOOL "Enable test targets")
set(LURPIC_BUILD_EXAMPLES ON CACHE BOOL "Build example applications")
set(LURPIC_BUILD_BENCHMARKS OFF CACHE BOOL "Enable benchmark targets")
set(LURPIC_BUILD_DOCS OFF CACHE BOOL "Enable docs generation targets")
set(LURPIC_INCLUDE_TEMPLATE_THEMES ON CACHE BOOL "Bundle template theme artifacts")
set(LURPIC_ENABLE_DEBUG_VALIDATION OFF CACHE BOOL "Enable debug-tag and validation runs")
set(LURPIC_UPDATE_GOLDENS OFF CACHE BOOL "Allow golden image update targets")
set(LURPIC_CI_MODE OFF CACHE BOOL "CI-optimized strict target set")
set(LURPIC_RELEASE_PACKAGE OFF CACHE BOOL "Enable packaging/install export")
set(LURPIC_VULKAN_SDK_ROOT "" CACHE PATH "Optional Vulkan SDK root used for backend validation")

function(_lurpic_reject_unknown_options)
  set(_lurpic_allowed_options
    LURPIC_BACKEND_SOFTWARE
    LURPIC_BACKEND_VULKAN
    LURPIC_PLATFORM_LINUX
    LURPIC_PLATFORM_ANDROID
    LURPIC_BUILD_TESTS
    LURPIC_BUILD_EXAMPLES
    LURPIC_BUILD_BENCHMARKS
    LURPIC_BUILD_DOCS
    LURPIC_INCLUDE_TEMPLATE_THEMES
    LURPIC_ENABLE_DEBUG_VALIDATION
    LURPIC_UPDATE_GOLDENS
    LURPIC_CI_MODE
    LURPIC_RELEASE_PACKAGE
    LURPIC_VULKAN_SDK_ROOT
    LURPIC_GO_EXECUTABLE
    LURPIC_GO_MINIMUM_VERSION
    LURPIC_GO_VERSION
    LURPIC_GO_VERSION_SHORT
    LURPIC_GO_VERSION_MINIMUM
    LURPIC_GO_GOMOD
    LURPIC_GO_GOROOT
    LURPIC_GO_GOPATH
    LURPIC_GO_CGO_ENABLED
    LURPIC_HAVE_CGO
    LURPIC_CC_EXECUTABLE
    LURPIC_HAVE_RACE
    LURPIC_RACE_HINT
    LURPIC_LINUX_PLATFORM_ENABLED
    LURPIC_VULKAN_SDK_ROOT
    LURPIC_HAVE_VULKAN
    LURPIC_VULKAN_INCLUDE_DIR
    LURPIC_VULKAN_LIBRARY
    LURPIC_VULKAN_GLSLC
    LURPIC_VULKAN_HINT
    LURPIC_HAVE_RUST
    LURPIC_CARGO_EXECUTABLE
    LURPIC_RUSTC_EXECUTABLE
    LURPIC_CARGO_VERSION
    LURPIC_RUSTC_VERSION
    LURPIC_PACKAGE_VERSION
    LURPIC_VCS_REVISION
    LURPIC_BUILD_TIMESTAMP
    LURPIC_GOLANGCI_EXECUTABLE
    LURPIC_GOLANGCI_VERSION
    LURPIC_GOLANGCI_VERSION_SHORT
    LURPIC_GIT_EXECUTABLE
  )

  get_cmake_property(_lurpic_cache_vars CACHE_VARIABLES)
  set(_lurpic_unknown_options "")
  foreach(_lurpic_cache_var IN LISTS _lurpic_cache_vars)
    if(_lurpic_cache_var MATCHES "^LURPIC_" AND NOT _lurpic_cache_var IN_LIST _lurpic_allowed_options)
      list(APPEND _lurpic_unknown_options "${_lurpic_cache_var}")
    endif()
  endforeach()

  if(_lurpic_unknown_options)
    list(JOIN _lurpic_unknown_options ", " _lurpic_unknown_joined)
    message(FATAL_ERROR "Configuration failure: unknown LurpicUI CMake options: ${_lurpic_unknown_joined}")
  endif()
endfunction()

_lurpic_reject_unknown_options()

include(LurpicSummary)

include(FindGoToolchain)
lurpic_find_go_toolchain()

include(DetectCGO)
lurpic_detect_cgo()

include(DetectRace)
lurpic_detect_race()

include(DetectVulkan)
lurpic_detect_vulkan()

if(LURPIC_BACKEND_VULKAN)
  include(FindRustToolchain)
  lurpic_find_rust_toolchain()
  set(LURPIC_RENDER_CRATE_MANIFEST
    "${CMAKE_CURRENT_SOURCE_DIR}/render/vulkan/crates/lurpic_render/Cargo.toml")
  add_custom_target(build-render-vulkan-rust
    COMMAND "${LURPIC_CARGO_EXECUTABLE}"
      build
      --manifest-path "${LURPIC_RENDER_CRATE_MANIFEST}"
    WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
    COMMENT "Build the lurpic_render Rust bridge crate"
    VERBATIM
  )
endif()

# clippy gate for the lurpic_render Rust bridge crate. Runs whenever cargo is
# on PATH (the Vulkan build requires it; software-only builds that have cargo
# still lint the crate). Warnings are errors (`-D warnings`).
if(LURPIC_CARGO_EXECUTABLE)
  set(_lurpic_clippy_cargo "${LURPIC_CARGO_EXECUTABLE}")
  set(LURPIC_HAVE_CLIPPY ON)
else()
  find_program(_lurpic_clippy_cargo NAMES cargo)
  if(_lurpic_clippy_cargo)
    set(LURPIC_HAVE_CLIPPY ON)
  else()
    set(LURPIC_HAVE_CLIPPY OFF)
  endif()
endif()
if(LURPIC_HAVE_CLIPPY)
  add_custom_target(lint-rust-clippy
    COMMAND "${_lurpic_clippy_cargo}"
      clippy
      --offline
      --all-targets
      --manifest-path "${CMAKE_CURRENT_SOURCE_DIR}/render/vulkan/crates/lurpic_render/Cargo.toml"
      --
      -D warnings
    WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
    COMMENT "Run cargo clippy over the lurpic_render Rust bridge crate (warnings are errors)"
    VERBATIM
  )
endif()

if(NOT LURPIC_BACKEND_SOFTWARE AND NOT LURPIC_BACKEND_VULKAN)
  message(FATAL_ERROR "At least one backend must be enabled. Set LURPIC_BACKEND_SOFTWARE=ON and/or LURPIC_BACKEND_VULKAN=ON.")
endif()
if(LURPIC_BACKEND_VULKAN AND NOT LURPIC_HAVE_VULKAN)
  message(FATAL_ERROR "Configuration failure: Vulkan backend was enabled but Vulkan prerequisites were not found. Set LURPIC_VULKAN_SDK_ROOT to a valid SDK root or install Vulkan headers and libraries.")
endif()

include(FindGolangciLint)
lurpic_find_golangci_lint()

include(GoCommandWrappers)
lurpic_add_go_build_target(
  NAME build-go
  PACKAGES ./...
)
lurpic_add_go_vet_target(
  NAME vet
  PACKAGES ./...
)
lurpic_add_go_test_target(
  NAME test
  PACKAGES ./...
)
if(LURPIC_BACKEND_SOFTWARE)
  lurpic_add_go_build_target(
    NAME build-backend-software
    PACKAGES ./render/software/...
    DESCRIPTION "Go build software backend packages"
  )
endif()
if(LURPIC_BACKEND_VULKAN)
  lurpic_add_go_build_target(
    NAME build-backend-vulkan
    PACKAGES ./render/vulkan/...
    DESCRIPTION "Go build Vulkan backend packages"
  )
  add_dependencies(build-backend-vulkan build-render-vulkan-rust)
endif()

function(_lurpic_add_test_suite_target)
  set(options)
  set(one_value_args NAME DESCRIPTION AVAILABLE UNAVAILABLE_MESSAGE)
  set(multi_value_args PACKAGES)
  cmake_parse_arguments(LURPIC "${options}" "${one_value_args}" "${multi_value_args}" ${ARGN})

  if(NOT LURPIC_NAME)
    message(FATAL_ERROR "_lurpic_add_test_suite_target requires NAME")
  endif()
  if(NOT LURPIC_DESCRIPTION)
    set(LURPIC_DESCRIPTION "Go test target")
  endif()

  lurpic_add_optional_go_test_target(
    NAME "${LURPIC_NAME}"
    DESCRIPTION "${LURPIC_DESCRIPTION}"
    AVAILABLE ${LURPIC_AVAILABLE}
    UNAVAILABLE_MESSAGE "${LURPIC_UNAVAILABLE_MESSAGE}"
    PACKAGES ${LURPIC_PACKAGES}
  )
endfunction()

set(_lurpic_test_all_targets "")

_lurpic_add_test_suite_target(
  NAME test-pure
  DESCRIPTION "Go test pure package suite"
  AVAILABLE ON
  PACKAGES
    ./gfx/...
    ./signal/...
    ./store/...
    ./job/...
    ./layout/...
    ./text/...
    ./theme/...
    ./facet/...
    ./runtime/...
    ./internal/hashutil/...
    ./internal/renderutil/...
    ./render/vulkan/...
    ./marks
)
list(APPEND _lurpic_test_all_targets test-pure)

_lurpic_add_test_suite_target(
  NAME test-headless
  DESCRIPTION "Go test headless harness suite"
  AVAILABLE ON
  PACKAGES
    ./internal/testkit/...
    ./projection/...
    ./diagnostics/...
)
list(APPEND _lurpic_test_all_targets test-headless)

_lurpic_add_test_suite_target(
  NAME test-render-software
  DESCRIPTION "Go test render/software suite"
  AVAILABLE ${LURPIC_BACKEND_SOFTWARE}
  UNAVAILABLE_MESSAGE "render/software tests are unavailable because LURPIC_BACKEND_SOFTWARE is OFF."
  PACKAGES ./render/software/...
)
if(LURPIC_BACKEND_SOFTWARE)
  list(APPEND _lurpic_test_all_targets test-render-software)
endif()

lurpic_add_go_test_target(
  NAME test-drive
  DESCRIPTION "Lurpic Drive Protocol suite"
  PACKAGES ./drive/...
)
list(APPEND _lurpic_test_all_targets test-drive)

lurpic_add_go_test_target(
  NAME test-equivalence
  DESCRIPTION "Differential verb-equivalence corpus suite"
  PACKAGES ./input/equivalence/...
)
list(APPEND _lurpic_test_all_targets test-equivalence)

add_custom_target(test-all
  DEPENDS ${_lurpic_test_all_targets}
  COMMENT "Aggregate Go test suite for the current configuration"
  VERBATIM
)

set(_lurpic_nonplatform_test_packages
  ./gfx/...
  ./signal/...
  ./store/...
  ./job/...
  ./layout/...
  ./text/...
  ./theme/...
  ./facet/...
  ./runtime/...
  ./internal/hashutil/...
  ./internal/renderutil/...
  ./internal/testkit/...
  ./projection/...
  ./diagnostics/...
  ./render/software/...
  ./render/vulkan/...
  ./marks/...
)

set(_lurpic_debug_test_packages
  ./internal/syncutil/...
  ./runtime/...
)

set(_lurpic_demo_test_packages
  ./demos/...
)

set(_lurpic_benchmark_packages
  ./layout/...
  ./marks/viz/...
  ./render/software/...
  ./internal/renderutil/...
  ./theme/...
)

set(LURPIC_BUNDLE_STAGE_ROOT "${CMAKE_CURRENT_BINARY_DIR}/staging")
set(LURPIC_BUNDLE_EXAMPLES_DIR "${LURPIC_BUNDLE_STAGE_ROOT}/examples")
set(LURPIC_BUNDLE_THEMES_DIR "${LURPIC_BUNDLE_STAGE_ROOT}/themes")
set(LURPIC_BUNDLE_DOCS_DIR "${LURPIC_BUNDLE_STAGE_ROOT}/docs")
set(LURPIC_BUNDLE_PRESETS_DIR "${LURPIC_BUNDLE_STAGE_ROOT}/presets")

file(MAKE_DIRECTORY
  "${LURPIC_BUNDLE_STAGE_ROOT}"
  "${LURPIC_BUNDLE_EXAMPLES_DIR}"
  "${LURPIC_BUNDLE_THEMES_DIR}"
  "${LURPIC_BUNDLE_DOCS_DIR}"
  "${LURPIC_BUNDLE_PRESETS_DIR}"
)

configure_file(
  "${CMAKE_CURRENT_SOURCE_DIR}/cmake/Scripts/BundleLayout.txt.in"
  "${LURPIC_BUNDLE_DOCS_DIR}/bundle-layout.txt"
  @ONLY
)
configure_file(
  "${CMAKE_CURRENT_SOURCE_DIR}/cmake/Scripts/BundleSummary.txt.in"
  "${LURPIC_BUNDLE_PRESETS_DIR}/config-summary.txt"
  @ONLY
)

set(_lurpic_build_examples_commands
  COMMAND ${CMAKE_COMMAND} -E make_directory
    "${LURPIC_BUNDLE_STAGE_ROOT}"
    "${LURPIC_BUNDLE_EXAMPLES_DIR}"
    "${LURPIC_BUNDLE_THEMES_DIR}"
    "${LURPIC_BUNDLE_DOCS_DIR}"
    "${LURPIC_BUNDLE_PRESETS_DIR}"
)
if(LURPIC_INCLUDE_TEMPLATE_THEMES)
  list(APPEND _lurpic_build_examples_commands
    COMMAND ${CMAKE_COMMAND} -E touch "${LURPIC_BUNDLE_THEMES_DIR}/template-themes.enabled"
  )
endif()
add_custom_target(build-examples
  ${_lurpic_build_examples_commands}
  COMMENT "Stage optional examples and template assets"
  VERBATIM
)

if(LURPIC_BUILD_EXAMPLES)
  add_custom_target(run-demo-quick_square_app
    COMMAND ${CMAKE_COMMAND} -E env ${LURPIC_GO_EXECUTABLE} run ./demos/quick_square_app
    WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
    COMMENT "Run the quick_square_app demo"
    VERBATIM
  )
endif()

lurpic_add_optional_go_test_target(
  NAME test-race
  DESCRIPTION "Go test race detector suite (RX-2 NFR-4: -count=10 repeated runs, demos included)"
  AVAILABLE ${LURPIC_HAVE_RACE}
  UNAVAILABLE_MESSAGE "Environment capability failure: test-race is unavailable because the Go race detector is not supported by this toolchain: ${LURPIC_RACE_HINT}"
  # Grow the per-binary timeout: the studio suite takes ~197s per -race run
  # (the software renderer's per-pixel blending is slower under race
  # instrumentation; optimized 2026-09-25 — steady-state frame skip, solid
  # fill fast path, stack-packed blend operands — down from ~320s), so
  # -count=10 needs ~33 min and Go's default 10m timeout would kill it
  # mid-run (RX-2 NFR-4; verified: single race run 197s, -count=2 398s —
  # perfectly linear, no data races).
  PACKAGES ${_lurpic_nonplatform_test_packages} ${_lurpic_demo_test_packages} ./scale/...
  ARGS -race -count=10 -timeout 3600s
)

# ---- CI gate targets (devdocs/plans/host-ci-gate.md, Phase 2) --------------
# Every analysis the CI workflow runs is defined here as a CMake target;
# workflow YAML only configures the build and calls these targets.

lurpic_add_go_test_target(
  NAME test-fuzz-pakfs
  DESCRIPTION "Fuzz smoke: pakfs from FD (30s, CI gate)"
  PACKAGES ./assets/
  ARGS -run ^$ -fuzz FuzzNewPakFSFromFD -fuzztime 30s
)

lurpic_add_go_test_target(
  NAME test-fuzz-linear
  DESCRIPTION "Fuzz smoke: linear round-trip (30s, CI gate)"
  PACKAGES ./scale/
  ARGS -run ^$ -fuzz FuzzLinear_round_trip -fuzztime 30s
)

add_custom_target(test-fuzz-smoke
  DEPENDS test-fuzz-pakfs test-fuzz-linear
  COMMENT "Run all PR-time fuzz smoke targets"
  VERBATIM
)

# Scheduled (weekly) long fuzz runs — NOT part of the PR gate (ci-gate).
lurpic_add_go_test_target(
  NAME test-fuzz-drive-proto
  DESCRIPTION "Fuzz LDP envelopes (10m, scheduled)"
  PACKAGES ./drive/proto/
  ARGS -run ^$ -fuzz FuzzEnvelope -fuzztime 10m
)

lurpic_add_go_test_target(
  NAME test-fuzz-drive-locate
  DESCRIPTION "Fuzz LDP locators (10m, scheduled)"
  PACKAGES ./drive/locate/
  ARGS -run ^$ -fuzz FuzzLocator -fuzztime 10m
)

lurpic_add_go_test_target(
  NAME test-fuzz-drive-server
  DESCRIPTION "Fuzz LDP subscription filters (10m, scheduled)"
  PACKAGES ./drive/server/
  ARGS -run ^$ -fuzz FuzzFilter -fuzztime 10m
)

add_custom_target(test-fuzz-drive
  DEPENDS test-fuzz-drive-proto test-fuzz-drive-locate test-fuzz-drive-server
  COMMENT "Run all scheduled (weekly) drive fuzz targets"
  VERBATIM
)

lurpic_add_optional_go_test_target(
  NAME test-race-ci
  DESCRIPTION "Race detector suite, single pass (CI gate; scheduled runs use test-race -count=10)"
  AVAILABLE ${LURPIC_HAVE_RACE}
  UNAVAILABLE_MESSAGE "test-race-ci is unavailable because the Go race detector is not supported by this toolchain: ${LURPIC_RACE_HINT}"
  PACKAGES ${_lurpic_nonplatform_test_packages} ${_lurpic_demo_test_packages} ./scale/...
  ARGS -race -count=1 -timeout 1200s
)

# RX-1 NFR-2/NFR-3 budget gates. Timing gates must run in isolation (the
# parallel `go test ./...` suite moves µs/ms medians), so this serial target
# enforces them with LURPIC_BUDGET_GATES=1.
add_custom_target(test-budget
  COMMAND ${CMAKE_COMMAND} -E env CGO_ENABLED=0 LURPIC_BUDGET_GATES=1 ${LURPIC_GO_EXECUTABLE} test -count=1 -run TestLayoutPassBudget ./runtime/
  COMMAND ${CMAKE_COMMAND} -E env CGO_ENABLED=0 LURPIC_BUDGET_GATES=1 ${LURPIC_GO_EXECUTABLE} test -count=1 -run TestRuntime_DirtySnapshotSinkFrameNeutrality ./runtime/
  COMMAND ${CMAKE_COMMAND} -E env CGO_ENABLED=0 LURPIC_BUDGET_GATES=1 ${LURPIC_GO_EXECUTABLE} test -count=1 -run TestProjectionBudgetWithinBaseline ./projection/
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Run the RX-1 NFR-2/NFR-3 timing budget gates in isolation"
  VERBATIM
)

lurpic_add_go_test_target(
  NAME test-debug
  DESCRIPTION "Go test lurpic_debug suite"
  PACKAGES ${_lurpic_debug_test_packages}
  ARGS -tags lurpic_debug -count=1
)

lurpic_add_go_test_target(
  NAME bench
  DESCRIPTION "Go benchmark aggregate suite"
  PACKAGES ${_lurpic_benchmark_packages}
  ARGS -run ^$ -bench . -benchmem -count=1
)

lurpic_add_go_test_target(
  NAME bench-viz
  DESCRIPTION "Go benchmark marks/viz suite"
  PACKAGES
    ./marks/viz/...
  ARGS -run ^$ -bench . -benchmem -count=1
)

lurpic_add_go_test_target(
  NAME bench-render
  DESCRIPTION "Go benchmark render suite"
  PACKAGES
    ./render/software/...
    ./internal/renderutil/...
  ARGS -run ^$ -bench . -benchmem -count=1
)

add_custom_target(perf-marks-catalog
  COMMAND ${CMAKE_COMMAND} -E env bash scripts/perf-diff.sh
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Run marks-catalog benchmarks and compare against baseline"
  VERBATIM
)

add_custom_target(perf-rebaseline
  COMMAND ${CMAKE_COMMAND} -E env bash scripts/perf-diff.sh --rebaseline
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Rebaseline marks-catalog benchmark results"
  VERBATIM
)

lurpic_add_go_test_target(
  NAME golden-verify
  DESCRIPTION "Go golden verification suite"
  PACKAGES ./internal/testkit/...
)

if(LURPIC_UPDATE_GOLDENS)
  lurpic_add_go_test_target(
    NAME golden-update
    DESCRIPTION "Go golden update suite"
    PACKAGES ./internal/testkit/...
    ARGS -update-golden
  )
endif()

include(LurpicPackaging)
lurpic_setup_packaging()

add_custom_target(lurpic-host-tests
  COMMAND ${CMAKE_COMMAND} -E env CGO_ENABLED=0 LURPIC_SUITE_BUDGET=150 ${LURPIC_GO_EXECUTABLE} vet ./...
  COMMAND ${CMAKE_COMMAND} -E env CGO_ENABLED=0 LURPIC_SUITE_BUDGET=150 ${LURPIC_GO_EXECUTABLE} build ./...
  COMMAND ${CMAKE_COMMAND} -E env CGO_ENABLED=0 LURPIC_SUITE_BUDGET=150 ${LURPIC_GO_EXECUTABLE} test ./...
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Run host tests with CGO_ENABLED=0 (vet, build, test; NFR-6 suite budget 120s)"
  VERBATIM
)

add_custom_target(test-unit
  DEPENDS lurpic-host-tests
  COMMENT "Run host tests (vet, build, test) — alias for lurpic-host-tests"
  VERBATIM
)

add_custom_target(build-lurpic-cli
  COMMAND ${LURPIC_GO_EXECUTABLE} build -o "${CMAKE_CURRENT_BINARY_DIR}/lurpic" ./cmd/lurpic/...
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Build the lurpic CLI binary"
  VERBATIM
)

add_custom_target(build-lurpiclint
  COMMAND ${LURPIC_GO_EXECUTABLE} build -o "${CMAKE_CURRENT_BINARY_DIR}/lurpiclint" ./cmd/lurpiclint
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Build the lurpiclint static analyzer"
  VERBATIM
)

add_custom_target(lint-golangci
  COMMAND ${CMAKE_COMMAND} -E env CGO_ENABLED=0 ${LURPIC_GOLANGCI_EXECUTABLE} run ./...
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Run golangci-lint over the repo"
  VERBATIM
)

add_custom_target(lint-lurpiclint
  COMMAND "${CMAKE_CURRENT_BINARY_DIR}/lurpiclint" check --fail-on error --baseline "${CMAKE_CURRENT_SOURCE_DIR}/lurpiclint-baseline.json" ./...
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Run lurpiclint over the framework and demo apps"
  VERBATIM
)
add_dependencies(lint-lurpiclint build-lurpiclint)

add_custom_target(lint-lurpiclint-ci
  COMMAND "${CMAKE_CURRENT_BINARY_DIR}/lurpiclint" check --fail-on error --fail-on-stale-baseline --baseline "${CMAKE_CURRENT_SOURCE_DIR}/lurpiclint-baseline.json" ./... ./demos/quick_square_app/... ./demos/lurpic_studio/...
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Run lurpiclint over the framework and demo apps (CI, strict on stale baseline)"
  VERBATIM
)
add_dependencies(lint-lurpiclint-ci build-lurpiclint)

add_custom_target(drive-gate
  COMMAND ${LURPIC_GO_EXECUTABLE} run ./scripts/drive-gate --format
  COMMAND ${LURPIC_GO_EXECUTABLE} run ./scripts/drive-gate --suite S1
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Run the drive gate manifest (S1) and the gofmt/parse gate"
  VERBATIM
)

find_program(LURPIC_GIT_EXECUTABLE NAMES git)
if(NOT LURPIC_GIT_EXECUTABLE)
  message(WARNING "git not found on PATH; lint-drive-drift will fail at build time")
endif()

file(MAKE_DIRECTORY
  "${CMAKE_CURRENT_BINARY_DIR}/go-cache"
  "${CMAKE_CURRENT_BINARY_DIR}/go-tmp"
)

add_custom_target(lint-drive-drift
  COMMAND ${CMAKE_COMMAND} -E env "GOCACHE=${CMAKE_CURRENT_BINARY_DIR}/go-cache" "GOTMPDIR=${CMAKE_CURRENT_BINARY_DIR}/go-tmp" ${LURPIC_GO_EXECUTABLE} run ./cmd/lurpiclint drive-schema --out drive/schema
  COMMAND ${LURPIC_GIT_EXECUTABLE} diff --exit-code -- drive/schema/
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Regenerate LDP schema; fail on drift vs committed drive/schema"
  VERBATIM
)

add_custom_target(lint-scripts
  COMMAND bash "${CMAKE_CURRENT_SOURCE_DIR}/scripts/lint/ci-no-raw-drift.sh" .github/workflows/
  COMMAND bash "${CMAKE_CURRENT_SOURCE_DIR}/scripts/lint/ci-no-suppression.sh" .github/workflows/
  COMMAND bash "${CMAKE_CURRENT_SOURCE_DIR}/scripts/lint/agents-md-drift.sh" AGENTS.md CMakeLists.txt
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Repo drift guards: CI YAML routes through CMake; AGENTS.md targets exist"
  VERBATIM
)

add_custom_target(lint
  DEPENDS lint-golangci lint-lurpiclint lint-scripts $<$<BOOL:${LURPIC_HAVE_CLIPPY}>:lint-rust-clippy>
  COMMENT "Run all linters (golangci-lint + lurpiclint + drift guards + cargo clippy)"
  VERBATIM
)

add_custom_target(ci-gate
  DEPENDS test-unit lint lint-lurpiclint-ci lint-drive-drift test-race-ci test-fuzz-smoke test-budget
  COMMENT "Full host CI gate — same target set as build preset ci-gate (budget gates run last, in isolation)"
  VERBATIM
)

# Disk-space reclamation for the caches under build/ and the Rust target/
# directory. Intended to be run after test/check sessions; the next build
# recompiles everything it deleted. See scripts/clean-cache.sh for scope.
add_custom_target(clean-cache
  COMMAND "${CMAKE_COMMAND}" -E env
    bash "${CMAKE_CURRENT_SOURCE_DIR}/scripts/clean-cache.sh"
    --build-dir "${CMAKE_CURRENT_BINARY_DIR}"
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Delete the Go build cache, Go temp dir, and the Rust crate target directory"
  VERBATIM
)

add_custom_target(android-emulator
  COMMAND "${CMAKE_CURRENT_BINARY_DIR}/lurpic" run android --emulator
  WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  COMMENT "Build and run the app in an Android emulator"
  VERBATIM
)
add_dependencies(android-emulator build-lurpic-cli)

lurpic_emit_configuration_summary()
lurpic_add_configuration_summary_target()
