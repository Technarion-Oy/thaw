## [0.13.2](https://github.com/Technarion-Oy/thaw/compare/v0.13.1...v0.13.2) (2026-12-22)


### Bug Fixes

* handle missing active warehouse (000606) with prompt and recovery ([#1109](https://github.com/Technarion-Oy/thaw/issues/1109)) ([aff44d7](https://github.com/Technarion-Oy/thaw/commit/aff44d79d28f6e63bbedcd02797364a7972269aa)), closes [#1108](https://github.com/Technarion-Oy/thaw/issues/1108)

## [0.13.1](https://github.com/Technarion-Oy/thaw/compare/v0.13.0...v0.13.1) (2026-12-15)


### Bug Fixes

* add kind-aware autocomplete for access-management SQL ([#1104](https://github.com/Technarion-Oy/thaw/issues/1104)) ([358619a](https://github.com/Technarion-Oy/thaw/commit/358619a1e82b0d3f076163625925e11f9a926aa3)), closes [#1103](https://github.com/Technarion-Oy/thaw/issues/1103)
* clear object cache on connection change ([#1101](https://github.com/Technarion-Oy/thaw/issues/1101)) ([d8c78a0](https://github.com/Technarion-Oy/thaw/commit/d8c78a0f2c43379a808cd02565775661c22456b1))
* wire query-construct grammar into SELECT ([#1106](https://github.com/Technarion-Oy/thaw/issues/1106)) ([bacf10d](https://github.com/Technarion-Oy/thaw/commit/bacf10dc79507bf61b6b3dc3ac6c7595bd245d9e)), closes [#1105](https://github.com/Technarion-Oy/thaw/issues/1105) [#1105](https://github.com/Technarion-Oy/thaw/issues/1105)

# [0.13.0](https://github.com/Technarion-Oy/thaw/compare/v0.12.0...v0.13.0) (2026-12-12)


### Bug Fixes

* Update Go security updates [SECURITY] ([#1096](https://github.com/Technarion-Oy/thaw/issues/1096)) ([517a90d](https://github.com/Technarion-Oy/thaw/commit/517a90da454a5ab0e74f05515772f233e6a47fcc))


### Features

* support conditional INSERT OVERWRITE ... DELETING WHERE ([#1094](https://github.com/Technarion-Oy/thaw/issues/1094)) ([a521b05](https://github.com/Technarion-Oy/thaw/commit/a521b0560e7ca0c5e43b3b5321cff650df0fef56)), closes [#1070](https://github.com/Technarion-Oy/thaw/issues/1070)

# [0.12.0](https://github.com/Technarion-Oy/thaw/compare/v0.11.2...v0.12.0) (2026-12-11)


### Bug Fixes

* generate PKCS#8/PBES2 RSA keys, expand ~ paths, and improve key loader errors ([#1091](https://github.com/Technarion-Oy/thaw/issues/1091)) ([a075683](https://github.com/Technarion-Oy/thaw/commit/a075683aa6c923cbd870cd2ce1caea8fe2259a8c)), closes [#1088](https://github.com/Technarion-Oy/thaw/issues/1088)
* preserve Windows path separator and confirm overwrite on key-pair generation ([#1090](https://github.com/Technarion-Oy/thaw/issues/1090)) ([dc35916](https://github.com/Technarion-Oy/thaw/commit/dc35916057c0595812411a13e95f914f6b50b8e8)), closes [#1086](https://github.com/Technarion-Oy/thaw/issues/1086)
* Update dependency terser to v5.51.3 [SECURITY] ([#1075](https://github.com/Technarion-Oy/thaw/issues/1075)) ([8d4ffd4](https://github.com/Technarion-Oy/thaw/commit/8d4ffd4514a3c8a2ab2cb9e847877c6e3f3e81a8))


### Features

* test connection and save profile from Connect dialog ([#1089](https://github.com/Technarion-Oy/thaw/issues/1089)) ([670cc54](https://github.com/Technarion-Oy/thaw/commit/670cc54176a7ebc6634bfacc9e49832389ae5b7c)), closes [#1087](https://github.com/Technarion-Oy/thaw/issues/1087)

## [0.11.2](https://github.com/Technarion-Oy/thaw/compare/v0.11.1...v0.11.2) (2026-12-04)


### Performance Improvements

* eliminate editor drag-selection and hover lag ([#1081](https://github.com/Technarion-Oy/thaw/issues/1081)) ([848b22e](https://github.com/Technarion-Oy/thaw/commit/848b22e76c01fd204be2697b9e71c204944bfc9f))

## [0.11.1](https://github.com/Technarion-Oy/thaw/compare/v0.11.0...v0.11.1) (2026-12-03)


### Bug Fixes

* restore missing Windows go.sum entries and CI cross-compile check ([#1079](https://github.com/Technarion-Oy/thaw/issues/1079)) ([5608df4](https://github.com/Technarion-Oy/thaw/commit/5608df42f023ece5d169e45f67e5c1199ec3f788)), closes [#1073](https://github.com/Technarion-Oy/thaw/issues/1073)

# [0.11.0](https://github.com/Technarion-Oy/thaw/compare/v0.10.1...v0.11.0) (2026-12-02)


### Bug Fixes

* cap asset request concurrency to fix blank wails dev window ([#1056](https://github.com/Technarion-Oy/thaw/issues/1056)) ([3498680](https://github.com/Technarion-Oy/thaw/commit/34986803b2e6e51ec39b4e41168e5ff1818554e1))


### Features

* add in-app self-update via Wails v3 updater ([#1078](https://github.com/Technarion-Oy/thaw/issues/1078)) ([061fa72](https://github.com/Technarion-Oy/thaw/commit/061fa729eaea653356c5d8ab57483a3dcf954080)), closes [#1050](https://github.com/Technarion-Oy/thaw/issues/1050) [#845](https://github.com/Technarion-Oy/thaw/issues/845) [#463](https://github.com/Technarion-Oy/thaw/issues/463)
* add Linux AppImage, deb, rpm packages and arm64 builds ([#1069](https://github.com/Technarion-Oy/thaw/issues/1069)) ([bbd45bb](https://github.com/Technarion-Oy/thaw/commit/bbd45bb88e444051d47f74e72a4622461c05cae8)), closes [#1052](https://github.com/Technarion-Oy/thaw/issues/1052)
* add multi-window manager and in-process folder windows ([#1065](https://github.com/Technarion-Oy/thaw/issues/1065)) ([1b5a5e9](https://github.com/Technarion-Oy/thaw/commit/1b5a5e9ec4bf7fbf85ccbef39404146903716a58)), closes [#1047](https://github.com/Technarion-Oy/thaw/issues/1047)
* add native desktop notifications and macOS dock badge ([#1073](https://github.com/Technarion-Oy/thaw/issues/1073)) ([03ca9bb](https://github.com/Technarion-Oy/thaw/commit/03ca9bb4f947d1a8e4226ce8d806f1a5b904b173)), closes [#845](https://github.com/Technarion-Oy/thaw/issues/845) [#1048](https://github.com/Technarion-Oy/thaw/issues/1048)
* add opt-in system tray icon with quick actions ([#1074](https://github.com/Technarion-Oy/thaw/issues/1074)) ([646329f](https://github.com/Technarion-Oy/thaw/commit/646329f8043e547b7f8af0ce969798c74b4a868d)), closes [#1049](https://github.com/Technarion-Oy/thaw/issues/1049)
* add single-instance handling and SQL file associations ([#1071](https://github.com/Technarion-Oy/thaw/issues/1071)) ([ceb337c](https://github.com/Technarion-Oy/thaw/commit/ceb337ccb8276d86026fe3c38ef2e5a186bed599)), closes [#1050](https://github.com/Technarion-Oy/thaw/issues/1050)
* add thaw:// deep links for objects and query history ([#1072](https://github.com/Technarion-Oy/thaw/issues/1072)) ([4b37299](https://github.com/Technarion-Oy/thaw/commit/4b37299feb1f111b33b35246351c5073c2a6f6a4)), closes [#1050](https://github.com/Technarion-Oy/thaw/issues/1050)
* migrate desktop runtime and build pipeline to Wails v3 ([#1059](https://github.com/Technarion-Oy/thaw/issues/1059)) ([0b804bd](https://github.com/Technarion-Oy/thaw/commit/0b804bdcb058f8a0b5cbb7902a31541dfe6e6d88)), closes [#1058](https://github.com/Technarion-Oy/thaw/issues/1058) [#23](https://github.com/Technarion-Oy/thaw/issues/23) [#820](https://github.com/Technarion-Oy/thaw/issues/820)
* support detaching tabs, results, ER diagrams, and notebooks ([#1066](https://github.com/Technarion-Oy/thaw/issues/1066)) ([ecd49a0](https://github.com/Technarion-Oy/thaw/commit/ecd49a01686e9ca41b92bb4641212c39efa350b6)), closes [#1047](https://github.com/Technarion-Oy/thaw/issues/1047)

## [0.10.1](https://github.com/Technarion-Oy/thaw/compare/v0.10.0...v0.10.1) (2026-11-22)


### Bug Fixes

* Install gcc explicitly for race-enabled unit tests ([#1028](https://github.com/Technarion-Oy/thaw/issues/1028)) ([0166836](https://github.com/Technarion-Oy/thaw/commit/0166836c53dbdeaf520eb28a2145586b8ec99922)), closes [#1027](https://github.com/Technarion-Oy/thaw/issues/1027)
* Update go toolchain directive to v1.26.11 [SECURITY] ([#1025](https://github.com/Technarion-Oy/thaw/issues/1025)) ([f2a58fd](https://github.com/Technarion-Oy/thaw/commit/f2a58fda0cf7a854d3ee8c28fa9df1f42756b8ec))
* Update module go.opentelemetry.io/otel/trace to v1.47.0 [SECURITY] ([#1027](https://github.com/Technarion-Oy/thaw/issues/1027)) ([a169cef](https://github.com/Technarion-Oy/thaw/commit/a169cef3ab0f3ff79520b0034318f69d))
* Update module golang.org/x/crypto to v0.59.0 [SECURITY] ([#1026](https://github.com/Technarion-Oy/thaw/issues/1026)) ([e161ff3](https://github.com/Technarion-Oy/thaw/commit/e161ff3a86899707029f06177b36e53a61302b10))

# [0.10.0](https://github.com/Technarion-Oy/thaw/compare/v0.9.3...v0.10.0) (2026-11-08)


### Bug Fixes

* Constrain MCP execution mode dropdown width ([#1013](https://github.com/Technarion-Oy/thaw/issues/1013)) ([d814b00](https://github.com/Technarion-Oy/thaw/commit/d814b00c1daa4013477b0dfb8cf55cc513d17288)), closes [#1011](https://github.com/Technarion-Oy/thaw/issues/1011)
* Restore modal drag cursor after antd v6 class rename ([#1023](https://github.com/Technarion-Oy/thaw/issues/1023)) ([64cba4e](https://github.com/Technarion-Oy/thaw/commit/64cba4edd6ec07a1cb904960efe8e9244aab3fc4)), closes [#1022](https://github.com/Technarion-Oy/thaw/issues/1022) [#572](https://github.com/Technarion-Oy/thaw/issues/572)
* Update module github.com/klauspost/compress to v1.20.2 [SECURITY] ([#1017](https://github.com/Technarion-Oy/thaw/issues/1017)) ([e85b33f](https://github.com/Technarion-Oy/thaw/commit/e85b33fcd1df2bfb6ec763d9d46c8af70aca5fa1))
* Update module github.com/labstack/echo/v4 to v4.16.3 [SECURITY] ([#1008](https://github.com/Technarion-Oy/thaw/issues/1008)) ([8d1f595](https://github.com/Technarion-Oy/thaw/commit/8d1f5950035fc7050f03a2918733046695ece703))
* Update module golang.org/x/net to v0.62.0 [SECURITY] ([#1007](https://github.com/Technarion-Oy/thaw/issues/1007)) ([e2c1c4b](https://github.com/Technarion-Oy/thaw/commit/e2c1c4b9a836f6fd1a73b7b97d02be534f676a59))


### Features

* Dynamic table refresh history view ([#1010](https://github.com/Technarion-Oy/thaw/issues/1010)) ([8c9ca6a](https://github.com/Technarion-Oy/thaw/commit/8c9ca6ac308c9815e90237fc42998b2e8a6de120)), closes [#1005](https://github.com/Technarion-Oy/thaw/issues/1005)
* Expose the full ALTER DYNAMIC TABLE surface in the sidebar ([#1014](https://github.com/Technarion-Oy/thaw/issues/1014)) ([398bc33](https://github.com/Technarion-Oy/thaw/commit/398bc33e72d20311fb15dc255169acf7d71bfeb5)), closes [#1012](https://github.com/Technarion-Oy/thaw/issues/1012)
* Expose the full ALTER TABLE surface in the sidebar ([#1016](https://github.com/Technarion-Oy/thaw/issues/1016)) ([8e76da5](https://github.com/Technarion-Oy/thaw/commit/8e76da500e56a326bfc96308f5b39d9af5c2eb32)), closes [#1015](https://github.com/Technarion-Oy/thaw/issues/1015) [#1014](https://github.com/Technarion-Oy/thaw/issues/1014)
* Field tooltips for cloud-specific integration fields ([#1020](https://github.com/Technarion-Oy/thaw/issues/1020)) ([a879b0f](https://github.com/Technarion-Oy/thaw/commit/a879b0f58829bcf81b90ca7ca2767095d7647fa0)), closes [#1018](https://github.com/Technarion-Oy/thaw/issues/1018)
* MCP tools to inspect and fill the open create dialog ([#1019](https://github.com/Technarion-Oy/thaw/issues/1019)) ([#1021](https://github.com/Technarion-Oy/thaw/issues/1021)) ([d101479](https://github.com/Technarion-Oy/thaw/commit/d10147984ccc1fa632d79f906a5efb26a541fbeb))

## [0.9.3](https://github.com/Technarion-Oy/thaw/compare/v0.9.2...v0.9.3) (2026-10-25)


### Bug Fixes

* Update go toolchain directive to v1.26.10 [SECURITY] ([#1002](https://github.com/Technarion-Oy/thaw/issues/1002)) ([64c3806](https://github.com/Technarion-Oy/thaw/commit/64c38067f98ebc9b68a0bf9b7e5269633b12dda0))
* Update module github.com/labstack/echo/v4 to v4.16.1 [SECURITY] ([#1003](https://github.com/Technarion-Oy/thaw/issues/1003)) ([18eee34](https://github.com/Technarion-Oy/thaw/commit/18eee3454ccb242ed66d95fc9ed79eecd80de8c8))

## [0.9.2](https://github.com/Technarion-Oy/thaw/compare/v0.9.1...v0.9.2) (2026-10-10)


### Bug Fixes

* Update go toolchain directive to v1.26.9 [SECURITY] ([#991](https://github.com/Technarion-Oy/thaw/issues/991)) ([ecc916d](https://github.com/Technarion-Oy/thaw/commit/ecc916dd8a1396b8bd711d4fe1bbcceabf627c06))
* Update module golang.org/x/net to v0.60.0 [SECURITY] ([#992](https://github.com/Technarion-Oy/thaw/issues/992)) ([67afb23](https://github.com/Technarion-Oy/thaw/commit/67afb23d9964d3c4912bcee11866f0831d4db8a6))

## [0.9.1](https://github.com/Technarion-Oy/thaw/compare/v0.9.0...v0.9.1) (2026-10-04)


### Bug Fixes

* add missing "Create Schema…" to database context menu ([#989](https://github.com/Technarion-Oy/thaw/issues/989)) ([0dc43c9](https://github.com/Technarion-Oy/thaw/commit/0dc43c9b24440fb39a8d3134d05a30662f572d09)), closes [#988](https://github.com/Technarion-Oy/thaw/issues/988)

# [0.9.0](https://github.com/Technarion-Oy/thaw/compare/v0.8.0...v0.9.0) (2026-10-04)


### Bug Fixes

* Align compute pool grammar rules with Snowflake docs ([#947](https://github.com/Technarion-Oy/thaw/issues/947)) ([fcbc590](https://github.com/Technarion-Oy/thaw/commit/fcbc59087de5ad7a2048344a30927dcce935f5e5))


### Features

* add "Copy selection" to the result grid context menu ([#986](https://github.com/Technarion-Oy/thaw/issues/986)) ([c98130a](https://github.com/Technarion-Oy/thaw/commit/c98130abbfe69aa92892e2b3674b60216f8081c6)), closes [#984](https://github.com/Technarion-Oy/thaw/issues/984)
* Compute Pools tab — create, alter, suspend/resume, stop all, nodes, instance families ([#950](https://github.com/Technarion-Oy/thaw/issues/950)) ([b8855b4](https://github.com/Technarion-Oy/thaw/commit/b8855b479dbe36e9aeaeae51905b724d4f690980)), closes [#941](https://github.com/Technarion-Oy/thaw/issues/941)
* editable Integration Properties modal ([#964](https://github.com/Technarion-Oy/thaw/issues/964)) ([ece451c](https://github.com/Technarion-Oy/thaw/commit/ece451c93dfd9c264662cd1293beb3a5675c1a50)), closes [#961](https://github.com/Technarion-Oy/thaw/issues/961)
* Form | YAML editors for SPCS specifications ([#963](https://github.com/Technarion-Oy/thaw/issues/963)) ([5ae4ac8](https://github.com/Technarion-Oy/thaw/commit/5ae4ac8c3b59b7364a30685559c2566c1c6ec092)), closes [#958](https://github.com/Technarion-Oy/thaw/issues/958)
* Images and Gateways tabs — account-wide lists over the existing modals ([#956](https://github.com/Technarion-Oy/thaw/issues/956)) ([a9b5daa](https://github.com/Technarion-Oy/thaw/commit/a9b5daa54d391eaddb9b788b9c644b6fdc38b16d)), closes [#943](https://github.com/Technarion-Oy/thaw/issues/943)
* Jobs tab — Run Job dialog (EXECUTE [INFERENCE] JOB SERVICE) and job list ([#953](https://github.com/Technarion-Oy/thaw/issues/953)) ([668862a](https://github.com/Technarion-Oy/thaw/commit/668862a507eb3290e076651d417e3017fa704e0d)), closes [#942](https://github.com/Technarion-Oy/thaw/issues/942)
* Service properties — instances, volumes, service roles, redeploy ([#949](https://github.com/Technarion-Oy/thaw/issues/949)) ([1c04a95](https://github.com/Technarion-Oy/thaw/commit/1c04a959b4ac1e25d84538a1942a07c998f18854)), closes [#940](https://github.com/Technarion-Oy/thaw/issues/940)
* Services tab — account-wide service list with lifecycle actions ([#957](https://github.com/Technarion-Oy/thaw/issues/957)) ([8e5559d](https://github.com/Technarion-Oy/thaw/commit/8e5559dd9ceb946a2ebba98c328d3ba2b622a2f0))
* Snapshots — SNAPSHOT object kind, create/properties/drop/undrop, and Snapshots tab ([#960](https://github.com/Technarion-Oy/thaw/issues/960)) ([2175bde](https://github.com/Technarion-Oy/thaw/commit/2175bde9531808c93fe8563e7d2a5f7ab704c099)), closes [#945](https://github.com/Technarion-Oy/thaw/issues/945)
* Snowpark Container Services submenu and dialog shell ([#948](https://github.com/Technarion-Oy/thaw/issues/948)) ([1d8282a](https://github.com/Technarion-Oy/thaw/commit/1d8282ad808ec53332adcafa8312da6b4d154d19)), closes [#939](https://github.com/Technarion-Oy/thaw/issues/939) [#945](https://github.com/Technarion-Oy/thaw/issues/945) [944/#945](https://github.com/Technarion-Oy/thaw/issues/945) [#939](https://github.com/Technarion-Oy/thaw/issues/939)
* Snowpark Container Services tools ([#962](https://github.com/Technarion-Oy/thaw/issues/962)) ([f546f82](https://github.com/Technarion-Oy/thaw/commit/f546f82152a1d5d5c3580f93a4c5415bd8017f98)), closes [#946](https://github.com/Technarion-Oy/thaw/issues/946) [#945](https://github.com/Technarion-Oy/thaw/issues/945)


### Performance Improvements

* cap Quick Chart at 2,000 sampled rows ([#985](https://github.com/Technarion-Oy/thaw/issues/985)) ([cb75f74](https://github.com/Technarion-Oy/thaw/commit/cb75f746d4dda3df79be8e93096ae3b1be9fd415)), closes [#983](https://github.com/Technarion-Oy/thaw/issues/983)

# [0.8.0](https://github.com/Technarion-Oy/thaw/compare/v0.7.1...v0.8.0) (2026-09-20)


### Bug Fixes

* false column-not-found warnings (CTAS, comma FROM, CREATE TASK) ([#917](https://github.com/Technarion-Oy/thaw/issues/917)) ([d91629d](https://github.com/Technarion-Oy/thaw/commit/d91629d6128276797a4564e50af489e782e71edf)), closes [#916](https://github.com/Technarion-Oy/thaw/issues/916) [#916](https://github.com/Technarion-Oy/thaw/issues/916)
* no cmd-hover DDL link for objects that don't exist ([#919](https://github.com/Technarion-Oy/thaw/issues/919)) ([92f0486](https://github.com/Technarion-Oy/thaw/commit/92f0486fc2b916c35f303429d9c39aae367a4939)), closes [#918](https://github.com/Technarion-Oy/thaw/issues/918) [#717](https://github.com/Technarion-Oy/thaw/issues/717) [#920](https://github.com/Technarion-Oy/thaw/issues/920)
* no hover/DDL link inside comments; quoted names case-sensitive ([#922](https://github.com/Technarion-Oy/thaw/issues/922)) ([ffa10d4](https://github.com/Technarion-Oy/thaw/commit/ffa10d44c6e2fbe199256d9eed79ca4a788aea80)), closes [#918](https://github.com/Technarion-Oy/thaw/issues/918)
* sanitise AI inline completions before inserting them ([#932](https://github.com/Technarion-Oy/thaw/issues/932)) ([6223af1](https://github.com/Technarion-Oy/thaw/commit/6223af16a413ad14a71124904abf8529bd1c4742))


### Features

* editor context menu → open the object's Properties modal ([#923](https://github.com/Technarion-Oy/thaw/issues/923)) ([70e9053](https://github.com/Technarion-Oy/thaw/commit/70e905376ad6bbb86c5ee431cb5383fd81bb0485)), closes [#717](https://github.com/Technarion-Oy/thaw/issues/717) [#920](https://github.com/Technarion-Oy/thaw/issues/920)
* schema-aware AI inline completions ([#925](https://github.com/Technarion-Oy/thaw/issues/925)) ([cbc8dae](https://github.com/Technarion-Oy/thaw/commit/cbc8daee9379b0b4257a277d64570a2aa215e21d)), closes [#919](https://github.com/Technarion-Oy/thaw/issues/919) [#922](https://github.com/Technarion-Oy/thaw/issues/922) [#762](https://github.com/Technarion-Oy/thaw/issues/762)

## [0.7.1](https://github.com/Technarion-Oy/thaw/compare/v0.7.0...v0.7.1) (2026-09-06)


### Bug Fixes

* Update module golang.org/x/crypto to v0.56.0 [SECURITY] ([#915](https://github.com/Technarion-Oy/thaw/issues/915)) ([dbf07d0](https://github.com/Technarion-Oy/thaw/commit/dbf07d098f1e0183438e8f3b541e60c3e4dede80))

# [0.7.0](https://github.com/Technarion-Oy/thaw/compare/v0.6.3...v0.7.0) (2026-08-30)


### Bug Fixes

* Update module github.com/labstack/echo/v4 to v4.15.3 [SECURITY] ([#910](https://github.com/Technarion-Oy/thaw/issues/910)) ([08005c6](https://github.com/Technarion-Oy/thaw/commit/08005c6ae7b9802e53da4a96835dbd145f0978e9))


### Features

* drive CREATE SEMANTIC VIEW from a structured form ([#913](https://github.com/Technarion-Oy/thaw/issues/913)) ([9b035c7](https://github.com/Technarion-Oy/thaw/commit/9b035c7490c07f9dd9e6e8b203610a3d9e50077a))
* filter Object Summaries by type, schema, and empty tables ([#909](https://github.com/Technarion-Oy/thaw/issues/909)) ([9be63b2](https://github.com/Technarion-Oy/thaw/commit/9be63b2fb9594feff6c9f81ee5eb24100e7d8220))
* upport MAX_STALENESS and materialization ALTER operations in semantic view properties ([#914](https://github.com/Technarion-Oy/thaw/issues/914)) ([45d3096](https://github.com/Technarion-Oy/thaw/commit/45d3096a15ca555df96e8da3629834f34aa77d9f)), closes [#912](https://github.com/Technarion-Oy/thaw/issues/912)

## [0.6.3](https://github.com/Technarion-Oy/thaw/compare/v0.6.2...v0.6.3) (2026-08-16)


### Bug Fixes

* drop garble binary obfuscation from all builds ([#907](https://github.com/Technarion-Oy/thaw/issues/907)) ([083185b](https://github.com/Technarion-Oy/thaw/commit/083185b07220f8d5d335dd3b93e393082ae64cff)), closes [#906](https://github.com/Technarion-Oy/thaw/issues/906) [#820](https://github.com/Technarion-Oy/thaw/issues/820)

## [0.6.2](https://github.com/Technarion-Oy/thaw/compare/v0.6.1...v0.6.2) (2026-08-16)


### Bug Fixes

* make THIRD_PARTY_NOTICES.md cover every shipped platform ([#904](https://github.com/Technarion-Oy/thaw/issues/904)) ([96f1662](https://github.com/Technarion-Oy/thaw/commit/96f1662d77ed83cac9e396290e92dbe29a13b75d)), closes [#903](https://github.com/Technarion-Oy/thaw/issues/903)
* pin npm 10 in the Renovate job to match the build toolchain ([#901](https://github.com/Technarion-Oy/thaw/issues/901)) ([6409980](https://github.com/Technarion-Oy/thaw/commit/64099808d81a330901c90541aae391eebe91ea29)), closes [#899](https://github.com/Technarion-Oy/thaw/issues/899) [#895](https://github.com/Technarion-Oy/thaw/issues/895)
* pin the Go toolchain to 1.26.6 to clear six stdlib CVEs ([#906](https://github.com/Technarion-Oy/thaw/issues/906)) ([a8b5eb1](https://github.com/Technarion-Oy/thaw/commit/a8b5eb1d22b9fa8f5366803a65aa91b27b4ce7de)), closes [#900](https://github.com/Technarion-Oy/thaw/issues/900) [#899](https://github.com/Technarion-Oy/thaw/issues/899)
* repair the notices regeneration in Renovate branches ([#895](https://github.com/Technarion-Oy/thaw/issues/895)) ([99bd150](https://github.com/Technarion-Oy/thaw/commit/99bd15035fe76be7d43eff2ee18dc486fe7e6376))
* Update dependency vite to v6 [SECURITY] ([#899](https://github.com/Technarion-Oy/thaw/issues/899)) ([f9473a5](https://github.com/Technarion-Oy/thaw/commit/f9473a5cf23bed50bf7fcb03a48eca3abe8404d2))
* Update module github.com/go-git/go-git/v5 to v5.19.2 [SECURITY] ([#896](https://github.com/Technarion-Oy/thaw/issues/896)) ([3a0d300](https://github.com/Technarion-Oy/thaw/commit/3a0d3005c640619c694b1c24f2847bcf2caa6700))
* Update module github.com/klauspost/compress to v1.18.7 [SECURITY] ([#897](https://github.com/Technarion-Oy/thaw/issues/897)) ([95776fd](https://github.com/Technarion-Oy/thaw/commit/95776fdd9c8bfc538d007fe772263fa9f471f645))
* Update module go.opentelemetry.io/otel to v1.41.0 [SECURITY] ([#898](https://github.com/Technarion-Oy/thaw/issues/898)) ([6ea4207](https://github.com/Technarion-Oy/thaw/commit/6ea42079ac29728bf83bab634bd531436227adec))
* Update module go.opentelemetry.io/otel to v1.42.0 [SECURITY] ([#902](https://github.com/Technarion-Oy/thaw/issues/902)) ([ec5e34b](https://github.com/Technarion-Oy/thaw/commit/ec5e34b98600c4a0996c83db990580c138b74001))
* Update module golang.org/x/mod to v0.40.0 [SECURITY] ([#905](https://github.com/Technarion-Oy/thaw/issues/905)) ([e1e79ba](https://github.com/Technarion-Oy/thaw/commit/e1e79ba7e8c618ec9ad2a51120f7327036958764))

## [0.6.1](https://github.com/Technarion-Oy/thaw/compare/v0.6.0...v0.6.1) (2026-08-02)


### Bug Fixes

* credit AppLaunchFlow for the application icon ([#892](https://github.com/Technarion-Oy/thaw/issues/892)) ([18bf4c2](https://github.com/Technarion-Oy/thaw/commit/18bf4c24e6f89f6aa1993bfac02fcce124342f29))

# [0.6.0](https://github.com/Technarion-Oy/thaw/compare/v0.5.1...v0.6.0) (2026-07-30)


### Bug Fixes

* confirmation dialogs ignore the dark theme ([#884](https://github.com/Technarion-Oy/thaw/issues/884)) ([#887](https://github.com/Technarion-Oy/thaw/issues/887)) ([3e3cb2c](https://github.com/Technarion-Oy/thaw/commit/3e3cb2ca82c44f329b0bc85245bdb0e3bd8f5e20))
* explain Snowpark pip installs that fail on a missing wheel ([#890](https://github.com/Technarion-Oy/thaw/issues/890)) ([dd7e385](https://github.com/Technarion-Oy/thaw/commit/dd7e38593411d3799dffa30ec3ab017342dceeb8))
* git gutter marks last row of a new file as changed ([#886](https://github.com/Technarion-Oy/thaw/issues/886)) ([#888](https://github.com/Technarion-Oy/thaw/issues/888)) ([9e04fcb](https://github.com/Technarion-Oy/thaw/commit/9e04fcb822d04d331fffd257ac939e912b6cbff4)), closes [#530](https://github.com/Technarion-Oy/thaw/issues/530)
* reveal the active tab, close preview tabs on navigate-away ([#891](https://github.com/Technarion-Oy/thaw/issues/891)) ([f9b32cb](https://github.com/Technarion-Oy/thaw/commit/f9b32cb4bd63bcad5e6c6111cda80f58597782a9)), closes [#849](https://github.com/Technarion-Oy/thaw/issues/849)


### Features

* create files and folders inline in the tree, VS Code style ([#878](https://github.com/Technarion-Oy/thaw/issues/878)) ([eff3c83](https://github.com/Technarion-Oy/thaw/commit/eff3c835749a22474a1585c7bf634d26980ab638))
* deploy local Streamlit apps, scaffold from templates, local preview ([#502](https://github.com/Technarion-Oy/thaw/issues/502)) ([#846](https://github.com/Technarion-Oy/thaw/issues/846)) ([14a306e](https://github.com/Technarion-Oy/thaw/commit/14a306efad92082f063d8da7dbbf5dec6d87e057)), closes [#847](https://github.com/Technarion-Oy/thaw/issues/847) [#847](https://github.com/Technarion-Oy/thaw/issues/847) [#847](https://github.com/Technarion-Oy/thaw/issues/847) [#567](https://github.com/Technarion-Oy/thaw/issues/567) [#567](https://github.com/Technarion-Oy/thaw/issues/567) [#847](https://github.com/Technarion-Oy/thaw/issues/847) [#847](https://github.com/Technarion-Oy/thaw/issues/847)
* grey out menu items that need a Snowflake connection ([#879](https://github.com/Technarion-Oy/thaw/issues/879)) ([8c046f3](https://github.com/Technarion-Oy/thaw/commit/8c046f34f471653aa67de3b21ad6829b97f4c56f))
* informative default tab titles, calmer tab strip ([#883](https://github.com/Technarion-Oy/thaw/issues/883)) ([3fd282d](https://github.com/Technarion-Oy/thaw/commit/3fd282d8431a069894721cd8d97de6a6eeebb687))
* unify the file browser git pills, calm the header action strip ([#882](https://github.com/Technarion-Oy/thaw/issues/882)) ([e6fe6fc](https://github.com/Technarion-Oy/thaw/commit/e6fe6fc74796004ba82b1e3285b10608729eb256))

## [0.5.1](https://github.com/Technarion-Oy/thaw/compare/v0.5.0...v0.5.1) (2026-07-26)


### Bug Fixes

* empty folder in the file browser white-screens the app ([#877](https://github.com/Technarion-Oy/thaw/issues/877)) ([96a75d8](https://github.com/Technarion-Oy/thaw/commit/96a75d898f6ca5ff08e4cf5b2d7e41daaf6c12e6)), closes [848/#851](https://github.com/Technarion-Oy/thaw/issues/851)

# [0.5.0](https://github.com/Technarion-Oy/thaw/compare/v0.4.0...v0.5.0) (2026-07-26)


### Bug Fixes

* bump golang.org/x/text to v0.39.0 (GO-2026-5970) ([#834](https://github.com/Technarion-Oy/thaw/issues/834)) ([a7a957d](https://github.com/Technarion-Oy/thaw/commit/a7a957ddcb3c728ea1d259c5e9fc844a67db4fd4))
* correct Windows "Reveal in Explorer" selecting one level up ([#294](https://github.com/Technarion-Oy/thaw/issues/294)) ([#841](https://github.com/Technarion-Oy/thaw/issues/841)) ([0da853e](https://github.com/Technarion-Oy/thaw/commit/0da853e087b13362a4d4f1e5130d5b773a0a7da3)), closes [#293](https://github.com/Technarion-Oy/thaw/issues/293)
* only mention admin locks in feature-disabled warnings when locked ([#832](https://github.com/Technarion-Oy/thaw/issues/832)) ([a0fd6af](https://github.com/Technarion-Oy/thaw/commit/a0fd6af295dce71eec08f51e90a617d653e57265)), closes [#823](https://github.com/Technarion-Oy/thaw/issues/823)
* open Query History "Load in Editor" in a new tab ([#830](https://github.com/Technarion-Oy/thaw/issues/830)) ([#839](https://github.com/Technarion-Oy/thaw/issues/839)) ([3081698](https://github.com/Technarion-Oy/thaw/commit/30816981ec3b248a5bac8ff60409103d89d009e3))
* parse SQL and DDL text with the tokenizer, not substring search ([#819](https://github.com/Technarion-Oy/thaw/issues/819)) ([d6c7b72](https://github.com/Technarion-Oy/thaw/commit/d6c7b7245292815f9580089492299dc6e88ea474)), closes [#816](https://github.com/Technarion-Oy/thaw/issues/816)
* recognize quoted function argument names in SQL diagnostics ([#873](https://github.com/Technarion-Oy/thaw/issues/873)) ([5191e55](https://github.com/Technarion-Oy/thaw/commit/5191e5566ace70a124bb7b2d9ee2d520b2cbb6c8)), closes [#871](https://github.com/Technarion-Oy/thaw/issues/871) [#509](https://github.com/Technarion-Oy/thaw/issues/509) [#705](https://github.com/Technarion-Oy/thaw/issues/705)
* render unicode in JSX instead of literal \uXXXX escapes ([#822](https://github.com/Technarion-Oy/thaw/issues/822)) ([#831](https://github.com/Technarion-Oy/thaw/issues/831)) ([c7eabd2](https://github.com/Technarion-Oy/thaw/commit/c7eabd2975a2a9dbe5a51169ed5671e056c6e141)), closes [#823](https://github.com/Technarion-Oy/thaw/issues/823)
* sidebar bulk actions target only the right-clicked selection ([#867](https://github.com/Technarion-Oy/thaw/issues/867)) ([14344a9](https://github.com/Technarion-Oy/thaw/commit/14344a9867217e3aec990849c362cfacae61bfdb)), closes [#862](https://github.com/Technarion-Oy/thaw/issues/862) [#861](https://github.com/Technarion-Oy/thaw/issues/861)
* sidebar Export DDL opens the export options dialog ([#863](https://github.com/Technarion-Oy/thaw/issues/863)) ([#868](https://github.com/Technarion-Oy/thaw/issues/868)) ([0aa2fb9](https://github.com/Technarion-Oy/thaw/commit/0aa2fb9952d895237b63b7c07ba9eee8cee6c3b6))
* sync Leaflet size in GeoMapView to fix Windows map misrender ([#828](https://github.com/Technarion-Oy/thaw/issues/828)) ([#837](https://github.com/Technarion-Oy/thaw/issues/837)) ([3923daa](https://github.com/Technarion-Oy/thaw/commit/3923daa73a2492f7ba12e58e7be612777b2d83bd))
* treat INFORMATION_SCHEMA as read-only in the sidebar ([#854](https://github.com/Technarion-Oy/thaw/issues/854)) ([#856](https://github.com/Technarion-Oy/thaw/issues/856)) ([6beb613](https://github.com/Technarion-Oy/thaw/commit/6beb6134d05061cb236fafcc2bc6ae1b4df4ed77))
* use the shared tokenizer for SQL and identifier matching ([#817](https://github.com/Technarion-Oy/thaw/issues/817)) ([7c77b8b](https://github.com/Technarion-Oy/thaw/commit/7c77b8b7a0a38b776f6096ecbc4a638dfc42a90c))


### Features

* advanced object-browser search (regex + type filter) on an account-wide backend query ([#855](https://github.com/Technarion-Oy/thaw/issues/855)) ([#857](https://github.com/Technarion-Oy/thaw/issues/857)) ([4ae3a56](https://github.com/Technarion-Oy/thaw/commit/4ae3a5641a0d3aff8627d8ead4e1a2ad53ae6ffc))
* configurable file naming and grouping for overloaded functions/procedures in DDL export ([#869](https://github.com/Technarion-Oy/thaw/issues/869)) ([9c141a9](https://github.com/Technarion-Oy/thaw/commit/9c141a994d8853d91eacdb6c878863ea800b587d)), closes [#864](https://github.com/Technarion-Oy/thaw/issues/864) [#863](https://github.com/Technarion-Oy/thaw/issues/863)
* create folders/files at the file-explorer root ([#848](https://github.com/Technarion-Oy/thaw/issues/848)) ([#851](https://github.com/Technarion-Oy/thaw/issues/851)) ([8c740e0](https://github.com/Technarion-Oy/thaw/commit/8c740e0298f9d600da93b6622def12179476ee91))
* export function/procedure bodies as dollar-quoted ($$…$$) ([#870](https://github.com/Technarion-Oy/thaw/issues/870)) ([eb8d7aa](https://github.com/Technarion-Oy/thaw/commit/eb8d7aa1942c471554524f7ea0b75dee4cd10e11)), closes [#865](https://github.com/Technarion-Oy/thaw/issues/865)
* insert placeholders at the caret in the DDL export path template ([#872](https://github.com/Technarion-Oy/thaw/issues/872)) ([13a00b4](https://github.com/Technarion-Oy/thaw/commit/13a00b4aef9ad0715ff0ab7603bc173ce5942701)), closes [#866](https://github.com/Technarion-Oy/thaw/issues/866)
* manage ALTER USER variants (reset/rename/abort, policies, tags, MFA, delegated auth) in User Properties ([#826](https://github.com/Technarion-Oy/thaw/issues/826)) ([#835](https://github.com/Technarion-Oy/thaw/issues/835)) ([c7ec227](https://github.com/Technarion-Oy/thaw/commit/c7ec2278f0802e74a8cc8573b6620afffa54f219))
* manage key-pair auth (both RSA slots, rotate/remove) in User Properties ([#833](https://github.com/Technarion-Oy/thaw/issues/833)) ([06af4d8](https://github.com/Technarion-Oy/thaw/commit/06af4d84ec9c94bbe0558b41042557ecbfb08793)), closes [#824](https://github.com/Technarion-Oy/thaw/issues/824)
* modern one-click Windows NSIS installer ([#843](https://github.com/Technarion-Oy/thaw/issues/843)) ([093c818](https://github.com/Technarion-Oy/thaw/commit/093c81842a1478cb8ea6cae304de292d26e5973a))
* more Query History filters (status, type, duration, database/schema) ([#827](https://github.com/Technarion-Oy/thaw/issues/827)) ([#836](https://github.com/Technarion-Oy/thaw/issues/836)) ([60e71ac](https://github.com/Technarion-Oy/thaw/commit/60e71aca6d2b43ec1b653653c3e408f5049f4e15))
* multi-select database nodes in the sidebar tree ([#861](https://github.com/Technarion-Oy/thaw/issues/861)) ([57abd25](https://github.com/Technarion-Oy/thaw/commit/57abd25644411e8aeb260cac63c02897433332f1))
* show full tab title tooltip when truncated in Active Files panel ([#829](https://github.com/Technarion-Oy/thaw/issues/829)) ([#838](https://github.com/Technarion-Oy/thaw/issues/838)) ([824abe4](https://github.com/Technarion-Oy/thaw/commit/824abe463ff18888072b45efdd87d0c93d859c47))
* tags editor in Properties modals for all taggable object types ([#850](https://github.com/Technarion-Oy/thaw/issues/850)) ([#853](https://github.com/Technarion-Oy/thaw/issues/853)) ([f5f9a6f](https://github.com/Technarion-Oy/thaw/commit/f5f9a6ffd521e6174aa3224652e88d3cab4bc283))
* VS Code-style preview tabs from the file browser ([#849](https://github.com/Technarion-Oy/thaw/issues/849)) ([#852](https://github.com/Technarion-Oy/thaw/issues/852)) ([a628e07](https://github.com/Technarion-Oy/thaw/commit/a628e07b4bbd73ddf4490f3a43cf95950d057fb5))


### Performance Improvements

* cull off-screen ER nodes and make minimap toggleable ([#842](https://github.com/Technarion-Oy/thaw/issues/842)) ([ba3f860](https://github.com/Technarion-Oy/thaw/commit/ba3f8605ce3ec6f569eccdfdb55ce6856cf706bf)), closes [#821](https://github.com/Technarion-Oy/thaw/issues/821) [#2](https://github.com/Technarion-Oy/thaw/issues/2) [#1](https://github.com/Technarion-Oy/thaw/issues/1) [#3](https://github.com/Technarion-Oy/thaw/issues/3) [#821](https://github.com/Technarion-Oy/thaw/issues/821)

# [0.4.0](https://github.com/Technarion-Oy/thaw/compare/v0.3.1...v0.4.0) (2026-07-19)


### Bug Fixes

* accept CLUSTER BY before the column list in CREATE TABLE ([#776](https://github.com/Technarion-Oy/thaw/issues/776)) ([#778](https://github.com/Technarion-Oy/thaw/issues/778)) ([7cb75d5](https://github.com/Technarion-Oy/thaw/commit/7cb75d5dba12e3f5b86bad1a5f410db0f0e07789))
* add Create Table… entry to Tables folder context menu ([#785](https://github.com/Technarion-Oy/thaw/issues/785)) ([#786](https://github.com/Technarion-Oy/thaw/issues/786)) ([88ad66c](https://github.com/Technarion-Oy/thaw/commit/88ad66c81a4b401d822c1d04abaa92db64d75b75))
* allow unselecting in-progress boolean edits in Properties modals ([#771](https://github.com/Technarion-Oy/thaw/issues/771)) ([30f87fc](https://github.com/Technarion-Oy/thaw/commit/30f87fcb13b76ae2bc1d4f6133782044f1a63a60)), closes [#519](https://github.com/Technarion-Oy/thaw/issues/519)
* clarify "Configure AI" menu item as inline completions ([#799](https://github.com/Technarion-Oy/thaw/issues/799)) ([4734599](https://github.com/Technarion-Oy/thaw/commit/473459964fac6aaa8c92ee4e10d4bb5d545099b8)), closes [#798](https://github.com/Technarion-Oy/thaw/issues/798)
* clarify get_explain_diagnostics "lighter" description ([#801](https://github.com/Technarion-Oy/thaw/issues/801)) ([a9dd60a](https://github.com/Technarion-Oy/thaw/commit/a9dd60ad598b8bff95a7244f5be967967a2c3666)), closes [#366](https://github.com/Technarion-Oy/thaw/issues/366)
* clear SQL diagnostics false positives ([#793](https://github.com/Technarion-Oy/thaw/issues/793)) ([#794](https://github.com/Technarion-Oy/thaw/issues/794)) ([443254f](https://github.com/Technarion-Oy/thaw/commit/443254fac30157dc7191f50eac0c305a6f89e671))
* correct ApplySqlCasing mock path in sqlFormatter.test.ts ([#528](https://github.com/Technarion-Oy/thaw/issues/528)) ([#787](https://github.com/Technarion-Oy/thaw/issues/787)) ([27c22d1](https://github.com/Technarion-Oy/thaw/commit/27c22d18a22aad2e7318e129531ba7c8ef525552))
* eliminate editor typing lag ([#762](https://github.com/Technarion-Oy/thaw/issues/762)) ([#766](https://github.com/Technarion-Oy/thaw/issues/766)) ([d78fa0b](https://github.com/Technarion-Oy/thaw/commit/d78fa0b2ae0b5b40bfc82b516dab1c75528c363d))
* enable MFA-token caching + auth hardening ([#804](https://github.com/Technarion-Oy/thaw/issues/804)) ([#805](https://github.com/Technarion-Oy/thaw/issues/805)) ([5fa53b9](https://github.com/Technarion-Oy/thaw/commit/5fa53b9c070e2fd3f5b5562628d4ec7bf33d6cc8)), closes [PKCS#8](https://github.com/PKCS/issues/8)
* enforce 30-day log retention via age-based rotation ([#748](https://github.com/Technarion-Oy/thaw/issues/748)) ([03447ac](https://github.com/Technarion-Oy/thaw/commit/03447ac0b46aef50c250f2464778ca38078d5e32)), closes [#747](https://github.com/Technarion-Oy/thaw/issues/747)
* guard App connection state (client/connectParams) with a mutex ([#746](https://github.com/Technarion-Oy/thaw/issues/746)) ([b64f1e1](https://github.com/Technarion-Oy/thaw/commit/b64f1e1adcfc5f495f455ca98b6f2359f9fd3649)), closes [#348](https://github.com/Technarion-Oy/thaw/issues/348) [#4](https://github.com/Technarion-Oy/thaw/issues/4)
* harden MCP manager — header-based token in configs + auth-failure logging ([#781](https://github.com/Technarion-Oy/thaw/issues/781)) ([edac0b7](https://github.com/Technarion-Oy/thaw/commit/edac0b710356c0af284a1872f4854e1f2a83172e)), closes [#364](https://github.com/Technarion-Oy/thaw/issues/364) [#1](https://github.com/Technarion-Oy/thaw/issues/1) [#2](https://github.com/Technarion-Oy/thaw/issues/2) [#3](https://github.com/Technarion-Oy/thaw/issues/3)
* provide per-source-type options in Create Stream modal ([#772](https://github.com/Technarion-Oy/thaw/issues/772)) ([#774](https://github.com/Technarion-Oy/thaw/issues/774)) ([d7bc0a6](https://github.com/Technarion-Oy/thaw/commit/d7bc0a6a925456dc3c853099309ea51ebf0ebdc9))
* reframe MFA connect warning as a recommendation ([#811](https://github.com/Technarion-Oy/thaw/issues/811)) ([dfcc0ee](https://github.com/Technarion-Oy/thaw/commit/dfcc0ee4ea2b1004c65b31e1e149fd33c8a52fdb))
* remove feature-flag toggles for basic functionality ([#567](https://github.com/Technarion-Oy/thaw/issues/567)) ([#808](https://github.com/Technarion-Oy/thaw/issues/808)) ([3bba133](https://github.com/Technarion-Oy/thaw/commit/3bba133c1bb81490b510951e4b354c33ff89defc)), closes [488/#803](https://github.com/Technarion-Oy/thaw/issues/803)
* resolve backup set / backup policy review findings ([#795](https://github.com/Technarion-Oy/thaw/issues/795)) ([#796](https://github.com/Technarion-Oy/thaw/issues/796)) ([a1f17b8](https://github.com/Technarion-Oy/thaw/commit/a1f17b86566c6f4173cd65ddfa32c6033ac8b5fb))
* share diagnostics orchestrator between validate_sql and editor ([#354](https://github.com/Technarion-Oy/thaw/issues/354)) ([#788](https://github.com/Technarion-Oy/thaw/issues/788)) ([ed096d8](https://github.com/Technarion-Oy/thaw/commit/ed096d82acf5f02bad91936a346782c8c0e5a7a4)), closes [#336](https://github.com/Technarion-Oy/thaw/issues/336)
* suppress git gutter for out-of-repo files and fix new-line color ([#530](https://github.com/Technarion-Oy/thaw/issues/530)) ([#763](https://github.com/Technarion-Oy/thaw/issues/763)) ([7935175](https://github.com/Technarion-Oy/thaw/commit/7935175b9ec80fba634479909e724dc3dc397604))
* unblock key-pair auth for keys in macOS TCC folders ([#601](https://github.com/Technarion-Oy/thaw/issues/601)) ([#800](https://github.com/Technarion-Oy/thaw/issues/800)) ([a491b2c](https://github.com/Technarion-Oy/thaw/commit/a491b2cecf2b02051d4fe9905f2c72cd3d4f3104))
* unify object dependencies & references surface ([#518](https://github.com/Technarion-Oy/thaw/issues/518)) ([#790](https://github.com/Technarion-Oy/thaw/issues/790)) ([502b2e1](https://github.com/Technarion-Oy/thaw/commit/502b2e1d7f676fd3ba71a0e1e983f72de0d4e6f4))
* update stale EXPLAIN USING JSON docstrings in queryprofile ([#792](https://github.com/Technarion-Oy/thaw/issues/792)) ([23de20a](https://github.com/Technarion-Oy/thaw/commit/23de20abe332940ec9d4680698896b5f767c9fd4)), closes [#365](https://github.com/Technarion-Oy/thaw/issues/365)
* use sqltok tokenizer for query-type classification ([#806](https://github.com/Technarion-Oy/thaw/issues/806)) ([#807](https://github.com/Technarion-Oy/thaw/issues/807)) ([0bfa82f](https://github.com/Technarion-Oy/thaw/commit/0bfa82febae4f8889d6eeb1d72aa38179e58c353))
* warn on dot-qualified name in USE DATABASE/ROLE/WAREHOUSE ([#765](https://github.com/Technarion-Oy/thaw/issues/765)) ([#768](https://github.com/Technarion-Oy/thaw/issues/768)) ([dbfc0b0](https://github.com/Technarion-Oy/thaw/commit/dbfc0b0d01d3c455f19310fb09fe2b37b45dffd5))
* wrap JSON parse error in TABULAR parse failure path ([#367](https://github.com/Technarion-Oy/thaw/issues/367)) ([#802](https://github.com/Technarion-Oy/thaw/issues/802)) ([950d766](https://github.com/Technarion-Oy/thaw/commit/950d766b5cdc490958eb512323b271495145b32b))


### Features

* add editable Account Parameters view ([#812](https://github.com/Technarion-Oy/thaw/issues/812)) ([#814](https://github.com/Technarion-Oy/thaw/issues/814)) ([a99af1f](https://github.com/Technarion-Oy/thaw/commit/a99af1f0011df5abc047e37fda33287891fcba1f))
* add feature/origin label to query log entries ([#470](https://github.com/Technarion-Oy/thaw/issues/470)) ([#757](https://github.com/Technarion-Oy/thaw/issues/757)) ([b9744a7](https://github.com/Technarion-Oy/thaw/commit/b9744a7306efc8e6d1926d2f5ec15436cd919cc1))
* add tag editing to stream properties modal ([#773](https://github.com/Technarion-Oy/thaw/issues/773)) ([8c79279](https://github.com/Technarion-Oy/thaw/commit/8c79279352696e5440875a8b59fce41ed7167a23)), closes [#770](https://github.com/Technarion-Oy/thaw/issues/770)
* add third-party license acknowledgements to About Thaw ([#775](https://github.com/Technarion-Oy/thaw/issues/775)) ([#779](https://github.com/Technarion-Oy/thaw/issues/779)) ([6b8cb23](https://github.com/Technarion-Oy/thaw/commit/6b8cb23067cbb4491c7c78263641e512ef27dc1e))
* cache schema metadata for MCP diagnostics tools ([#791](https://github.com/Technarion-Oy/thaw/issues/791)) ([1dc5a0e](https://github.com/Technarion-Oy/thaw/commit/1dc5a0e47c85e440d3eaeefe99292b4c1908c198)), closes [#355](https://github.com/Technarion-Oy/thaw/issues/355) [#353](https://github.com/Technarion-Oy/thaw/issues/353) [#336](https://github.com/Technarion-Oy/thaw/issues/336) [#353](https://github.com/Technarion-Oy/thaw/issues/353) [#355](https://github.com/Technarion-Oy/thaw/issues/355)
* cascading context menu for tables in object store ([#751](https://github.com/Technarion-Oy/thaw/issues/751)) ([#753](https://github.com/Technarion-Oy/thaw/issues/753)) ([dbb9e14](https://github.com/Technarion-Oy/thaw/commit/dbb9e14579654631cf87e641b6c32b396a597ffb))
* close/rename/split tabs from the Active Files dropdown ([#769](https://github.com/Technarion-Oy/thaw/issues/769)) ([852e78f](https://github.com/Technarion-Oy/thaw/commit/852e78f3b5928f96fb0444602e4928e29cc08d36)), closes [#767](https://github.com/Technarion-Oy/thaw/issues/767)
* configurable file logging with optional query SQL output ([#467](https://github.com/Technarion-Oy/thaw/issues/467)) ([#749](https://github.com/Technarion-Oy/thaw/issues/749)) ([53908c9](https://github.com/Technarion-Oy/thaw/commit/53908c9655419fc7e5ac70357c6a3f289210428a)), closes [#292](https://github.com/Technarion-Oy/thaw/issues/292)
* Create Notebook option in schema context menu ([#427](https://github.com/Technarion-Oy/thaw/issues/427)) ([#756](https://github.com/Technarion-Oy/thaw/issues/756)) ([d4db641](https://github.com/Technarion-Oy/thaw/commit/d4db6413454d6fa37faa4172f544f30b4c377c8a))
* export multiple resultsets to one multi-sheet Excel file ([#777](https://github.com/Technarion-Oy/thaw/issues/777)) ([2858476](https://github.com/Technarion-Oy/thaw/commit/285847641494e8b27dea5f51266c12cf9a954e96)), closes [#532](https://github.com/Technarion-Oy/thaw/issues/532)
* group dropped objects by kind and add iceberg-table undrop ([#491](https://github.com/Technarion-Oy/thaw/issues/491)) ([#783](https://github.com/Technarion-Oy/thaw/issues/783)) ([ab24806](https://github.com/Technarion-Oy/thaw/commit/ab248066cba0339a8833a6b0b8f609fbe096f22b))
* in-app license agreement gate on first launch ([#784](https://github.com/Technarion-Oy/thaw/issues/784)) ([020f386](https://github.com/Technarion-Oy/thaw/commit/020f38636b5ea0b164403d4fd1eb660a3d33f0a5)), closes [#464](https://github.com/Technarion-Oy/thaw/issues/464)
* Insert Row form for single-row table inserts ([#537](https://github.com/Technarion-Oy/thaw/issues/537)) ([#750](https://github.com/Technarion-Oy/thaw/issues/750)) ([b04d569](https://github.com/Technarion-Oy/thaw/commit/b04d569db46bed1d38f3647acb447df85589f972))
* markdown syntax highlighting for opened files ([#755](https://github.com/Technarion-Oy/thaw/issues/755)) ([89c2fa7](https://github.com/Technarion-Oy/thaw/commit/89c2fa787a499935c4e562da4f890e4e61a28db1)), closes [#533](https://github.com/Technarion-Oy/thaw/issues/533)
* notify users when a new Thaw release is available ([#782](https://github.com/Technarion-Oy/thaw/issues/782)) ([79cd5a6](https://github.com/Technarion-Oy/thaw/commit/79cd5a67af703664b06b4980eb7e0e9de03a59e8)), closes [#568](https://github.com/Technarion-Oy/thaw/issues/568) [#568](https://github.com/Technarion-Oy/thaw/issues/568)
* object-level parameters viewer/editor button in object properties ([#815](https://github.com/Technarion-Oy/thaw/issues/815)) ([8e00884](https://github.com/Technarion-Oy/thaw/commit/8e00884a72dc5433f4aa9473884f73bc57312cd3)), closes [#812](https://github.com/Technarion-Oy/thaw/issues/812) [#813](https://github.com/Technarion-Oy/thaw/issues/813)
* searchable, category-grouped built-in function default picker ([#780](https://github.com/Technarion-Oy/thaw/issues/780)) ([92dcbb2](https://github.com/Technarion-Oy/thaw/commit/92dcbb27727934b24fa27f63bb6cc3c4a9c36f11)), closes [#505](https://github.com/Technarion-Oy/thaw/issues/505) [#505](https://github.com/Technarion-Oy/thaw/issues/505)
* store secrets in the OS-native secure store ([#65](https://github.com/Technarion-Oy/thaw/issues/65)) ([#797](https://github.com/Technarion-Oy/thaw/issues/797)) ([f6cd194](https://github.com/Technarion-Oy/thaw/commit/f6cd1944b6f19ed9bd0ab389c3e0f6c1877e5ab5))
* type-appropriate widgets for the Insert Row form ([#754](https://github.com/Technarion-Oy/thaw/issues/754)) ([07a7280](https://github.com/Technarion-Oy/thaw/commit/07a72804601607bf7213a3ff84ef1d369c78e4e8)), closes [#752](https://github.com/Technarion-Oy/thaw/issues/752)
* undo/redo + latest-change highlight for ER Designer ([#558](https://github.com/Technarion-Oy/thaw/issues/558)) ([#745](https://github.com/Technarion-Oy/thaw/issues/745)) ([d8c3329](https://github.com/Technarion-Oy/thaw/commit/d8c332946ac21cf601c4f27e41356e7e307c5481))
* user-configurable file-watcher controls in Preferences ([#488](https://github.com/Technarion-Oy/thaw/issues/488)) ([#803](https://github.com/Technarion-Oy/thaw/issues/803)) ([a53276d](https://github.com/Technarion-Oy/thaw/commit/a53276d07d78dde9cee450a3618dcf7d303230c4)), closes [#485](https://github.com/Technarion-Oy/thaw/issues/485)

## [0.3.1](https://github.com/Technarion-Oy/thaw/compare/v0.3.0...v0.3.1) (2026-07-14)


### Bug Fixes

* validate scalar SQL UDF bodies and warn on missing bind-variable colons ([#509](https://github.com/Technarion-Oy/thaw/issues/509)) ([#744](https://github.com/Technarion-Oy/thaw/issues/744)) ([0136f23](https://github.com/Technarion-Oy/thaw/commit/0136f23e8dcfc9bfa74cd91d621702e031b45273))

# [0.3.0](https://github.com/Technarion-Oy/thaw/compare/v0.2.0...v0.3.0) (2026-07-13)


### Bug Fixes

* add loading indicators when expanding sidebar tree nodes ([#272](https://github.com/Technarion-Oy/thaw/issues/272)) ([6682ce2](https://github.com/Technarion-Oy/thaw/commit/6682ce28234d6329c9896f552486ae6e9174b1ba)), closes [#267](https://github.com/Technarion-Oy/thaw/issues/267)
* apply in-script ALTER TABLE ADD COLUMN to column caches ([#733](https://github.com/Technarion-Oy/thaw/issues/733)) ([9efece4](https://github.com/Technarion-Oy/thaw/commit/9efece42bf59a097144f710d7ee0f933d889039e)), closes [#715](https://github.com/Technarion-Oy/thaw/issues/715)
* base "No database/schema selected" diagnostics on session context ([#689](https://github.com/Technarion-Oy/thaw/issues/689)) ([#695](https://github.com/Technarion-Oy/thaw/issues/695)) ([a5cc69d](https://github.com/Technarion-Oy/thaw/commit/a5cc69dd9cba9b75c3067f994e1cc87a10ad232b))
* bump Go to 1.26.4 to resolve stdlib vulnerabilities ([#359](https://github.com/Technarion-Oy/thaw/issues/359)) ([5dbce6f](https://github.com/Technarion-Oy/thaw/commit/5dbce6f0eeda79a6270366d9a429cb5c139ee980))
* cell detail panel only visible for single-cell selection ([#597](https://github.com/Technarion-Oy/thaw/issues/597)) ([#599](https://github.com/Technarion-Oy/thaw/issues/599)) ([e3a52fe](https://github.com/Technarion-Oy/thaw/commit/e3a52fe0c8249bb895a7c8adfef910f2363b5191))
* clamp cascading object-store submenus to the viewport ([#534](https://github.com/Technarion-Oy/thaw/issues/534)) ([#620](https://github.com/Technarion-Oy/thaw/issues/620)) ([861e062](https://github.com/Technarion-Oy/thaw/commit/861e0628d83477c7b3894731842d333c41657968))
* closing the last tab no longer spawns SQL (n+1) ([#595](https://github.com/Technarion-Oy/thaw/issues/595)) ([#598](https://github.com/Technarion-Oy/thaw/issues/598)) ([24f2688](https://github.com/Technarion-Oy/thaw/commit/24f26882ec5ffa20035fe00b905fd337914ad96c))
* convert diagnostics marker columns from byte to UTF-16 for Monaco ([#735](https://github.com/Technarion-Oy/thaw/issues/735)) ([b5c9026](https://github.com/Technarion-Oy/thaw/commit/b5c9026c71ae1cc091a29afed4fe6effa2d798ca)), closes [#702](https://github.com/Technarion-Oy/thaw/issues/702)
* correct ALTER TABLE ADD and CAST data-type parsing ([#712](https://github.com/Technarion-Oy/thaw/issues/712)) ([#732](https://github.com/Technarion-Oy/thaw/issues/732)) ([fe20cf0](https://github.com/Technarion-Oy/thaw/commit/fe20cf032bdff2590189dd9bfaa9a9b3934b05bb))
* correct CREATE STAGE false positives and add ALTER STAGE diagnostics ([#109](https://github.com/Technarion-Oy/thaw/issues/109)) ([#112](https://github.com/Technarion-Oy/thaw/issues/112)) ([0ae0da9](https://github.com/Technarion-Oy/thaw/commit/0ae0da95e26d7272be5ea1b303467c32afe96f86))
* dbt generator underscore collisions + whitespace-only SQL body ([#547](https://github.com/Technarion-Oy/thaw/issues/547)) ([#580](https://github.com/Technarion-Oy/thaw/issues/580)) ([25e86aa](https://github.com/Technarion-Oy/thaw/commit/25e86aa6c28038ec10183c844f070dd5bdae86bc))
* detect row explosion on equi-joins in EXPLAIN plan linter ([#76](https://github.com/Technarion-Oy/thaw/issues/76)) ([#79](https://github.com/Technarion-Oy/thaw/issues/79)) ([bf6d9e6](https://github.com/Technarion-Oy/thaw/commit/bf6d9e6150d33fc700b516016f1a7d7c14b7b095))
* don't flag word after predicate LIKE as a missing table ([#707](https://github.com/Technarion-Oy/thaw/issues/707)) ([#728](https://github.com/Technarion-Oy/thaw/issues/728)) ([a5ea5a4](https://github.com/Technarion-Oy/thaw/commit/a5ea5a4ef3b340d9ffa7c09cbba9092b0b97f036)), closes [hi#frequency](https://github.com/hi/issues/frequency)
* drag-select first keystroke dropped in editor ([#575](https://github.com/Technarion-Oy/thaw/issues/575)) ([#587](https://github.com/Technarion-Oy/thaw/issues/587)) ([1989cc7](https://github.com/Technarion-Oy/thaw/commit/1989cc7c95f69d29add65e3695b5e51ef58dc4bb))
* eliminate 7 ValidateAntiPatterns false positives ([#710](https://github.com/Technarion-Oy/thaw/issues/710)) ([#738](https://github.com/Technarion-Oy/thaw/issues/738)) ([68f84fd](https://github.com/Technarion-Oy/thaw/commit/68f84fddc9b6dcdaffdd23266af5d748d9078008))
* eliminate false positive warnings in SQL diagnostics ([#129](https://github.com/Technarion-Oy/thaw/issues/129)) ([#130](https://github.com/Technarion-Oy/thaw/issues/130)) ([17a60a6](https://github.com/Technarion-Oy/thaw/commit/17a60a66e53c60b3c194abde649432af8d069e90))
* empty statement error on trailing comment after final semicolon ([#693](https://github.com/Technarion-Oy/thaw/issues/693)) ([#698](https://github.com/Technarion-Oy/thaw/issues/698)) ([83a2b50](https://github.com/Technarion-Oy/thaw/commit/83a2b5002ce0c301ba87514d24504f41ae7a2739))
* false alert with warehouse properties ([#269](https://github.com/Technarion-Oy/thaw/issues/269)) ([c70e773](https://github.com/Technarion-Oy/thaw/commit/c70e7733209e4fb02e6ec320a73a186bfb63fad8)), closes [#262](https://github.com/Technarion-Oy/thaw/issues/262)
* false column warnings for date parts and context parsing for USE statements ([#78](https://github.com/Technarion-Oy/thaw/issues/78)) ([ab49813](https://github.com/Technarion-Oy/thaw/commit/ab49813b2e3b748943460378b88afddfb58cb1ac))
* find-widget tooltips visible + clipboard routes to find/replace boxes ([#593](https://github.com/Technarion-Oy/thaw/issues/593)) ([#594](https://github.com/Technarion-Oy/thaw/issues/594)) ([d22afb9](https://github.com/Technarion-Oy/thaw/commit/d22afb9d1a771a740107ed4840e7d6a82383f220))
* function catalog signature box invisible in light theme ([#565](https://github.com/Technarion-Oy/thaw/issues/565)) ([#607](https://github.com/Technarion-Oy/thaw/issues/607)) ([eebbe70](https://github.com/Technarion-Oy/thaw/commit/eebbe700e1299fe558ff88710a53b353bc72cc66))
* git_get_head_file fails for deleted files ([#371](https://github.com/Technarion-Oy/thaw/issues/371)) ([#627](https://github.com/Technarion-Oy/thaw/issues/627)) ([87c54ea](https://github.com/Technarion-Oy/thaw/commit/87c54ea8a418c3d642a77c809713347197fdccb6))
* handle case-sensitive table names correctly in SQL diagnostics and tooltips ([#124](https://github.com/Technarion-Oy/thaw/issues/124)) ([62d6dd8](https://github.com/Technarion-Oy/thaw/commit/62d6dd8818be9c4cc617d0dba1402828ca8265f9)), closes [#123](https://github.com/Technarion-Oy/thaw/issues/123)
* honor backslash escapes in single-quoted string literals ([#730](https://github.com/Technarion-Oy/thaw/issues/730)) ([66c58ad](https://github.com/Technarion-Oy/thaw/commit/66c58adff40092c044a3086d55b373d72157fb37)), closes [#701](https://github.com/Technarion-Oy/thaw/issues/701) [#701](https://github.com/Technarion-Oy/thaw/issues/701)
* implement colorful object-browser icons and fix font size ([#313](https://github.com/Technarion-Oy/thaw/issues/313)) ([673f6da](https://github.com/Technarion-Oy/thaw/commit/673f6dab067ef4fe241021462e95417cf2179200))
* improve context-aware autocomplete for case-sensitive names and trailing dots ([#71](https://github.com/Technarion-Oy/thaw/issues/71)) ([ef7913b](https://github.com/Technarion-Oy/thaw/commit/ef7913b0bfce18b50678f8672d9971a495e920a6)), closes [#69](https://github.com/Technarion-Oy/thaw/issues/69)
* incorrect sql diagnostics warning for CREATE TASK USING CRON ([#308](https://github.com/Technarion-Oy/thaw/issues/308)) ([8c19309](https://github.com/Technarion-Oy/thaw/commit/8c19309f10b9521241517820ff46998c29c73138)), closes [#306](https://github.com/Technarion-Oy/thaw/issues/306)
* keep Connect button always visible in connection dialog ([#271](https://github.com/Technarion-Oy/thaw/issues/271)) ([85d17be](https://github.com/Technarion-Oy/thaw/commit/85d17be6759317da4ba2ccd1186090739791f1a1)), closes [#264](https://github.com/Technarion-Oy/thaw/issues/264)
* lock result set per SQL query tab ([#110](https://github.com/Technarion-Oy/thaw/issues/110)) ([#111](https://github.com/Technarion-Oy/thaw/issues/111)) ([bd46ded](https://github.com/Technarion-Oy/thaw/commit/bd46ded776d1ce463656a1f0fdd744dd18ddd222))
* no false-positive diagnostics for FROM VALUES ([#692](https://github.com/Technarion-Oy/thaw/issues/692)) ([#699](https://github.com/Technarion-Oy/thaw/issues/699)) ([923de4e](https://github.com/Technarion-Oy/thaw/commit/923de4e2f919e99c1277c18192c1a0dce10c8d52))
* no ValidateTablesExist false positives when catalog data is missing ([#709](https://github.com/Technarion-Oy/thaw/issues/709)) ([#740](https://github.com/Technarion-Oy/thaw/issues/740)) ([a295285](https://github.com/Technarion-Oy/thaw/commit/a295285dd3117ad319bcec107e6ab0dc3d9bca5c)), closes [#700](https://github.com/Technarion-Oy/thaw/issues/700)
* omit account name from account-level role GRANT DDL ([#276](https://github.com/Technarion-Oy/thaw/issues/276)) ([ba35b46](https://github.com/Technarion-Oy/thaw/commit/ba35b46156c6cac67aa8ea2b5f1a71f5827974dd)), closes [#265](https://github.com/Technarion-Oy/thaw/issues/265)
* only validate $$ bodies as scripting when they open with BEGIN/DECLARE ([#725](https://github.com/Technarion-Oy/thaw/issues/725)) ([6ff734e](https://github.com/Technarion-Oy/thaw/commit/6ff734edbe3f9fa2e808004952afdf43504bf2dd)), closes [#704](https://github.com/Technarion-Oy/thaw/issues/704) [#704](https://github.com/Technarion-Oy/thaw/issues/704)
* optimize resize handle performance via direct DOM manipulation ([#63](https://github.com/Technarion-Oy/thaw/issues/63)) ([1c662fc](https://github.com/Technarion-Oy/thaw/commit/1c662fc3ab2a5ff61924c265c5cf81fb334dd005)), closes [hi#performance](https://github.com/hi/issues/performance)
* pass role directly to CanCreateUsers/CanManageUsers/CanCreateIntegration ([#245](https://github.com/Technarion-Oy/thaw/issues/245)) ([#246](https://github.com/Technarion-Oy/thaw/issues/246)) ([40f791e](https://github.com/Technarion-Oy/thaw/commit/40f791eb9f863b7af7d7b2d1a55c0cabefc98348))
* persist MCP session port and token across restarts ([#381](https://github.com/Technarion-Oy/thaw/issues/381)) ([51afcbb](https://github.com/Technarion-Oy/thaw/commit/51afcbb8d1b92827ea80fc49430c1b8c76b64b60)), closes [#380](https://github.com/Technarion-Oy/thaw/issues/380)
* pre-fetch schema metadata for USE statements in SQL editor ([#81](https://github.com/Technarion-Oy/thaw/issues/81)) ([214bb83](https://github.com/Technarion-Oy/thaw/commit/214bb830afb07ad729eca4f387926dfc1459727e))
* prevent app crashes when mapping empty lists ([#125](https://github.com/Technarion-Oy/thaw/issues/125)) ([#126](https://github.com/Technarion-Oy/thaw/issues/126)) ([d4699bb](https://github.com/Technarion-Oy/thaw/commit/d4699bbb802aab7f73f3d01f240c6de5ee45bd89))
* prevent row-number column from stretching in table-layout: fixed ([#300](https://github.com/Technarion-Oy/thaw/issues/300)) ([0c8fe3b](https://github.com/Technarion-Oy/thaw/commit/0c8fe3b795ba566ec4cae0b5f408179ac71765c0)), closes [#299](https://github.com/Technarion-Oy/thaw/issues/299)
* produce diagnostics for bare SELECT without FROM clause ([#303](https://github.com/Technarion-Oy/thaw/issues/303)) ([fb4ad8e](https://github.com/Technarion-Oy/thaw/commit/fb4ad8e251005283d138c5299fefd9711e7f327b)), closes [#301](https://github.com/Technarion-Oy/thaw/issues/301)
* query history defaults to current user/today + session drill-down ([#570](https://github.com/Technarion-Oy/thaw/issues/570)) ([#573](https://github.com/Technarion-Oy/thaw/issues/573)) ([c4dfc19](https://github.com/Technarion-Oy/thaw/commit/c4dfc19c71aaf68dc3e00ceaf383afa88436a6eb))
* quote bare identifiers in DROP/SHOW DDL and dedupe helpers ([#526](https://github.com/Technarion-Oy/thaw/issues/526)) ([38ab495](https://github.com/Technarion-Oy/thaw/commit/38ab4950bc01f2091da37c9c0d061379f3895fa1))
* re-probe warehouse metering permission on connect ([#270](https://github.com/Technarion-Oy/thaw/issues/270)) ([66118bb](https://github.com/Technarion-Oy/thaw/commit/66118bbbbd612a95a7dc9dacb6583a9cbb174807)), closes [#263](https://github.com/Technarion-Oy/thaw/issues/263)
* rebase diagnostic marker columns for mid-line and multi-line/comment failures ([#741](https://github.com/Technarion-Oy/thaw/issues/741)) ([810b85c](https://github.com/Technarion-Oy/thaw/commit/810b85ce79db89703919244fcc205c9c0021feed)), closes [#703](https://github.com/Technarion-Oy/thaw/issues/703) [#702](https://github.com/Technarion-Oy/thaw/issues/702) [#703](https://github.com/Technarion-Oy/thaw/issues/703)
* recognize implicit (AS-less) column aliases in diagnostics ([#739](https://github.com/Technarion-Oy/thaw/issues/739)) ([fb6dbc1](https://github.com/Technarion-Oy/thaw/commit/fb6dbc1912ab82b2c1a4a4eeb4a88a9507728702)), closes [#713](https://github.com/Technarion-Oy/thaw/issues/713)
* recognize paren-less SELECT * EXCLUDE contextually ([#714](https://github.com/Technarion-Oy/thaw/issues/714)) ([#729](https://github.com/Technarion-Oy/thaw/issues/729)) ([d6d0d17](https://github.com/Technarion-Oy/thaw/commit/d6d0d17389bbbde35be2c1c193c9c6a7128e5a2f))
* reduce oversized frames/borders on sidebar panels ([#256](https://github.com/Technarion-Oy/thaw/issues/256)) ([35f245f](https://github.com/Technarion-Oy/thaw/commit/35f245fef07b41cb670cc88ca966c696974fe6d1)), closes [#249](https://github.com/Technarion-Oy/thaw/issues/249)
* refresh create integration permission on connection and on reload ([#92](https://github.com/Technarion-Oy/thaw/issues/92)) ([e4693b6](https://github.com/Technarion-Oy/thaw/commit/e4693b61bc881dc25777838666fe52eede917a5a)), closes [#90](https://github.com/Technarion-Oy/thaw/issues/90)
* refresh open editor tabs when their file changes on disk ([#590](https://github.com/Technarion-Oy/thaw/issues/590)) ([#591](https://github.com/Technarion-Oy/thaw/issues/591)) ([fa6a8c5](https://github.com/Technarion-Oy/thaw/commit/fa6a8c536da82c96fa1391198463ad483f01b857))
* register TIMESTAMP synonyms and FILE data type ([#711](https://github.com/Technarion-Oy/thaw/issues/711)) ([#726](https://github.com/Technarion-Oy/thaw/issues/726)) ([317b775](https://github.com/Technarion-Oy/thaw/commit/317b775cc332e6baf65dcc1dab9156d0d74468ca))
* remove duplicate Modify menu item for SECRET objects ([#274](https://github.com/Technarion-Oy/thaw/issues/274)) ([3a67267](https://github.com/Technarion-Oy/thaw/commit/3a672674d65b6e6de330e6bc60a9b3351d2b28b6)), closes [#273](https://github.com/Technarion-Oy/thaw/issues/273)
* remove INFORMATION_SCHEMA from write/DDL-target schema pickers ([#554](https://github.com/Technarion-Oy/thaw/issues/554)) ([#616](https://github.com/Technarion-Oy/thaw/issues/616)) ([76ad72c](https://github.com/Technarion-Oy/thaw/commit/76ad72ccb692efe5f04115cf16418fc9aafab264))
* remove scroll synchronization from side-by-side result grids ([#298](https://github.com/Technarion-Oy/thaw/issues/298)) ([f793e6d](https://github.com/Technarion-Oy/thaw/commit/f793e6d418bb923dd4570a333c69345ce290e743)), closes [#284](https://github.com/Technarion-Oy/thaw/issues/284)
* reopen object store path after refresh ([#493](https://github.com/Technarion-Oy/thaw/issues/493)) ([#494](https://github.com/Technarion-Oy/thaw/issues/494)) ([61fb0af](https://github.com/Technarion-Oy/thaw/commit/61fb0af0230104de6ce0f2ac9e0be89b61b7d625))
* reorganize menu bar ([#566](https://github.com/Technarion-Oy/thaw/issues/566)) ([#586](https://github.com/Technarion-Oy/thaw/issues/586)) ([8226ab6](https://github.com/Technarion-Oy/thaw/commit/8226ab64a63ca41c9e040d1ea29e67d29dd5aef1))
* resolve 3 govulncheck vulnerabilities via dependency bumps ([#650](https://github.com/Technarion-Oy/thaw/issues/650)) ([19960b0](https://github.com/Technarion-Oy/thaw/commit/19960b017c935132f2612a34e37241d5a98d56a3))
* resolve SQL autocompletion issues ([#77](https://github.com/Technarion-Oy/thaw/issues/77)) ([f1e2d4c](https://github.com/Technarion-Oy/thaw/commit/f1e2d4c24885a6a70c7272c131267fa44ffbdd7a)), closes [#74](https://github.com/Technarion-Oy/thaw/issues/74)
* resolve unknown object bug in sql lineage tracing for diamond dependencies ([#132](https://github.com/Technarion-Oy/thaw/issues/132)) ([22a229a](https://github.com/Technarion-Oy/thaw/commit/22a229a60a3ba15e9895a258a7f23b003d165aeb)), closes [#131](https://github.com/Technarion-Oy/thaw/issues/131)
* RM/LS abbreviations and per-statement paren balance in ValidateSyntax ([#723](https://github.com/Technarion-Oy/thaw/issues/723)) ([be70b41](https://github.com/Technarion-Oy/thaw/commit/be70b412b08c55c741e3a4d4b8913108f228318b)), closes [#706](https://github.com/Technarion-Oy/thaw/issues/706)
* sanitise filePath in ExecuteGitFile SQL interpolation ([#330](https://github.com/Technarion-Oy/thaw/issues/330)) ([#625](https://github.com/Technarion-Oy/thaw/issues/625)) ([6422751](https://github.com/Technarion-Oy/thaw/commit/64227519356eec5f4591cf28bbb47992519f33d5))
* scripting-scope false positives — proc args, RETURN builtin(), FOR REVERSE ([#727](https://github.com/Technarion-Oy/thaw/issues/727)) ([eca7512](https://github.com/Technarion-Oy/thaw/commit/eca7512206fe86e5e65167443cff5734494289fe)), closes [#705](https://github.com/Technarion-Oy/thaw/issues/705)
* split-pane diagnostics use each pane's own session context ([#736](https://github.com/Technarion-Oy/thaw/issues/736)) ([6b6f381](https://github.com/Technarion-Oy/thaw/commit/6b6f3818120b3bd7ba2c121268d8f7fb6b10e3cf)), closes [689/#695](https://github.com/Technarion-Oy/thaw/issues/695) [689/#695](https://github.com/Technarion-Oy/thaw/issues/695) [#717](https://github.com/Technarion-Oy/thaw/issues/717)
* sqlgrammar false positives — COPY options, EXECUTE IMMEDIATE $$, LOCATION path, CLUSTER BY LINEAR ([#737](https://github.com/Technarion-Oy/thaw/issues/737)) ([d99992d](https://github.com/Technarion-Oy/thaw/commit/d99992d7f51f7d3f659857a7500d76ae36edaebc)), closes [#716](https://github.com/Technarion-Oy/thaw/issues/716) [#716](https://github.com/Technarion-Oy/thaw/issues/716)
* stage upload allows any file type and a destination path ([#545](https://github.com/Technarion-Oy/thaw/issues/545)) ([#608](https://github.com/Technarion-Oy/thaw/issues/608)) ([4dd1b96](https://github.com/Technarion-Oy/thaw/commit/4dd1b969688174189979497f31f7819f630a9d9e))
* sticky debug bar, live breakpoints, and debugger reliability ([#62](https://github.com/Technarion-Oy/thaw/issues/62)) ([5653d9a](https://github.com/Technarion-Oy/thaw/commit/5653d9ab4be9749940a87e6f37d2888eb6207827))
* stop // line comment from swallowing file:// stage URIs ([#724](https://github.com/Technarion-Oy/thaw/issues/724)) ([63d7821](https://github.com/Technarion-Oy/thaw/commit/63d78211f9795d523577e840d0e65c0bea82d285)), closes [#696](https://github.com/Technarion-Oy/thaw/issues/696) [#700](https://github.com/Technarion-Oy/thaw/issues/700)
* strip ↺ prefix from suggested filename when saving orphaned tabs ([#106](https://github.com/Technarion-Oy/thaw/issues/106)) ([fbb06b7](https://github.com/Technarion-Oy/thaw/commit/fbb06b78291e8dc254968ce6a9854873aab49d5b)), closes [#102](https://github.com/Technarion-Oy/thaw/issues/102)
* supersede in-flight diagnostics runs with a monotonic run token ([#731](https://github.com/Technarion-Oy/thaw/issues/731)) ([e139690](https://github.com/Technarion-Oy/thaw/commit/e139690017eaf47f0ce4a0551e677093f21f9ef9)), closes [#689](https://github.com/Technarion-Oy/thaw/issues/689) [#702](https://github.com/Technarion-Oy/thaw/issues/702) [#717](https://github.com/Technarion-Oy/thaw/issues/717) [#718](https://github.com/Technarion-Oy/thaw/issues/718)
* support implicit joins and CLONE keyword in lineage detection ([#66](https://github.com/Technarion-Oy/thaw/issues/66)) ([25e6a6a](https://github.com/Technarion-Oy/thaw/commit/25e6a6a8f93dc72d7744eb1b8073415cbef14724))
* suppress false positives for multi-CTE names and string-literal identifiers ([#72](https://github.com/Technarion-Oy/thaw/issues/72)) ([#73](https://github.com/Technarion-Oy/thaw/issues/73)) ([62b8658](https://github.com/Technarion-Oy/thaw/commit/62b86584c47fb6078b6f2b94ff83170af3b94022))
* surface AI feature-flag gate and make model test manual ([#473](https://github.com/Technarion-Oy/thaw/issues/473)) ([#624](https://github.com/Technarion-Oy/thaw/issues/624)) ([9d40a31](https://github.com/Technarion-Oy/thaw/commit/9d40a31fa082e5ed714cf45aa7533d3a4c0a9971)), closes [#3](https://github.com/Technarion-Oy/thaw/issues/3) [#1](https://github.com/Technarion-Oy/thaw/issues/1) [#2](https://github.com/Technarion-Oy/thaw/issues/2)
* syntax highlighting + tooltips for geospatial functions ([#691](https://github.com/Technarion-Oy/thaw/issues/691)) ([#697](https://github.com/Technarion-Oy/thaw/issues/697)) ([a0b0b7f](https://github.com/Technarion-Oy/thaw/commit/a0b0b7f53db6872cf831e939db0b505e6a849d86))
* toolbar scales with narrow windows instead of clipping ([#603](https://github.com/Technarion-Oy/thaw/issues/603)) ([#604](https://github.com/Technarion-Oy/thaw/issues/604)) ([36c2f09](https://github.com/Technarion-Oy/thaw/commit/36c2f099761d16b964195a6e1e9f6d49d7d81816))
* track in-script CREATE of special table-likes and streams ([#708](https://github.com/Technarion-Oy/thaw/issues/708)) ([#734](https://github.com/Technarion-Oy/thaw/issues/734)) ([8c7e5b1](https://github.com/Technarion-Oy/thaw/commit/8c7e5b1ccb9cb96a59003aaf06af8d707f17ec60))
* treat // as a line comment in the SQL editor ([#696](https://github.com/Technarion-Oy/thaw/issues/696)) ([7bbafb0](https://github.com/Technarion-Oy/thaw/commit/7bbafb09fed63944b86cd76e36f1849637ce0319)), closes [#690](https://github.com/Technarion-Oy/thaw/issues/690)
* update golang.org/x/crypto to v0.52.0 ([#304](https://github.com/Technarion-Oy/thaw/issues/304)) ([9f8c2cd](https://github.com/Technarion-Oy/thaw/commit/9f8c2cdc0829e4ad543eb7ed6daa37497ecaf301))
* update golang.org/x/net to v0.55.0 ([#307](https://github.com/Technarion-Oy/thaw/issues/307)) ([2b591ad](https://github.com/Technarion-Oy/thaw/commit/2b591ad23b2b2518ed06aeb93b73ccae1e236fdb))
* use ExecDDL for sidebar drop/undrop/rename to preserve open tabs ([#266](https://github.com/Technarion-Oy/thaw/issues/266)) ([c21e73b](https://github.com/Technarion-Oy/thaw/commit/c21e73b99718a3c3973ce4ed4b49281d772943d8)), closes [#260](https://github.com/Technarion-Oy/thaw/issues/260)
* use recursive FSEvents watcher to stop FD exhaustion on macOS ([#485](https://github.com/Technarion-Oy/thaw/issues/485)) ([#489](https://github.com/Technarion-Oy/thaw/issues/489)) ([963a9bf](https://github.com/Technarion-Oy/thaw/commit/963a9bf10a7d41b6b229eb3a4482402849bc5324))
* visible border on View Definition code box in light theme ([#542](https://github.com/Technarion-Oy/thaw/issues/542)) ([#617](https://github.com/Technarion-Oy/thaw/issues/617)) ([9e9abf5](https://github.com/Technarion-Oy/thaw/commit/9e9abf5fc620944b357cf75714a8dda15d6ed04c))


### Features

* Active Files dropdown + tab rename + numbered scratch tabs ([#468](https://github.com/Technarion-Oy/thaw/issues/468)) ([#583](https://github.com/Technarion-Oy/thaw/issues/583)) ([74a3772](https://github.com/Technarion-Oy/thaw/commit/74a3772c3daee5475146ff4eec4b43c41db4bf13))
* add Agent and External Agent support to the object store ([#415](https://github.com/Technarion-Oy/thaw/issues/415)) ([#544](https://github.com/Technarion-Oy/thaw/issues/544)) ([e4c94fe](https://github.com/Technarion-Oy/thaw/commit/e4c94fe699623fa7761dd4e43d30d494d8f83fae))
* add Aggregation Policy support to the object store ([#406](https://github.com/Technarion-Oy/thaw/issues/406)) ([#516](https://github.com/Technarion-Oy/thaw/issues/516)) ([ac31deb](https://github.com/Technarion-Oy/thaw/commit/ac31debd272c23a806abe5db1cabec8952b9ceec))
* add Alert support to the object store ([#391](https://github.com/Technarion-Oy/thaw/issues/391)) + consolidate tag/escape SQL helpers ([#486](https://github.com/Technarion-Oy/thaw/issues/486)) ([bedeea3](https://github.com/Technarion-Oy/thaw/commit/bedeea3b82563302a6cac41ef3c6d3b46eb0f6d8))
* add Authentication Policy support to the object store ([#408](https://github.com/Technarion-Oy/thaw/issues/408)) ([#520](https://github.com/Technarion-Oy/thaw/issues/520)) ([d21c298](https://github.com/Technarion-Oy/thaw/commit/d21c298bcef12815272edb094ba3af64c40dbe74))
* add column context menu in sidebar ([#331](https://github.com/Technarion-Oy/thaw/issues/331)) ([9f8a908](https://github.com/Technarion-Oy/thaw/commit/9f8a908b21ace74f17ffc7a173a757cd5b1cef01)), closes [#320](https://github.com/Technarion-Oy/thaw/issues/320)
* Add configurable session management settings modal ([#268](https://github.com/Technarion-Oy/thaw/issues/268)) ([8ba247f](https://github.com/Technarion-Oy/thaw/commit/8ba247f724c92abe3b70ca79917da72123fa525f))
* add Contact support to the object store ([#421](https://github.com/Technarion-Oy/thaw/issues/421)) ([#553](https://github.com/Technarion-Oy/thaw/issues/553)) ([522533a](https://github.com/Technarion-Oy/thaw/commit/522533a6dda00a9cd340147f573b2e399ea16539))
* add Cortex Search Service support to the object store ([#411](https://github.com/Technarion-Oy/thaw/issues/411)) ([#529](https://github.com/Technarion-Oy/thaw/issues/529)) ([b8e900d](https://github.com/Technarion-Oy/thaw/commit/b8e900d94504bc62327117a44beb8db6c632348a))
* add cross-tab search and replace ([#295](https://github.com/Technarion-Oy/thaw/issues/295)) ([38a9db8](https://github.com/Technarion-Oy/thaw/commit/38a9db8ad530bc523801178b9a96c3b7b0f0c2e1)), closes [#258](https://github.com/Technarion-Oy/thaw/issues/258)
* add Data Metric Function support to the object store ([#403](https://github.com/Technarion-Oy/thaw/issues/403)) ([#512](https://github.com/Technarion-Oy/thaw/issues/512)) ([42639cc](https://github.com/Technarion-Oy/thaw/commit/42639ccf2bd7381b4aed5aaeebf717bc1d4825c4)), closes [#402](https://github.com/Technarion-Oy/thaw/issues/402)
* add Dataset support to the object store ([#419](https://github.com/Technarion-Oy/thaw/issues/419)) ([#551](https://github.com/Technarion-Oy/thaw/issues/551)) ([7a6fde7](https://github.com/Technarion-Oy/thaw/commit/7a6fde7de8575490eea288895cf89c3e6a750590))
* add DBT PROJECT object management in sidebar context menu ([#326](https://github.com/Technarion-Oy/thaw/issues/326)) ([e516692](https://github.com/Technarion-Oy/thaw/commit/e5166925326949e3d508622e85847f68883f74af)), closes [#324](https://github.com/Technarion-Oy/thaw/issues/324)
* add Drop Database/Schema context menu actions in object explorer ([#105](https://github.com/Technarion-Oy/thaw/issues/105)) ([7cf9ffd](https://github.com/Technarion-Oy/thaw/commit/7cf9ffd9fad7d2e71d7b5f3417da2377260cf13c))
* add Dynamic Table support to the object store ([#388](https://github.com/Technarion-Oy/thaw/issues/388)) ([#480](https://github.com/Technarion-Oy/thaw/issues/480)) ([bdc81aa](https://github.com/Technarion-Oy/thaw/commit/bdc81aa7a765709e7088925249ba4962daf4f0e3))
* add Event Table support to the object store ([#401](https://github.com/Technarion-Oy/thaw/issues/401)) ([#507](https://github.com/Technarion-Oy/thaw/issues/507)) ([9eaadbb](https://github.com/Technarion-Oy/thaw/commit/9eaadbb2e1817309864a779628c192ed06b55d4d)), closes [#400](https://github.com/Technarion-Oy/thaw/issues/400)
* add Excel-like grid features ([#280](https://github.com/Technarion-Oy/thaw/issues/280)) ([#285](https://github.com/Technarion-Oy/thaw/issues/285)) ([5c4c237](https://github.com/Technarion-Oy/thaw/commit/5c4c23734ff0de48229c5627fe01c1281c2f615e))
* add Export DDL for Task Graph ([#305](https://github.com/Technarion-Oy/thaw/issues/305)) ([4f5dcaa](https://github.com/Technarion-Oy/thaw/commit/4f5dcaa912a99cf6e20b6994511cd2c2bfb1e798)), closes [#290](https://github.com/Technarion-Oy/thaw/issues/290)
* add extended schema & object discovery MCP tools ([#361](https://github.com/Technarion-Oy/thaw/issues/361)) ([9b9fd78](https://github.com/Technarion-Oy/thaw/commit/9b9fd7859488c04bd8abb42fad3c73975898797f)), closes [#339](https://github.com/Technarion-Oy/thaw/issues/339)
* add External Function support to the object store ([#402](https://github.com/Technarion-Oy/thaw/issues/402)) ([#510](https://github.com/Technarion-Oy/thaw/issues/510)) ([079a066](https://github.com/Technarion-Oy/thaw/commit/079a06696ad4ec5cfc3a692797f0fbe16228788d)), closes [#401](https://github.com/Technarion-Oy/thaw/issues/401)
* add External Table support to the object store ([#389](https://github.com/Technarion-Oy/thaw/issues/389)) ([#481](https://github.com/Technarion-Oy/thaw/issues/481)) ([583812c](https://github.com/Technarion-Oy/thaw/commit/583812c7e8496f04d8426a1788e40f1a96353006)), closes [#388](https://github.com/Technarion-Oy/thaw/issues/388)
* Add feature flag for Snowflake CLI Profile Manager ([#251](https://github.com/Technarion-Oy/thaw/issues/251)) ([8b6b2ec](https://github.com/Technarion-Oy/thaw/commit/8b6b2ec68be87804a330cedda0aa141171f5d3c6)), closes [#250](https://github.com/Technarion-Oy/thaw/issues/250)
* add file format builder to create stage dialogue ([#136](https://github.com/Technarion-Oy/thaw/issues/136)) ([13a38c0](https://github.com/Technarion-Oy/thaw/commit/13a38c09442fdd33fe21daedec777b8b2058c95c))
* add file management context menu to File Browser ([#293](https://github.com/Technarion-Oy/thaw/issues/293)) ([12dbeeb](https://github.com/Technarion-Oy/thaw/commit/12dbeeb9451f229aa51aa116e72415b020b0d502)), closes [#277](https://github.com/Technarion-Oy/thaw/issues/277)
* add file system watcher for auto-refreshing FileBrowser ([#323](https://github.com/Technarion-Oy/thaw/issues/323)) ([a838144](https://github.com/Technarion-Oy/thaw/commit/a8381448be32c0fb9d3195d1a90240bfdf5e40cc)), closes [#321](https://github.com/Technarion-Oy/thaw/issues/321)
* add FormatPreviewTable component accidentally omitted from stage/file-format work ([#187](https://github.com/Technarion-Oy/thaw/issues/187)) ([26eee9c](https://github.com/Technarion-Oy/thaw/commit/26eee9c6be62a9b620c90e0d27c264d89ac0a351)), closes [#136](https://github.com/Technarion-Oy/thaw/issues/136)
* add forward-proxy support for Snowflake connections ([#478](https://github.com/Technarion-Oy/thaw/issues/478)) ([0954582](https://github.com/Technarion-Oy/thaw/commit/09545820d28fc3e9920e4f21df19e04365a6dcaa)), closes [#279](https://github.com/Technarion-Oy/thaw/issues/279)
* add Gateway support to the object store ([#420](https://github.com/Technarion-Oy/thaw/issues/420)) ([#552](https://github.com/Technarion-Oy/thaw/issues/552)) ([02b3a07](https://github.com/Technarion-Oy/thaw/commit/02b3a07b9fbd56c9a914c4232440c80847cddb93))
* add get_er_designer_state and modify_er_designer MCP tools ([#383](https://github.com/Technarion-Oy/thaw/issues/383)) ([c13df2f](https://github.com/Technarion-Oy/thaw/commit/c13df2f22dbfa98172f8f39b3ec7f149e0b33648))
* add Hybrid Table support to the object store ([#400](https://github.com/Technarion-Oy/thaw/issues/400)) ([#504](https://github.com/Technarion-Oy/thaw/issues/504)) ([6275257](https://github.com/Technarion-Oy/thaw/commit/62752574f2f2106f0a01517be4a7be5517e81012)), closes [#399](https://github.com/Technarion-Oy/thaw/issues/399)
* add Iceberg Table support to the object store ([#399](https://github.com/Technarion-Oy/thaw/issues/399)) ([#503](https://github.com/Technarion-Oy/thaw/issues/503)) ([83ebb65](https://github.com/Technarion-Oy/thaw/commit/83ebb65c3eefcc0995953b454ff1c92844da0c64))
* add Image Repository support to the object store ([#396](https://github.com/Technarion-Oy/thaw/issues/396)) ([#499](https://github.com/Technarion-Oy/thaw/issues/499)) ([eba771b](https://github.com/Technarion-Oy/thaw/commit/eba771b06ee036b3fe4904a5e6eb5f2ac166aec8))
* add Join Policy support to the object store ([#412](https://github.com/Technarion-Oy/thaw/issues/412)) ([#536](https://github.com/Technarion-Oy/thaw/issues/536)) ([722d7fb](https://github.com/Technarion-Oy/thaw/commit/722d7fb01469f7c39c491e08afc94ccda37ca5dc))
* add local branch merging support to git operations ([#96](https://github.com/Technarion-Oy/thaw/issues/96)) ([df3f599](https://github.com/Technarion-Oy/thaw/commit/df3f5990d939a631a862930999d284f647db50cf))
* add local session query log ([#469](https://github.com/Technarion-Oy/thaw/issues/469)) ([9f49500](https://github.com/Technarion-Oy/thaw/commit/9f49500a6c0dd1a3af5429c86c1cc592aec52195)), closes [#292](https://github.com/Technarion-Oy/thaw/issues/292)
* add Masking Policy support to the object store ([#393](https://github.com/Technarion-Oy/thaw/issues/393)) ([#495](https://github.com/Technarion-Oy/thaw/issues/495)) ([13f3c80](https://github.com/Technarion-Oy/thaw/commit/13f3c80345bc659825caf639d90e7e5f70bf8d65)), closes [#392](https://github.com/Technarion-Oy/thaw/issues/392) [#391](https://github.com/Technarion-Oy/thaw/issues/391)
* add Materialized View support to the object store ([#484](https://github.com/Technarion-Oy/thaw/issues/484)) ([402e307](https://github.com/Technarion-Oy/thaw/commit/402e3074112b5f83fd72c5181db14b57c10f0083)), closes [#388](https://github.com/Technarion-Oy/thaw/issues/388) [#389](https://github.com/Technarion-Oy/thaw/issues/389)
* add MCP account & infrastructure tools ([#368](https://github.com/Technarion-Oy/thaw/issues/368)) ([d720341](https://github.com/Technarion-Oy/thaw/commit/d7203414d2a7a718e85a3b2f1380ab2377a503f2)), closes [#341](https://github.com/Technarion-Oy/thaw/issues/341)
* add MCP DDL builder & function metadata tools ([#374](https://github.com/Technarion-Oy/thaw/issues/374)) ([8edd989](https://github.com/Technarion-Oy/thaw/commit/8edd989ea6546c42f44ff4d3857257b42ebe1086)), closes [#344](https://github.com/Technarion-Oy/thaw/issues/344)
* add MCP editor context tools ([#337](https://github.com/Technarion-Oy/thaw/issues/337)) ([#358](https://github.com/Technarion-Oy/thaw/issues/358)) ([3ca2fb4](https://github.com/Technarion-Oy/thaw/commit/3ca2fb498f5416acae5905a77e9d7833e939dceb))
* add MCP EXPLAIN precompilation safety gate ([#356](https://github.com/Technarion-Oy/thaw/issues/356)) ([2cca220](https://github.com/Technarion-Oy/thaw/commit/2cca2209b3154f9c5d0502634bb5d197541863a3)), closes [#352](https://github.com/Technarion-Oy/thaw/issues/352)
* add MCP migration & dbt project generation tools ([#375](https://github.com/Technarion-Oy/thaw/issues/375)) ([5dbc721](https://github.com/Technarion-Oy/thaw/commit/5dbc7212902ecf50522a12ac2155b6d39cfd2353)), closes [#345](https://github.com/Technarion-Oy/thaw/issues/345)
* add MCP notebook & Snowpark tools ([#376](https://github.com/Technarion-Oy/thaw/issues/376)) ([132f52d](https://github.com/Technarion-Oy/thaw/commit/132f52db864f47972aa1479b3deb06dd2ee98e17)), closes [#346](https://github.com/Technarion-Oy/thaw/issues/346)
* add MCP open_sql_tab tool for AI-to-editor tab delivery ([#360](https://github.com/Technarion-Oy/thaw/issues/360)) ([acf4af6](https://github.com/Technarion-Oy/thaw/commit/acf4af6f5abda10dc48adc0af056712f1744a620))
* add MCP query profiling & lineage tools ([#363](https://github.com/Technarion-Oy/thaw/issues/363)) ([f770ad9](https://github.com/Technarion-Oy/thaw/commit/f770ad94c5c878d51de1dcac181a754eea1f34c2))
* add MCP server foundation for external AI clients ([#348](https://github.com/Technarion-Oy/thaw/issues/348)) ([bb2cf06](https://github.com/Technarion-Oy/thaw/commit/bb2cf066100eb7cc9624d3e02c156e149c0dae16)), closes [#334](https://github.com/Technarion-Oy/thaw/issues/334)
* add MCP Server support to the object store ([#416](https://github.com/Technarion-Oy/thaw/issues/416)) ([#548](https://github.com/Technarion-Oy/thaw/issues/548)) ([ecd62c3](https://github.com/Technarion-Oy/thaw/commit/ecd62c3443598020f41749b2a45c79342bcb3b30))
* add MCP SQL diagnostics & validation tools ([#353](https://github.com/Technarion-Oy/thaw/issues/353)) ([a07a113](https://github.com/Technarion-Oy/thaw/commit/a07a113615b14b938da0571a970502ba053cd43b)), closes [#336](https://github.com/Technarion-Oy/thaw/issues/336)
* add MCP task, stage & pipeline tools ([#372](https://github.com/Technarion-Oy/thaw/issues/372)) ([f37a640](https://github.com/Technarion-Oy/thaw/commit/f37a64018a08c26583beead478fe3f778fb2e51a)), closes [#343](https://github.com/Technarion-Oy/thaw/issues/343)
* add MCP workspace & git read-only tools ([#370](https://github.com/Technarion-Oy/thaw/issues/370)) ([4083817](https://github.com/Technarion-Oy/thaw/commit/408381770f080259ea9072c79df70458bafcec65)), closes [#342](https://github.com/Technarion-Oy/thaw/issues/342)
* add Model (ML Model Registry) support to the object store ([#410](https://github.com/Technarion-Oy/thaw/issues/410)) ([#527](https://github.com/Technarion-Oy/thaw/issues/527)) ([4d8f1f5](https://github.com/Technarion-Oy/thaw/commit/4d8f1f5a4b0b0e1ce3f8b1ecd9080018addc6063))
* add Model Monitor support to the object store ([#418](https://github.com/Technarion-Oy/thaw/issues/418)) ([#550](https://github.com/Technarion-Oy/thaw/issues/550)) ([68cc61f](https://github.com/Technarion-Oy/thaw/commit/68cc61f49d6154ebec9a73798f1373d8347374b2))
* add Network Rule support to the object store ([#395](https://github.com/Technarion-Oy/thaw/issues/395)) ([#496](https://github.com/Technarion-Oy/thaw/issues/496)) ([d435352](https://github.com/Technarion-Oy/thaw/commit/d435352757255b1de24adcc7409bd14fa9120d4f))
* add open_er_designer MCP tool ([#379](https://github.com/Technarion-Oy/thaw/issues/379)) ([6809f92](https://github.com/Technarion-Oy/thaw/commit/6809f92c2b401fc16a15e0b775e3af266dd7556e)), closes [#347](https://github.com/Technarion-Oy/thaw/issues/347) [#347](https://github.com/Technarion-Oy/thaw/issues/347)
* add Packages Policy support to the object store ([#409](https://github.com/Technarion-Oy/thaw/issues/409)) ([#525](https://github.com/Technarion-Oy/thaw/issues/525)) ([5b5ae34](https://github.com/Technarion-Oy/thaw/commit/5b5ae34c1f4d67256fe109a3e77c0ce7a74adff3))
* add Password Policy support to the object store ([#404](https://github.com/Technarion-Oy/thaw/issues/404)) ([#513](https://github.com/Technarion-Oy/thaw/issues/513)) ([00b0372](https://github.com/Technarion-Oy/thaw/commit/00b03722395599fbb977a615c4f14d670a42fd5f))
* add Privacy Policy support to the object store ([#413](https://github.com/Technarion-Oy/thaw/issues/413)) ([#538](https://github.com/Technarion-Oy/thaw/issues/538)) ([dbf0b46](https://github.com/Technarion-Oy/thaw/commit/dbf0b46e2e16514405c5c85be1ce1a83a2155a32))
* add Projection Policy support to the object store ([#407](https://github.com/Technarion-Oy/thaw/issues/407)) ([#517](https://github.com/Technarion-Oy/thaw/issues/517)) ([84fc780](https://github.com/Technarion-Oy/thaw/commit/84fc780c7a92d41b60d55b7b8a26c9ac5d70d571))
* add Row Access Policy support to the object store ([#394](https://github.com/Technarion-Oy/thaw/issues/394)) ([#498](https://github.com/Technarion-Oy/thaw/issues/498)) ([d2d6f7a](https://github.com/Technarion-Oy/thaw/commit/d2d6f7a16f05dfe4c5ca149c9296b57ffe3e3897)), closes [#393](https://github.com/Technarion-Oy/thaw/issues/393) [#392](https://github.com/Technarion-Oy/thaw/issues/392) [#391](https://github.com/Technarion-Oy/thaw/issues/391)
* add Service (SPCS) support to the object store ([#397](https://github.com/Technarion-Oy/thaw/issues/397)) ([#500](https://github.com/Technarion-Oy/thaw/issues/500)) ([bf787bb](https://github.com/Technarion-Oy/thaw/commit/bf787bb5999cd0bc29ddf785e877899e229c8447))
* add Session Policy support to the object store ([#405](https://github.com/Technarion-Oy/thaw/issues/405)) ([#514](https://github.com/Technarion-Oy/thaw/issues/514)) ([7c99018](https://github.com/Technarion-Oy/thaw/commit/7c990184030ea87d83b5749d5fbe6680e486c29a))
* add sidebar tree expansion for Stages and DBT Projects ([#329](https://github.com/Technarion-Oy/thaw/issues/329)) ([3753bd8](https://github.com/Technarion-Oy/thaw/commit/3753bd8e91470b7dbe259f461abfed446249f85d))
* Add Snowflake CLI Profile Manager with full CRUD support ([#248](https://github.com/Technarion-Oy/thaw/issues/248)) ([d4117a0](https://github.com/Technarion-Oy/thaw/commit/d4117a040d0e4f637cd861ca44acd837fdfef1c1)), closes [#247](https://github.com/Technarion-Oy/thaw/issues/247)
* add Snowpipe lifecycle management and monitoring ([#107](https://github.com/Technarion-Oy/thaw/issues/107)) ([#108](https://github.com/Technarion-Oy/thaw/issues/108)) ([54e6956](https://github.com/Technarion-Oy/thaw/commit/54e695642b86e090b4b468cf9d7e2e3890f394b8))
* Add SQL diagnostics & semantic context into autocomplete ([#255](https://github.com/Technarion-Oy/thaw/issues/255)) ([75b09e8](https://github.com/Technarion-Oy/thaw/commit/75b09e8f00584eaefcfe88c877aa56f205f791ee)), closes [#254](https://github.com/Technarion-Oy/thaw/issues/254)
* Add SQL validation for ALTER DYNAMIC TABLE lifecycle commands ([#182](https://github.com/Technarion-Oy/thaw/issues/182)) ([#239](https://github.com/Technarion-Oy/thaw/issues/239)) ([bd6a26e](https://github.com/Technarion-Oy/thaw/commit/bd6a26e7d40f63afcb1d087354ab9ada3b02ac45))
* Add SQL validation for ALTER SESSION SET / UNSET ([#209](https://github.com/Technarion-Oy/thaw/issues/209)) ([8b589fa](https://github.com/Technarion-Oy/thaw/commit/8b589fa5cffd2c0a8f09913c0d6515f53f280773)), closes [#158](https://github.com/Technarion-Oy/thaw/issues/158)
* Add SQL validation for ALTER TABLE ... ADD/DROP SEARCH OPTIMIZATION ([#181](https://github.com/Technarion-Oy/thaw/issues/181)) ([#237](https://github.com/Technarion-Oy/thaw/issues/237)) ([90b6fba](https://github.com/Technarion-Oy/thaw/commit/90b6fba6cc9b3f4ffaed9bb89d049fdb00de35a2))
* Add SQL validation for ALTER TABLE ... SWAP WITH ([#183](https://github.com/Technarion-Oy/thaw/issues/183)) ([#240](https://github.com/Technarion-Oy/thaw/issues/240)) ([f07f12f](https://github.com/Technarion-Oy/thaw/commit/f07f12f3c926f0b3adb69a5f57ffba0f3222d5cd))
* Add SQL validation for ASOF JOIN syntax ([#179](https://github.com/Technarion-Oy/thaw/issues/179)) ([#235](https://github.com/Technarion-Oy/thaw/issues/235)) ([2fc8dcc](https://github.com/Technarion-Oy/thaw/commit/2fc8dcccdcd39dcef63eb6c8904446294e986b15))
* Add SQL validation for BEGIN, COMMIT, ROLLBACK transaction commands ([#215](https://github.com/Technarion-Oy/thaw/issues/215)) ([0e6d508](https://github.com/Technarion-Oy/thaw/commit/0e6d50806db57e88f02c72c84ba6485b914d5a61)), closes [#163](https://github.com/Technarion-Oy/thaw/issues/163)
* Add SQL validation for CALL statements ([#202](https://github.com/Technarion-Oy/thaw/issues/202)) ([eb088bf](https://github.com/Technarion-Oy/thaw/commit/eb088bfe8af78108ce935630608484b6e8df1a6a)), closes [#151](https://github.com/Technarion-Oy/thaw/issues/151) [#151](https://github.com/Technarion-Oy/thaw/issues/151)
* Add SQL validation for COPY INTO command ([#190](https://github.com/Technarion-Oy/thaw/issues/190)) ([43cd2c3](https://github.com/Technarion-Oy/thaw/commit/43cd2c373d83d94e7162fc7aff0670c0a8b3d1aa)), closes [#141](https://github.com/Technarion-Oy/thaw/issues/141)
* Add SQL validation for CREATE AGGREGATION POLICY and CREATE PROJECTION POLICY ([#164](https://github.com/Technarion-Oy/thaw/issues/164)) ([#216](https://github.com/Technarion-Oy/thaw/issues/216)) ([1cf0561](https://github.com/Technarion-Oy/thaw/commit/1cf056187c731f845ba2903c1b14c2f6deb00da1))
* Add SQL validation for CREATE ALERT ([#197](https://github.com/Technarion-Oy/thaw/issues/197)) ([ceab0ee](https://github.com/Technarion-Oy/thaw/commit/ceab0eee0ebaf3cd1bac32f8bd1d3c610cb4afc1)), closes [#146](https://github.com/Technarion-Oy/thaw/issues/146)
* Add SQL validation for CREATE APPLICATION PACKAGE and CREATE APPLICATION ([#172](https://github.com/Technarion-Oy/thaw/issues/172)) ([#224](https://github.com/Technarion-Oy/thaw/issues/224)) ([9673734](https://github.com/Technarion-Oy/thaw/commit/96737345393e7cdc445b0c52f857d7a8e0336ec5))
* Add SQL validation for CREATE COMPUTE POOL ([#169](https://github.com/Technarion-Oy/thaw/issues/169)) ([#221](https://github.com/Technarion-Oy/thaw/issues/221)) ([7a5dc10](https://github.com/Technarion-Oy/thaw/commit/7a5dc10f01e8aaf6d0d482e2bf25ec8abb83acb9))
* Add SQL validation for CREATE DATASHARE ([#168](https://github.com/Technarion-Oy/thaw/issues/168)) ([#220](https://github.com/Technarion-Oy/thaw/issues/220)) ([da8bfd7](https://github.com/Technarion-Oy/thaw/commit/da8bfd752dc7691b3da131042c38024b20349138))
* Add SQL validation for CREATE EVENT TABLE ([#207](https://github.com/Technarion-Oy/thaw/issues/207)) ([7b8991f](https://github.com/Technarion-Oy/thaw/commit/7b8991fe0c5c00ce042549f2130d16daaa768b30)), closes [#156](https://github.com/Technarion-Oy/thaw/issues/156)
* Add SQL validation for CREATE EXTERNAL TABLE ([#191](https://github.com/Technarion-Oy/thaw/issues/191)) ([6b3d236](https://github.com/Technarion-Oy/thaw/commit/6b3d236119b2fff71207c104716ed5bd7d248338)), closes [#142](https://github.com/Technarion-Oy/thaw/issues/142)
* Add SQL validation for CREATE EXTERNAL VOLUME ([#206](https://github.com/Technarion-Oy/thaw/issues/206)) ([c871060](https://github.com/Technarion-Oy/thaw/commit/c871060e808cb40cb478038cf590e85c71533194)), closes [#155](https://github.com/Technarion-Oy/thaw/issues/155)
* Add SQL validation for CREATE FILE FORMAT ([#196](https://github.com/Technarion-Oy/thaw/issues/196)) ([896ff0f](https://github.com/Technarion-Oy/thaw/commit/896ff0f2dfedbc3e4e964ebfb10f8e99f9b7ce4e)), closes [#145](https://github.com/Technarion-Oy/thaw/issues/145)
* Add SQL validation for CREATE FUNCTION ([#189](https://github.com/Technarion-Oy/thaw/issues/189)) ([791c3bd](https://github.com/Technarion-Oy/thaw/commit/791c3bd183ea45ec607cf0d9c9ddb77bdf012242)), closes [#140](https://github.com/Technarion-Oy/thaw/issues/140)
* Add SQL validation for CREATE GIT REPOSITORY ([#173](https://github.com/Technarion-Oy/thaw/issues/173)) ([#225](https://github.com/Technarion-Oy/thaw/issues/225)) ([e938776](https://github.com/Technarion-Oy/thaw/commit/e9387763e4aafe34f869f62633139022e660ece7))
* Add SQL validation for CREATE HYBRID TABLE ([#194](https://github.com/Technarion-Oy/thaw/issues/194)) ([66d4dda](https://github.com/Technarion-Oy/thaw/commit/66d4ddaaf4fb896185b0025905773734fc658300)), closes [#144](https://github.com/Technarion-Oy/thaw/issues/144)
* Add SQL validation for CREATE ICEBERG TABLE ([#192](https://github.com/Technarion-Oy/thaw/issues/192)) ([1adcd7c](https://github.com/Technarion-Oy/thaw/commit/1adcd7cb2f097b69d7b8acd91cd7d5fda2af2745)), closes [#143](https://github.com/Technarion-Oy/thaw/issues/143)
* Add SQL validation for CREATE IMAGE REPOSITORY ([#171](https://github.com/Technarion-Oy/thaw/issues/171)) ([#223](https://github.com/Technarion-Oy/thaw/issues/223)) ([51f02bb](https://github.com/Technarion-Oy/thaw/commit/51f02bbb11263161c1784845e7966b1c62593a5e))
* Add SQL validation for CREATE NETWORK POLICY ([#198](https://github.com/Technarion-Oy/thaw/issues/198)) ([4e3280f](https://github.com/Technarion-Oy/thaw/commit/4e3280f17a77528d40e23e57f504b4b2ff51f006)), closes [#147](https://github.com/Technarion-Oy/thaw/issues/147)
* Add SQL validation for CREATE PACKAGES POLICY ([#165](https://github.com/Technarion-Oy/thaw/issues/165)) ([#217](https://github.com/Technarion-Oy/thaw/issues/217)) ([a5345a6](https://github.com/Technarion-Oy/thaw/commit/a5345a6f286b59d38105fa57a4f85c93dfc29123))
* Add SQL validation for CREATE PIPE ([#186](https://github.com/Technarion-Oy/thaw/issues/186)) ([e10135e](https://github.com/Technarion-Oy/thaw/commit/e10135e17cf430562b1642f027f6a1e05090d4e5)), closes [#138](https://github.com/Technarion-Oy/thaw/issues/138)
* Add SQL validation for CREATE PROCEDURE ([#188](https://github.com/Technarion-Oy/thaw/issues/188)) ([4ca3f95](https://github.com/Technarion-Oy/thaw/commit/4ca3f9510f7e767bab2ca5179deb283faac91cd6)), closes [#139](https://github.com/Technarion-Oy/thaw/issues/139)
* Add SQL validation for CREATE REPLICATION GROUP and CREATE FAILOVER GROUP ([#219](https://github.com/Technarion-Oy/thaw/issues/219)) ([e17b6c5](https://github.com/Technarion-Oy/thaw/commit/e17b6c595540d2db35020124769134221f75df13))
* Add SQL validation for CREATE ROW ACCESS POLICY ([#199](https://github.com/Technarion-Oy/thaw/issues/199)) ([4765a8b](https://github.com/Technarion-Oy/thaw/commit/4765a8b3685f0db32ec761cfe50114649f5abe68))
* Add SQL validation for CREATE SECRET ([#174](https://github.com/Technarion-Oy/thaw/issues/174)) ([#226](https://github.com/Technarion-Oy/thaw/issues/226)) ([94d79fb](https://github.com/Technarion-Oy/thaw/commit/94d79fb12267193fb3e65f691b9c878690cbbd2e))
* Add SQL validation for CREATE SERVICE and EXECUTE SERVICE ([#170](https://github.com/Technarion-Oy/thaw/issues/170)) ([#222](https://github.com/Technarion-Oy/thaw/issues/222)) ([7a1ce86](https://github.com/Technarion-Oy/thaw/commit/7a1ce8645387cf5ef96365e9d947644d6347f93d))
* Add SQL validation for CREATE SESSION POLICY and CREATE PASSWORD POLICY ([#200](https://github.com/Technarion-Oy/thaw/issues/200)) ([fe6b2e5](https://github.com/Technarion-Oy/thaw/commit/fe6b2e5cc094dcf01e0a75d63fc91e75b3c6f950)), closes [#149](https://github.com/Technarion-Oy/thaw/issues/149)
* Add SQL validation for CREATE SHARE and ALTER SHARE ([#205](https://github.com/Technarion-Oy/thaw/issues/205)) ([1cb2481](https://github.com/Technarion-Oy/thaw/commit/1cb248129db106088630f30b5f96c5684551cca7)), closes [#154](https://github.com/Technarion-Oy/thaw/issues/154)
* add SQL validation for CREATE STREAM ([#184](https://github.com/Technarion-Oy/thaw/issues/184)) ([4e2f769](https://github.com/Technarion-Oy/thaw/commit/4e2f769d9c86025fb0fef2733fe698d56818582a))
* Add SQL validation for CREATE TAG, ALTER TAG, DROP TAG ([#213](https://github.com/Technarion-Oy/thaw/issues/213)) ([2337e40](https://github.com/Technarion-Oy/thaw/commit/2337e40f6b8aa63283d71323776de73f34abed92)), closes [#161](https://github.com/Technarion-Oy/thaw/issues/161)
* Add SQL validation for CREATE TASK DAG structure and ALTER TASK lifecycle commands ([#214](https://github.com/Technarion-Oy/thaw/issues/214)) ([0840864](https://github.com/Technarion-Oy/thaw/commit/084086466f139054cd6d51dcabe9fb0d01e453a9)), closes [#162](https://github.com/Technarion-Oy/thaw/issues/162)
* Add SQL validation for CREATE/ALTER/DROP NOTEBOOK ([#232](https://github.com/Technarion-Oy/thaw/issues/232)) ([9ef65af](https://github.com/Technarion-Oy/thaw/commit/9ef65afa7f7b4db0db1e9e08d168a83026eb0c7f)), closes [#176](https://github.com/Technarion-Oy/thaw/issues/176)
* add SQL validation for DESCRIBE / DESC commands ([#212](https://github.com/Technarion-Oy/thaw/issues/212)) ([0e9cfd3](https://github.com/Technarion-Oy/thaw/commit/0e9cfd32578418806a8415524f7829ec66c6d204)), closes [#160](https://github.com/Technarion-Oy/thaw/issues/160)
* Add SQL validation for EXECUTE IMMEDIATE and EXECUTE TASK ([#203](https://github.com/Technarion-Oy/thaw/issues/203)) ([fa08b1b](https://github.com/Technarion-Oy/thaw/commit/fa08b1b894ed74c601b5b231dbb90847db004b75)), closes [#152](https://github.com/Technarion-Oy/thaw/issues/152)
* Add SQL validation for GRANT and REVOKE statements ([#201](https://github.com/Technarion-Oy/thaw/issues/201)) ([164eb4f](https://github.com/Technarion-Oy/thaw/commit/164eb4fe989a29a878b627d5be61e01d3e2d6119)), closes [#150](https://github.com/Technarion-Oy/thaw/issues/150)
* Add SQL validation for MATCH_RECOGNIZE clause ([#178](https://github.com/Technarion-Oy/thaw/issues/178)) ([#234](https://github.com/Technarion-Oy/thaw/issues/234)) ([2bc4dcf](https://github.com/Technarion-Oy/thaw/commit/2bc4dcf03744db083aaca6aa32c9a080cc503b3d))
* Add SQL validation for multi-table INSERT (INSERT ALL / INSERT FIRST) ([#180](https://github.com/Technarion-Oy/thaw/issues/180)) ([#236](https://github.com/Technarion-Oy/thaw/issues/236)) ([31ae7e9](https://github.com/Technarion-Oy/thaw/commit/31ae7e93997300f0457dbc6b79cf256db47c610d))
* Add SQL validation for PIVOT and UNPIVOT clauses ([#177](https://github.com/Technarion-Oy/thaw/issues/177)) ([#233](https://github.com/Technarion-Oy/thaw/issues/233)) ([9f35158](https://github.com/Technarion-Oy/thaw/commit/9f35158d8f567336f2e210518e643321d1965143))
* Add SQL validation for PUT / GET / LIST / REMOVE stage commands ([#204](https://github.com/Technarion-Oy/thaw/issues/204)) ([586cede](https://github.com/Technarion-Oy/thaw/commit/586cede2afc6f23b525f898e81c20b06c7250131)), closes [#153](https://github.com/Technarion-Oy/thaw/issues/153)
* Add SQL validation for SHOW commands ([#211](https://github.com/Technarion-Oy/thaw/issues/211)) ([3c9de28](https://github.com/Technarion-Oy/thaw/commit/3c9de286c081f1a20426cef87b30abf34354f4ab)), closes [#159](https://github.com/Technarion-Oy/thaw/issues/159)
* Add SQL validation for SNOWFLAKE.CORTEX AI function calls ([#175](https://github.com/Technarion-Oy/thaw/issues/175)) ([#231](https://github.com/Technarion-Oy/thaw/issues/231)) ([e2bf162](https://github.com/Technarion-Oy/thaw/commit/e2bf162cb76b795c0f556c1d199ad72a8b0df012))
* Add SQL validation for Time Travel queries (AT / BEFORE clauses in DML/DQL) ([#166](https://github.com/Technarion-Oy/thaw/issues/166)) ([#218](https://github.com/Technarion-Oy/thaw/issues/218)) ([b233e8e](https://github.com/Technarion-Oy/thaw/commit/b233e8e47a62f35948410f691d9deaec0c7c992f))
* Add SQL validation for USE ROLE, USE WAREHOUSE, and USE SECONDARY ROLES ([#208](https://github.com/Technarion-Oy/thaw/issues/208)) ([5d5ad71](https://github.com/Technarion-Oy/thaw/commit/5d5ad71a1ff70b9dbfc77656738f2b483528ab15)), closes [#157](https://github.com/Technarion-Oy/thaw/issues/157)
* add Storage Lifecycle Policy support to the object store ([#414](https://github.com/Technarion-Oy/thaw/issues/414)) ([#541](https://github.com/Technarion-Oy/thaw/issues/541)) ([cd148a4](https://github.com/Technarion-Oy/thaw/commit/cd148a4318e1ec5aaac2f60f5debe879610d6ea4))
* add Streamlit support to the object store ([#398](https://github.com/Technarion-Oy/thaw/issues/398)) ([#501](https://github.com/Technarion-Oy/thaw/issues/501)) ([1b87108](https://github.com/Technarion-Oy/thaw/commit/1b8710804107149456309421256d4a2e8c2f3e46))
* add Tag support to the object store ([#392](https://github.com/Technarion-Oy/thaw/issues/392)) ([#490](https://github.com/Technarion-Oy/thaw/issues/490)) ([15aaa01](https://github.com/Technarion-Oy/thaw/commit/15aaa0182e0dcaabf80065372ae731bfa5755fed)), closes [#391](https://github.com/Technarion-Oy/thaw/issues/391) [#390](https://github.com/Technarion-Oy/thaw/issues/390) [#389](https://github.com/Technarion-Oy/thaw/issues/389) [#388](https://github.com/Technarion-Oy/thaw/issues/388)
* add task run history modal ([#291](https://github.com/Technarion-Oy/thaw/issues/291)) ([42a4729](https://github.com/Technarion-Oy/thaw/commit/42a4729b01dd681b9899147787258e9503ff62b0))
* add UI for managing Snowflake GIT REPOSITORY objects ([#100](https://github.com/Technarion-Oy/thaw/issues/100)) ([#101](https://github.com/Technarion-Oy/thaw/issues/101)) ([c4b908d](https://github.com/Technarion-Oy/thaw/commit/c4b908d9512c88c116a9c9084dd9d5e314f78e2f))
* add UI for managing Snowflake SECRET objects ([#99](https://github.com/Technarion-Oy/thaw/issues/99)) ([dceafe7](https://github.com/Technarion-Oy/thaw/commit/dceafe7735135cc31b866ddee62c6594d8433233))
* add View, Sequence, Stream, Function, Procedure & Semantic View to the object store ([#549](https://github.com/Technarion-Oy/thaw/issues/549)) ([0556651](https://github.com/Technarion-Oy/thaw/commit/05566519c8bb08900f1cde7e2ecce7aeb49ddab2)), closes [#417](https://github.com/Technarion-Oy/thaw/issues/417) [#417](https://github.com/Technarion-Oy/thaw/issues/417)
* add visual file format builder and previewer ([#114](https://github.com/Technarion-Oy/thaw/issues/114)) ([d24a021](https://github.com/Technarion-Oy/thaw/commit/d24a02156bb2a0fd44d24df4a5338c90f08fe894))
* add visual join builder from ER diagram ([#387](https://github.com/Technarion-Oy/thaw/issues/387)) ([96b017c](https://github.com/Technarion-Oy/thaw/commit/96b017cb88da6f865c5090fc53fbfb38541a6a15))
* built-in functions in snippets + function DEFAULT values ([#564](https://github.com/Technarion-Oy/thaw/issues/564)) ([#613](https://github.com/Technarion-Oy/thaw/issues/613)) ([857b5e8](https://github.com/Technarion-Oy/thaw/commit/857b5e8e236b84fa5ecbb5bc111d1f435e59b00a))
* cell detail side panel for inspecting and copying cell content ([#474](https://github.com/Technarion-Oy/thaw/issues/474)) ([33b4534](https://github.com/Technarion-Oy/thaw/commit/33b45346585fcc47743b8191969157e994144eeb)), closes [#286](https://github.com/Technarion-Oy/thaw/issues/286)
* centralized feature flag management with IT admin provisioning ([#86](https://github.com/Technarion-Oy/thaw/issues/86)) ([#87](https://github.com/Technarion-Oy/thaw/issues/87)) ([b0ccbe7](https://github.com/Technarion-Oy/thaw/commit/b0ccbe7d79738d3bb3611d1976c015d8a8c80110))
* consistent way to open/change/switch working folder ([#577](https://github.com/Technarion-Oy/thaw/issues/577)) ([#602](https://github.com/Technarion-Oy/thaw/issues/602)) ([d2661fb](https://github.com/Technarion-Oy/thaw/commit/d2661fb54f98abf4aee484d8902e7a1fd1992b4d))
* consolidated Column Properties modal ([#574](https://github.com/Technarion-Oy/thaw/issues/574)) ([#585](https://github.com/Technarion-Oy/thaw/issues/585)) ([a8a867b](https://github.com/Technarion-Oy/thaw/commit/a8a867b0aaeef92cc08a9c522b5fbe0ec5248854)), closes [#506](https://github.com/Technarion-Oy/thaw/issues/506)
* DDL export options dialog under Tools menu ([#605](https://github.com/Technarion-Oy/thaw/issues/605)) ([12ee940](https://github.com/Technarion-Oy/thaw/commit/12ee9403c3a824c6064c02aacedd385dba176f23))
* drag-and-drop column reordering in the results grid ([#386](https://github.com/Technarion-Oy/thaw/issues/386)) ([#479](https://github.com/Technarion-Oy/thaw/issues/479)) ([dfc0685](https://github.com/Technarion-Oy/thaw/commit/dfc068558709c9bdc36e30804e332e507a5bea14))
* draggable & resizable modals ([#572](https://github.com/Technarion-Oy/thaw/issues/572)) ([#606](https://github.com/Technarion-Oy/thaw/issues/606)) ([2d7ba99](https://github.com/Technarion-Oy/thaw/commit/2d7ba99e4d7e5e775cb4eaf5c2a466b4c895a0ad))
* editable Database Properties modal (ALTER DATABASE) ([#683](https://github.com/Technarion-Oy/thaw/issues/683)) ([#686](https://github.com/Technarion-Oy/thaw/issues/686)) ([fe2784a](https://github.com/Technarion-Oy/thaw/commit/fe2784a0a7035d0a185a66ef0c785b97a2b371f2)), closes [626/#681](https://github.com/Technarion-Oy/thaw/issues/681) [#685](https://github.com/Technarion-Oy/thaw/issues/685)
* editable Properties modal for schema ([#626](https://github.com/Technarion-Oy/thaw/issues/626)) ([#682](https://github.com/Technarion-Oy/thaw/issues/682)) ([2c4790c](https://github.com/Technarion-Oy/thaw/commit/2c4790c8ec6f9488b60864ed47bb144ad51462a9)), closes [common/hi#value](https://github.com/common/hi/issues/value) [#681](https://github.com/Technarion-Oy/thaw/issues/681)
* enhance git_https_api integration form with Token, GitHub App, OAuth2, Private Link modes ([#94](https://github.com/Technarion-Oy/thaw/issues/94)) ([4c1cca2](https://github.com/Technarion-Oy/thaw/commit/4c1cca27efbd2020a57a4673e2f204ebfd28574a))
* ER Designer reuses the Create Table modal for new tables ([#615](https://github.com/Technarion-Oy/thaw/issues/615)) ([#688](https://github.com/Technarion-Oy/thaw/issues/688)) ([7bc9fad](https://github.com/Technarion-Oy/thaw/commit/7bc9fadcd09760e95e506b805fc254bd6e716be6)), closes [613/#564](https://github.com/Technarion-Oy/thaw/issues/564)
* expand column wildcard into column list via editor context menu ([#612](https://github.com/Technarion-Oy/thaw/issues/612)) ([#622](https://github.com/Technarion-Oy/thaw/issues/622)) ([043d959](https://github.com/Technarion-Oy/thaw/commit/043d9594cf1163a3d5ff36d0912f3b93600c0663))
* file & object store operations — clipboard, multi-select, bulk ops ([#579](https://github.com/Technarion-Oy/thaw/issues/579)) ([#589](https://github.com/Technarion-Oy/thaw/issues/589)) ([cb95cf3](https://github.com/Technarion-Oy/thaw/commit/cb95cf32abe3a4a6e1502d4beb87fc8d1dfed24c))
* Git Changes view + staging, folded into the file explorer ([#563](https://github.com/Technarion-Oy/thaw/issues/563)) ([#578](https://github.com/Technarion-Oy/thaw/issues/578)) ([fad332c](https://github.com/Technarion-Oy/thaw/commit/fad332ce7bd7c40f344fc788e2a55b9b646a8316))
* grammar-driven SQL autocomplete ([#557](https://github.com/Technarion-Oy/thaw/issues/557)) ([#561](https://github.com/Technarion-Oy/thaw/issues/561)) ([b0a36c9](https://github.com/Technarion-Oy/thaw/commit/b0a36c989f6115bdf1fcdd9dae7512d76348199d)), closes [#556](https://github.com/Technarion-Oy/thaw/issues/556)
* group schema "Create Object" menu into cascading categories ([#497](https://github.com/Technarion-Oy/thaw/issues/497)) ([9baec81](https://github.com/Technarion-Oy/thaw/commit/9baec81253e7a49750ef328c53fa0c9966d9b992))
* implement local loopback OAuth flow for git authentication ([#88](https://github.com/Technarion-Oy/thaw/issues/88)) ([#89](https://github.com/Technarion-Oy/thaw/issues/89)) ([a60cb5b](https://github.com/Technarion-Oy/thaw/commit/a60cb5b87fea33d921f4d4914cc50c487e3cf112))
* implement stage file management (upload, download, remove, browse) ([#133](https://github.com/Technarion-Oy/thaw/issues/133)) ([#134](https://github.com/Technarion-Oy/thaw/issues/134)) ([37b4a4c](https://github.com/Technarion-Oy/thaw/commit/37b4a4c51da41104423f1e0298c1d7d90b110310))
* implement stage management for internal and external stages ([#121](https://github.com/Technarion-Oy/thaw/issues/121)) ([#122](https://github.com/Technarion-Oy/thaw/issues/122)) ([8e43df8](https://github.com/Technarion-Oy/thaw/commit/8e43df8515112c9f7a9d9ccf6c7c94a496353820))
* implement table and view tree node expansion in sidebar ([#67](https://github.com/Technarion-Oy/thaw/issues/67)) ([e1a22fd](https://github.com/Technarion-Oy/thaw/commit/e1a22fd725492bb16f49236f879c087906241f2a))
* Implement unified application toolbar ([#259](https://github.com/Technarion-Oy/thaw/issues/259)) ([de8f949](https://github.com/Technarion-Oy/thaw/commit/de8f949c203299559eb390b80f43b21e3589b0a0)), closes [#243](https://github.com/Technarion-Oy/thaw/issues/243)
* improve notebook UI and cap large result sets ([#316](https://github.com/Technarion-Oy/thaw/issues/316)) ([11369ed](https://github.com/Technarion-Oy/thaw/commit/11369ed05789a42fed59212337bf9a031471122a)), closes [#314](https://github.com/Technarion-Oy/thaw/issues/314)
* improve snowflake object validation and syntax highlighting ([#64](https://github.com/Technarion-Oy/thaw/issues/64)) ([aae1cca](https://github.com/Technarion-Oy/thaw/commit/aae1ccaf90647348db3f0b5bef85d0a35f786c03))
* integrate File Format Builder into Import Data workflow ([#119](https://github.com/Technarion-Oy/thaw/issues/119)) ([#120](https://github.com/Technarion-Oy/thaw/issues/120)) ([e49f0a0](https://github.com/Technarion-Oy/thaw/commit/e49f0a09e8033c2beebc75b3a96d0204857cce54))
* Map view for GeoJSON cells in the cell-detail panel ([#546](https://github.com/Technarion-Oy/thaw/issues/546)) ([#694](https://github.com/Technarion-Oy/thaw/issues/694)) ([49822c0](https://github.com/Technarion-Oy/thaw/commit/49822c0a2f428e24348647cb12695ed4a1781e3e))
* MCP SQL execution pipeline with EXPLAIN gate and LIMIT injection ([#357](https://github.com/Technarion-Oy/thaw/issues/357)) ([01683cb](https://github.com/Technarion-Oy/thaw/commit/01683cb8b6c6229b4888a265feb575a3660a5646)), closes [#335](https://github.com/Technarion-Oy/thaw/issues/335)
* move procedure and function SQL generation to backend ([#95](https://github.com/Technarion-Oy/thaw/issues/95)) ([baa2efc](https://github.com/Technarion-Oy/thaw/commit/baa2efc24238c0e66d1264d028155dd3c6fb5a1e))
* multi-cell debugger support for Notebooks ([#61](https://github.com/Technarion-Oy/thaw/issues/61)) ([01f8e4c](https://github.com/Technarion-Oy/thaw/commit/01f8e4cc73ee60c1bdf30612f46efec0c2c526d7))
* object hover tooltip for all kinds; cmd/ctrl-hover for DDL ([#562](https://github.com/Technarion-Oy/thaw/issues/562)) ([#610](https://github.com/Technarion-Oy/thaw/issues/610)) ([cf12f23](https://github.com/Technarion-Oy/thaw/commit/cf12f2310910aa87f8afc2028463734f5d3efb8d))
* offline-first startup with on-demand Snowflake connection ([#83](https://github.com/Technarion-Oy/thaw/issues/83)) ([11bcea9](https://github.com/Technarion-Oy/thaw/commit/11bcea9dcd2a3934f2a5054a222eb4fff3ea3bba)), closes [80/#81](https://github.com/Technarion-Oy/thaw/issues/81) [#82](https://github.com/Technarion-Oy/thaw/issues/82)
* open any text file via dedicated dialog ([#584](https://github.com/Technarion-Oy/thaw/issues/584)) ([#588](https://github.com/Technarion-Oy/thaw/issues/588)) ([250dc90](https://github.com/Technarion-Oy/thaw/commit/250dc909ba89d817519950280550d1e7f188847e))
* queryprofile backend module and EXPLAIN context menu ([#70](https://github.com/Technarion-Oy/thaw/issues/70)) ([45213fb](https://github.com/Technarion-Oy/thaw/commit/45213fb87ecf5adc00c761d172496749203ac9c9))
* refactor stage properties into an editable modal and update context menu ([#128](https://github.com/Technarion-Oy/thaw/issues/128)) ([b491a7f](https://github.com/Technarion-Oy/thaw/commit/b491a7ffc6428580e858180079db6125f3068ad2))
* remaining ALTER DATABASE options in Database Properties modal ([#685](https://github.com/Technarion-Oy/thaw/issues/685)) ([#687](https://github.com/Technarion-Oy/thaw/issues/687)) ([87d5d2a](https://github.com/Technarion-Oy/thaw/commit/87d5d2a0f1b5c4f2b6c163f1e641949d44b5cac0))
* remaining ALTER SCHEMA options in Schema Properties modal ([#684](https://github.com/Technarion-Oy/thaw/issues/684)) ([a6b7c28](https://github.com/Technarion-Oy/thaw/commit/a6b7c282cca6a8348d86f1f30c0e4b12886b8028)), closes [#626](https://github.com/Technarion-Oy/thaw/issues/626)
* rename, change tracking, and tags in View Properties modal ([#619](https://github.com/Technarion-Oy/thaw/issues/619)) ([c87eeaf](https://github.com/Technarion-Oy/thaw/commit/c87eeaf88062f632c9643399ddee839f496ae6b3)), closes [#618](https://github.com/Technarion-Oy/thaw/issues/618) [#618](https://github.com/Technarion-Oy/thaw/issues/618) [#618](https://github.com/Technarion-Oy/thaw/issues/618)
* replace AG Grid with TanStack Table + virtual scrolling ([#282](https://github.com/Technarion-Oy/thaw/issues/282)) ([27776d0](https://github.com/Technarion-Oy/thaw/commit/27776d0004d5a0e4c525b826b672fddfb1fa024f)), closes [#281](https://github.com/Technarion-Oy/thaw/issues/281)
* replace Mermaid ER diagrams with interactive XYFlow canvas ([#377](https://github.com/Technarion-Oy/thaw/issues/377)) ([f53570e](https://github.com/Technarion-Oy/thaw/commit/f53570e50df594dedb856ebaed4a7fbf6a564dd8)), closes [#297](https://github.com/Technarion-Oy/thaw/issues/297)
* sequence-default picker in Column Properties ([#614](https://github.com/Technarion-Oy/thaw/issues/614)) ([#742](https://github.com/Technarion-Oy/thaw/issues/742)) ([6b90c22](https://github.com/Technarion-Oy/thaw/commit/6b90c22f24d1a6b331c302ec473dbf4699068c27))
* Snowflake Scripting AWAIT grammar rule ([#628](https://github.com/Technarion-Oy/thaw/issues/628)) ([#649](https://github.com/Technarion-Oy/thaw/issues/649)) ([a630110](https://github.com/Technarion-Oy/thaw/commit/a630110afef4b43f4cdbb9062de46cfae01fec9c)), closes [#556](https://github.com/Technarion-Oy/thaw/issues/556)
* Snowflake Scripting BEGIN … END grammar rule ([#629](https://github.com/Technarion-Oy/thaw/issues/629)) ([#651](https://github.com/Technarion-Oy/thaw/issues/651)) ([967259a](https://github.com/Technarion-Oy/thaw/commit/967259af352102cf413e189b024f8bb13db00d20))
* Snowflake Scripting BREAK grammar rule ([#630](https://github.com/Technarion-Oy/thaw/issues/630)) ([#652](https://github.com/Technarion-Oy/thaw/issues/652)) ([e146d5f](https://github.com/Technarion-Oy/thaw/commit/e146d5f6ea21dd89e794895463131b5a3b74a07d))
* Snowflake Scripting CANCEL grammar rule ([#631](https://github.com/Technarion-Oy/thaw/issues/631)) ([#653](https://github.com/Technarion-Oy/thaw/issues/653)) ([0864c7f](https://github.com/Technarion-Oy/thaw/commit/0864c7f1c9b8d80e7ec89d5f80dd54a8c2456784))
* Snowflake Scripting CASE grammar rule ([#632](https://github.com/Technarion-Oy/thaw/issues/632)) ([#654](https://github.com/Technarion-Oy/thaw/issues/654)) ([96cb6dc](https://github.com/Technarion-Oy/thaw/commit/96cb6dcfc0365e95e78c4de4e4a0513c209d6a75))
* Snowflake Scripting CLOSE grammar rule ([#633](https://github.com/Technarion-Oy/thaw/issues/633)) ([#655](https://github.com/Technarion-Oy/thaw/issues/655)) ([c53c90c](https://github.com/Technarion-Oy/thaw/commit/c53c90cc164de6a747d762ab926084d24467656e))
* Snowflake Scripting CONTINUE grammar rule ([#634](https://github.com/Technarion-Oy/thaw/issues/634)) ([#656](https://github.com/Technarion-Oy/thaw/issues/656)) ([e7e9c19](https://github.com/Technarion-Oy/thaw/commit/e7e9c19543563e44120cf175f0664baeb26b77f7))
* Snowflake Scripting DECLARE grammar rule ([#635](https://github.com/Technarion-Oy/thaw/issues/635)) ([#657](https://github.com/Technarion-Oy/thaw/issues/657)) ([42201b9](https://github.com/Technarion-Oy/thaw/commit/42201b968c36d7e4d6f0d08f8298fae67da6409b))
* Snowflake Scripting EXCEPTION grammar rule ([#636](https://github.com/Technarion-Oy/thaw/issues/636)) ([#658](https://github.com/Technarion-Oy/thaw/issues/658)) ([0be2e49](https://github.com/Technarion-Oy/thaw/commit/0be2e49a88c786a3a81ed9dc6f1d4a517b2b3d3f))
* Snowflake Scripting FETCH grammar rule ([#659](https://github.com/Technarion-Oy/thaw/issues/659)) ([9aa670d](https://github.com/Technarion-Oy/thaw/commit/9aa670d0e0a28cb26a5ee0d786289d2ade8114d5)), closes [#637](https://github.com/Technarion-Oy/thaw/issues/637)
* Snowflake Scripting FOR grammar rule ([#660](https://github.com/Technarion-Oy/thaw/issues/660)) ([960c25b](https://github.com/Technarion-Oy/thaw/commit/960c25b81b7c6a170e89dd749b568da38fa51d46))
* Snowflake Scripting IF grammar rule ([#639](https://github.com/Technarion-Oy/thaw/issues/639)) ([#661](https://github.com/Technarion-Oy/thaw/issues/661)) ([8347c12](https://github.com/Technarion-Oy/thaw/commit/8347c121235bf64578d900efac944b9dbfc11371))
* Snowflake Scripting LET grammar rule ([#640](https://github.com/Technarion-Oy/thaw/issues/640)) ([#662](https://github.com/Technarion-Oy/thaw/issues/662)) ([3e1d259](https://github.com/Technarion-Oy/thaw/commit/3e1d259a41ac98b0a7dcda5c74f09865a30cae07))
* Snowflake Scripting LOOP grammar rule ([#663](https://github.com/Technarion-Oy/thaw/issues/663)) ([80617aa](https://github.com/Technarion-Oy/thaw/commit/80617aac8538dc5bb6474e89d2f6c2d8b8de473f)), closes [#641](https://github.com/Technarion-Oy/thaw/issues/641)
* Snowflake Scripting NULL grammar rule ([#642](https://github.com/Technarion-Oy/thaw/issues/642)) ([#664](https://github.com/Technarion-Oy/thaw/issues/664)) ([ebc6580](https://github.com/Technarion-Oy/thaw/commit/ebc6580e2d37239270604271c27464468b21aeae))
* Snowflake Scripting OPEN grammar rule ([#643](https://github.com/Technarion-Oy/thaw/issues/643)) ([#665](https://github.com/Technarion-Oy/thaw/issues/665)) ([ac02cc9](https://github.com/Technarion-Oy/thaw/commit/ac02cc997b3352150d12bc8435e7767e46b19a98))
* Snowflake Scripting RAISE grammar rule ([#644](https://github.com/Technarion-Oy/thaw/issues/644)) ([#666](https://github.com/Technarion-Oy/thaw/issues/666)) ([716eda1](https://github.com/Technarion-Oy/thaw/commit/716eda1c2fa2aa98b00390acdc9a09a081453885))
* Snowflake Scripting REPEAT grammar rule ([#645](https://github.com/Technarion-Oy/thaw/issues/645)) ([#667](https://github.com/Technarion-Oy/thaw/issues/667)) ([1e6f749](https://github.com/Technarion-Oy/thaw/commit/1e6f749c900f5d578064536a2092fd867f30dfa8))
* Snowflake Scripting RETURN grammar rule ([#646](https://github.com/Technarion-Oy/thaw/issues/646)) ([#668](https://github.com/Technarion-Oy/thaw/issues/668)) ([717632b](https://github.com/Technarion-Oy/thaw/commit/717632bb9ab9e75e748cb1315b49e598ea73326b)), closes [#556](https://github.com/Technarion-Oy/thaw/issues/556)
* Snowflake Scripting variable references & assignment ([#648](https://github.com/Technarion-Oy/thaw/issues/648)) ([#670](https://github.com/Technarion-Oy/thaw/issues/670)) ([7c3e4ce](https://github.com/Technarion-Oy/thaw/commit/7c3e4cef65acde53eeed9422fc3397abbecc3f1b)), closes [#635](https://github.com/Technarion-Oy/thaw/issues/635) [#640](https://github.com/Technarion-Oy/thaw/issues/640)
* Snowflake Scripting WHILE grammar rule ([#647](https://github.com/Technarion-Oy/thaw/issues/647)) ([#669](https://github.com/Technarion-Oy/thaw/issues/669)) ([4a0afb7](https://github.com/Technarion-Oy/thaw/commit/4a0afb7e645e7148e4440b036ab8cd20fd82d009))
* snowpark dependency-file support (requirements.txt / pyproject.toml / freeze) ([#576](https://github.com/Technarion-Oy/thaw/issues/576)) ([dd35312](https://github.com/Technarion-Oy/thaw/commit/dd35312fbc3b8a079863153e787a9c8cc60bd1aa))
* support all gosnowflake auth methods (PAT, OAuth, WIF) ([#476](https://github.com/Technarion-Oy/thaw/issues/476)) ([4365790](https://github.com/Technarion-Oy/thaw/commit/4365790f794f42155209963b70d5b7564689dcd4))
* support using existing venv in Snowpark setup ([#322](https://github.com/Technarion-Oy/thaw/issues/322)) ([2ad86b3](https://github.com/Technarion-Oy/thaw/commit/2ad86b334435a457032ae3444851898ce042fe4a)), closes [#317](https://github.com/Technarion-Oy/thaw/issues/317)
* tag governance — complete ALTER TAG, centralized Tag Management & per-object tag references ([#555](https://github.com/Technarion-Oy/thaw/issues/555)) ([687d4b5](https://github.com/Technarion-Oy/thaw/commit/687d4b517e318038c3cf127e8630507b5fd8b34e)), closes [#492](https://github.com/Technarion-Oy/thaw/issues/492) [#515](https://github.com/Technarion-Oy/thaw/issues/515) [#492](https://github.com/Technarion-Oy/thaw/issues/492) [#393](https://github.com/Technarion-Oy/thaw/issues/393) [#515](https://github.com/Technarion-Oy/thaw/issues/515)
* two-tier object browser with basic and extended loading ([#319](https://github.com/Technarion-Oy/thaw/issues/319)) ([443487c](https://github.com/Technarion-Oy/thaw/commit/443487cf59c1e14b0e582d86b9153a87a8a29d13))
* user Properties modal with per-property ALTER USER editing ([#569](https://github.com/Technarion-Oy/thaw/issues/569)) ([#611](https://github.com/Technarion-Oy/thaw/issues/611)) ([3e27244](https://github.com/Technarion-Oy/thaw/commit/3e27244756cb17d75e51ffebce58dcd084a467d0))
* view task Properties from task graph node context menu ([#12](https://github.com/Technarion-Oy/thaw/issues/12)) ([#623](https://github.com/Technarion-Oy/thaw/issues/623)) ([2af3ed0](https://github.com/Technarion-Oy/thaw/commit/2af3ed0dee9ab6bf5261663a75531487c383566a))
* warn on ALTER/DROP/DESCRIBE/COMMENT ON <kind> <name> for non-existent objects ([#719](https://github.com/Technarion-Oy/thaw/issues/719), phase 2) ([#721](https://github.com/Technarion-Oy/thaw/issues/721)) ([b504da9](https://github.com/Technarion-Oy/thaw/commit/b504da9272d3a8fbf5dbc26fa0aa1f356c5fed69)), closes [#720](https://github.com/Technarion-Oy/thaw/issues/720) [#708](https://github.com/Technarion-Oy/thaw/issues/708)
* warn on kind-implied references to non-existent objects ([#719](https://github.com/Technarion-Oy/thaw/issues/719), phase 3) ([#722](https://github.com/Technarion-Oy/thaw/issues/722)) ([1530f7a](https://github.com/Technarion-Oy/thaw/commit/1530f7ac8c963da108c95e6bc8a46f230864a8f4)), closes [#720](https://github.com/Technarion-Oy/thaw/issues/720) [#721](https://github.com/Technarion-Oy/thaw/issues/721)
* warn on references to non-existent stages ([#719](https://github.com/Technarion-Oy/thaw/issues/719), phase 1) ([#720](https://github.com/Technarion-Oy/thaw/issues/720)) ([a7292f4](https://github.com/Technarion-Oy/thaw/commit/a7292f4fb80d62828021964c3d894081701b2562)), closes [#709](https://github.com/Technarion-Oy/thaw/issues/709) [#700](https://github.com/Technarion-Oy/thaw/issues/700)


### Performance Improvements

* shrink binary and cold start via slim Monaco + code-splitting ([#531](https://github.com/Technarion-Oy/thaw/issues/531)) ([2d4f38a](https://github.com/Technarion-Oy/thaw/commit/2d4f38a850694866b46ecc3f4008cd0d44224723)), closes [#4](https://github.com/Technarion-Oy/thaw/issues/4)

# [0.2.0](https://github.com/Technarion-Oy/thaw/compare/v0.1.0...v0.2.0) (2026-04-19)


### Features

* custom pip registry configuration for Snowpark ([#59](https://github.com/Technarion-Oy/thaw/issues/59)) ([11e260a](https://github.com/Technarion-Oy/thaw/commit/11e260ad847ca9cc017c2b9c5138c9ff512a06e5))

# [0.2.0](https://github.com/Technarion-Oy/thaw/compare/v0.1.0...v0.2.0) (2026-04-19)


### Features

* custom pip registry configuration for Snowpark ([#59](https://github.com/Technarion-Oy/thaw/issues/59)) ([11e260a](https://github.com/Technarion-Oy/thaw/commit/11e260ad847ca9cc017c2b9c5138c9ff512a06e5))

# [0.1.0](https://github.com/Technarion-Oy/thaw/compare/v0.0.0...v0.1.0) (2026-04-19)


### Features

* per-tab isolated Snowflake sessions ([#50](https://github.com/Technarion-Oy/thaw/issues/50)) ([a105dc6](https://github.com/Technarion-Oy/thaw/commit/a105dc66f7c6688418213b8d8ac273a8c3c96c6e))

# [0.1.0](https://github.com/Technarion-Oy/thaw/compare/v0.0.0...v0.1.0) (2026-04-19)


### Features

* per-tab isolated Snowflake sessions ([#50](https://github.com/Technarion-Oy/thaw/issues/50)) ([a105dc6](https://github.com/Technarion-Oy/thaw/commit/a105dc66f7c6688418213b8d8ac273a8c3c96c6e))

# [0.1.0](https://github.com/Technarion-Oy/thaw/compare/v0.0.0...v0.1.0) (2026-04-19)


### Features

* per-tab isolated Snowflake sessions ([#50](https://github.com/Technarion-Oy/thaw/issues/50)) ([a105dc6](https://github.com/Technarion-Oy/thaw/commit/a105dc66f7c6688418213b8d8ac273a8c3c96c6e))

# [0.1.0](https://github.com/Technarion-Oy/thaw/compare/v0.0.0...v0.1.0) (2026-04-19)


### Features

* per-tab isolated Snowflake sessions ([#50](https://github.com/Technarion-Oy/thaw/issues/50)) ([a105dc6](https://github.com/Technarion-Oy/thaw/commit/a105dc66f7c6688418213b8d8ac273a8c3c96c6e))
