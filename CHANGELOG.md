## [2.2.0](https://github.com/qlchub/hive/compare/v2.1.0...v2.2.0) (2026-12-15)


### Features

* support existing-only actor messaging and cancel queued requests on loop exit ([999a7aa](https://github.com/qlchub/hive/commit/999a7aa1a9ec5503d453eb24a71daeacf21e034e))

## [2.1.0](https://github.com/qlchub/hive/compare/v2.0.1...v2.1.0) (2026-12-15)


### Features

* support deferred and supersedable actor requests ([3b9a7bb](https://github.com/qlchub/hive/commit/3b9a7bb9d275e404aa085fc7c3ad4728827667a0))

## [2.0.1](https://github.com/qlchub/hive/compare/v2.0.0...v2.0.1) (2026-12-15)


### Bug Fixes

* generate mocks in test package to prevent consumer go mod tidy failures ([a28a220](https://github.com/qlchub/hive/commit/a28a2205ad895deb5d894cfc065377ab7dac1bd3))

## [2.0.0](https://github.com/qlchub/hive/compare/v1.2.1...v2.0.0) (2026-12-15)


### ⚠ BREAKING CHANGES

* migrate Go module path to v2
* add generic actor registration and typed Ask requests

### Features

* add generic actor registration and typed Ask requests ([01a9550](https://github.com/qlchub/hive/commit/01a95501b110e03793c763dde6744560fc319ccb))


### Bug Fixes

* recognize breaking changes in conventional commits ([dd6ca49](https://github.com/qlchub/hive/commit/dd6ca49d768b5c09e727f4e2bea59924d9cd3403))


### Build System

* migrate Go module path to v2 ([a18c137](https://github.com/qlchub/hive/commit/a18c137435cd876941739cf197aa52578c105e37))

## [1.2.1](https://github.com/qlchub/hive/compare/v1.2.0...v1.2.1) (2025-09-16)


### Bug Fixes

* reorder defer and add panic recovery in sendMessage ([29ee8e4](https://github.com/qlchub/hive/commit/29ee8e4fa59c5090753b08efdba24c2a1394d754))

# [1.2.0](https://github.com/qlchub/hive/compare/v1.1.1...v1.2.0) (2025-09-16)


### Features

* use Go 1.25 ([70b590d](https://github.com/qlchub/hive/commit/70b590d88a658f54ade4a68fc9fdae979689e21a))

## [1.1.1](https://github.com/qlchub/hive/compare/v1.1.0...v1.1.1) (2025-09-14)


### Performance Improvements

* Add benchmarks and performance documentation ([346637d](https://github.com/qlchub/hive/commit/346637dc6e5f52ad0dc9b3c08697d3d5ebbe93fd))

# [1.1.0](https://github.com/qlchub/hive/compare/v1.0.0...v1.1.0) (2025-09-14)


### Features

* Add MIT license, README enhancements, and example programs ([799cbb8](https://github.com/qlchub/hive/commit/799cbb818d8151873734e7b109b63dca17ba873e))

# 1.0.0 (2025-09-14)


### Features

* Add core actor framework (registry, context, messages, handlers) ([8d5923d](https://github.com/qlchub/hive/commit/8d5923db4e1e43d8da97b4445ccd1faf13e32072))
