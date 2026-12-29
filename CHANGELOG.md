# Changelog

## [1.17.1](https://github.com/Disble/dharness/compare/v1.17.0...v1.17.1) (2026-12-29)


### Bug Fixes

* **check:** resolve bun-controls.json per workspace ([2841b2f](https://github.com/Disble/dharness/commit/2841b2f82577e4f00ef7dbe8b971f1cf11d32ccc))
* **check:** run the ESLint a workspace installs ([11b97c6](https://github.com/Disble/dharness/commit/11b97c66d23e0d4cefb3a98e811d6883a3f5b142))

## [1.17.0](https://github.com/Disble/dharness/compare/v1.16.0...v1.17.0) (2026-12-27)


### Features

* **check:** add opt-in Bun lint and type checks ([4b17780](https://github.com/Disble/dharness/commit/4b1778050983ef6a08950e88e078d061b20b053c))
* **check:** enable native Bun controls by default in Bun projects ([157834d](https://github.com/Disble/dharness/commit/157834df0eb4a9657b1640a16f907dd806099d5a))
* **check:** say when Vitest turns the default Bun tests off ([0d922a1](https://github.com/Disble/dharness/commit/0d922a1a56cba82b9481f1f4f6e6fb492bda314e))
* **check:** support opt-in native Bun tests ([f132ae6](https://github.com/Disble/dharness/commit/f132ae6c2a3ed63938f79e90b81ee4527909e6c9))


### Bug Fixes

* **check:** detect Vitest in workspace packages before running Bun tests ([01be820](https://github.com/Disble/dharness/commit/01be820a2ad6509387875c84e63ceabb50712019))
* **check:** keep the default Bun tests from blocking valid projects ([c682faf](https://github.com/Disble/dharness/commit/c682faf975866bfa29df1d1ec1915ca71f2815f7))
* **check:** skip files outside tsconfig.json in Bun type checks ([76cdb5e](https://github.com/Disble/dharness/commit/76cdb5e8853be830ff49a331b8dcfff539a51714))
* **check:** skip outside files in solution-style projects ([ac46575](https://github.com/Disble/dharness/commit/ac4657501c008d34e3117e6ddf527457e997bcdc))
* **check:** trust Bun's file listing only when it is complete ([da4fe61](https://github.com/Disble/dharness/commit/da4fe6181a0fb65b9eec75f2b7becbb1ac55f023))
* **fallow:** keep fallow 3's file scope in the duplication gate ([b209ec9](https://github.com/Disble/dharness/commit/b209ec970116677ee5c3148f2523a79552fd7875))
* **fallow:** support the v4 duplication gate ([1253881](https://github.com/Disble/dharness/commit/1253881adb17ba61dcf766f36af05ffcd1735ac0))

## [1.16.0](https://github.com/Disble/dharness/compare/v1.15.0...v1.16.0) (2026-12-11)


### Features

* **sync:** enforce strict-colocation in every project ([#92](https://github.com/Disble/dharness/issues/92)) ([8cb2ecb](https://github.com/Disble/dharness/commit/8cb2ecbdbbb525b218a68e142e48ea7c94de6be6))

## [1.15.0](https://github.com/Disble/dharness/compare/v1.14.0...v1.15.0) (2026-11-18)


### Features

* **coverage-tiers:** classify by role suffix and teach the tier tree ([#89](https://github.com/Disble/dharness/issues/89)) ([6a8cc58](https://github.com/Disble/dharness/commit/6a8cc5879269f7c7e630f6ce730168fc86431a42))

## [1.14.0](https://github.com/Disble/dharness/compare/v1.13.2...v1.14.0) (2026-10-19)


### Features

* **sync:** enforce a single Vitest testing gate ([#86](https://github.com/Disble/dharness/issues/86)) ([d1d249c](https://github.com/Disble/dharness/commit/d1d249cde068444d8fea32c78e06397d21a49b8e))

## [1.13.2](https://github.com/Disble/dharness/compare/v1.13.1...v1.13.2) (2026-10-17)


### Bug Fixes

* **setup:** keep the generated JavaScript clean under the gate it installs ([#83](https://github.com/Disble/dharness/issues/83)) ([4ec6da6](https://github.com/Disble/dharness/commit/4ec6da661a35cea102ae98c472df310ebf63ac39))
* **sync:** keep the ESLint wiring pending until the project installs ESLint ([#82](https://github.com/Disble/dharness/issues/82)) ([f760379](https://github.com/Disble/dharness/commit/f760379981c3ab549546ed4bc8ad05127df6b350))

## [1.13.1](https://github.com/Disble/dharness/compare/v1.13.0...v1.13.1) (2026-10-15)


### Bug Fixes

* **check:** exclude generated files from ESLint targets ([a779a44](https://github.com/Disble/dharness/commit/a779a44892a7ff4f32f380e15a11790823128f54))
* **sync:** offer actionable optional coverage adoption ([1d56c34](https://github.com/Disble/dharness/commit/1d56c347330dcf0926d331fa4f32eb103382ef0e))

## [1.13.0](https://github.com/Disble/dharness/compare/v1.12.0...v1.13.0) (2026-10-15)


### Features

* **jsconfig:** bound native config exports without evaluating consumers ([b82a5a2](https://github.com/Disble/dharness/commit/b82a5a2dcfcf3e7757c2eb0a7033c27e7575f462))
* **mutate:** apply index coverage tiers to staged mutation scopes ([52bb1a1](https://github.com/Disble/dharness/commit/52bb1a137aebec2d1cd2691306045c8df0f073d8))
* **mutate:** exclude declared infrastructure from named mutation scopes ([7f716ef](https://github.com/Disble/dharness/commit/7f716efe6efa85eff575136e8670b9b30bfe4182))
* **policy:** expose read-only native coverage integration helper ([8d99589](https://github.com/Disble/dharness/commit/8d99589d9dc1a36dd97bdce1dcc789f8ea96a759))
* **policy:** resolve complete adopted source classifications ([bce6d86](https://github.com/Disble/dharness/commit/bce6d867cab61f1cde6be182cd44c5f366573f2d))
* **policy:** validate consumer-owned coverage tier declarations ([da6c154](https://github.com/Disble/dharness/commit/da6c1546930006cbe6dbd0da4a94392f292bf440))
* **setup:** distribute the coverage-tiers skill and its agent references ([e134f1f](https://github.com/Disble/dharness/commit/e134f1f5120eef54723948a463ab1d54063a56de))
* **setup:** embed the managed coverage runtime and its native entry ([65b335f](https://github.com/Disble/dharness/commit/65b335fa822302c8d7105c85f9f25bc4b3478107))
* **setup:** enforce the declared coverage tiers from the git hook ([76f5176](https://github.com/Disble/dharness/commit/76f51768d97220677cd053eef0aa835f7531db11))
* **setup:** splice the managed coverage regions into the project's vitest config ([7d07270](https://github.com/Disble/dharness/commit/7d072701ba22c6b93dada54ee9edd2c7fb8ae304))
* **tool:** render the coverage run for the project's own runner ([977df8e](https://github.com/Disble/dharness/commit/977df8e439d4edc4f72fb24989f304ad62874a89))


### Bug Fixes

* **cli:** accept a path reached through another spelling of the source directory ([974d88b](https://github.com/Disble/dharness/commit/974d88b3bbf4a319da2c4b61430133efa1b8f4cf))

## [1.12.0](https://github.com/Disble/dharness/compare/v1.11.0...v1.12.0) (2026-10-13)


### Features

* **setup:** add configurable file-line counting thresholds ([#72](https://github.com/Disble/dharness/issues/72)) ([e9db4f7](https://github.com/Disble/dharness/commit/e9db4f713cd345ffd318ca8fed01a46a8d03f48e))


### Bug Fixes

* **sync:** preserve project rule thresholds across setup runs ([#74](https://github.com/Disble/dharness/issues/74)) ([82c3159](https://github.com/Disble/dharness/commit/82c31599166ca2cee73d44743ddb5868f40470f0))

## [1.11.0](https://github.com/Disble/dharness/compare/v1.10.1...v1.11.0) (2026-10-08)


### Features

* **mutate:** run Stryker's dry run at normal priority and its mutants low ([5518860](https://github.com/Disble/dharness/commit/5518860cd064056590f912373fdc751d40541d9a))
* **runner:** lower a command's priority in flight when a condition fires ([93f5e29](https://github.com/Disble/dharness/commit/93f5e2910f2233d9542113b14c67a536cc5e75c4))

## [1.10.1](https://github.com/Disble/dharness/compare/v1.10.0...v1.10.1) (2026-10-07)


### Bug Fixes

* **mutate:** name the failed tests when the related step fails ([d4111df](https://github.com/Disble/dharness/commit/d4111dfe8fe46a5c867c468711effb4180e81810))
* **mutate:** run the related-test step at normal priority ([a4c7c07](https://github.com/Disble/dharness/commit/a4c7c0799ca66d00d4adacbd4d044549cdf0a47c))

## [1.10.0](https://github.com/Disble/dharness/compare/v1.9.2...v1.10.0) (2026-10-03)


### Features

* **check:** explain fallow's duplication ceiling when the gate fails ([b7e42d6](https://github.com/Disble/dharness/commit/b7e42d62ce51075a928511c8af4e0c933aae00ac))
* **sync:** report sources the ESLint layer cannot parse ([3f35cba](https://github.com/Disble/dharness/commit/3f35cba19193baa3b4d6ae7b7c2d01ff8a5377df))


### Bug Fixes

* **eslint:** match all recognized source extensions ([9dd562c](https://github.com/Disble/dharness/commit/9dd562cbe7ec546fe5802767945ec8e6263ab52f))
* **sync:** correct the extends premise and the collision verdict ([c59ef51](https://github.com/Disble/dharness/commit/c59ef51875c2b5b5cb7392a267e9ec7774bc2ded))

## [1.9.2](https://github.com/Disble/dharness/compare/v1.9.1...v1.9.2) (2026-09-16)


### Bug Fixes

* **mutate:** skip ignored entries already covered by a linked parent ([#58](https://github.com/Disble/dharness/issues/58)) ([3a7ca5f](https://github.com/Disble/dharness/commit/3a7ca5f92c77d07699abf85b7a0706f90b82b279))

## [1.9.1](https://github.com/Disble/dharness/compare/v1.9.0...v1.9.1) (2026-09-15)


### Bug Fixes

* **mutate:** decode Stryker string mutant ids in staged discover ([#56](https://github.com/Disble/dharness/issues/56)) ([2b16462](https://github.com/Disble/dharness/commit/2b1646296a5df0a4fb19787e7a705b5d2a58e777))

## [1.9.0](https://github.com/Disble/dharness/compare/v1.8.0...v1.9.0) (2026-09-14)


### Features

* **mutate:** aggregate related gate, retire vitest-list guard ([0b8b5e8](https://github.com/Disble/dharness/commit/0b8b5e8e81a5e1f8d41e1390d1163bb963efe176))
* **mutate:** aggregate related-test command constructors ([df70c43](https://github.com/Disble/dharness/commit/df70c435fa6023db7f638125241687102e06f772))
* **mutate:** discovery wiring and retained final scope ([8cb8261](https://github.com/Disble/dharness/commit/8cb8261dc6d152329db92bce8be44cd8e2ea2a46))
* **mutate:** managed MSP process with whole-tree ownership ([18f2b00](https://github.com/Disble/dharness/commit/18f2b00020bf1a2a6bc91310ff3105de7ba63c2c))
* **mutate:** per-range membership, retire test-name heuristic ([e8e1980](https://github.com/Disble/dharness/commit/e8e19805640b2b77197cdc04d7138e558b4b4298))
* **mutate:** related-test result parsing and outcome lines ([f03d0ee](https://github.com/Disble/dharness/commit/f03d0eec086be1acd76f3752ef9ed65ba3df4db1))
* **mutate:** sequential MSP configure/discover client ([d92e91a](https://github.com/Disble/dharness/commit/d92e91a3373ce176f62358c38dd8e17e211ed4a7))
* **mutate:** staged five-phase record and renderer ([ffcf93c](https://github.com/Disble/dharness/commit/ffcf93c6412257d508c27f8b0a0e30a1269f7572))
* **mutate:** strict MSP Content-Length JSON-RPC codec ([1a1aff0](https://github.com/Disble/dharness/commit/1a1aff03da123e586d50b6e69324521876b8a744))

## [1.8.0](https://github.com/Disble/dharness/compare/v1.7.6...v1.8.0) (2026-09-13)


### Features

* **mutate:** add --staged ([d40a1b9](https://github.com/Disble/dharness/commit/d40a1b98bd8716acfba34503796478602a35f602))
* **mutate:** materialise the index with ignored inputs linked ([2e53ae2](https://github.com/Disble/dharness/commit/2e53ae2a5e01d39d1f1ea8810c782abf87fc5470))
* **mutate:** print ignored mutants and the range-form escape ([feb6a87](https://github.com/Disble/dharness/commit/feb6a8777d1f9b43df077bd5b3ba272de0c0d629))
* **mutate:** read staged lines as mutation ranges ([62008c9](https://github.com/Disble/dharness/commit/62008c9d2e89c7793ba6669ab4d2225cceb196e6))
* **mutate:** refuse a vitest suite that cannot load ([e197c2e](https://github.com/Disble/dharness/commit/e197c2ece452b5306d54f56c2d7c19803bcbd496))
* **mutate:** skip staged files the compiler erases ([f394df4](https://github.com/Disble/dharness/commit/f394df40863333ad3d3c96682166a37472b865fe))


### Bug Fixes

* **mutate:** fail on mutants no test ran ([443a4ed](https://github.com/Disble/dharness/commit/443a4ed29dcc8aa5ef6d883311c539bd87ab1cf6))
* **mutate:** judge only the report this run wrote ([2b02abb](https://github.com/Disble/dharness/commit/2b02abbee515d6077db9059a31eb6ba79918f165))
* **mutate:** name every path in one --mutate argument ([31e6bdf](https://github.com/Disble/dharness/commit/31e6bdfaefc55074575834b6e4732b3e205516ab))
* **mutate:** stop printing "Every mutant was caught" when no in-scope mutant was actually tested (for example, every one was skipped as a static mutant under `ignoreStatic`); plain `dharness mutate` now says the mutants were skipped ([d40a1b9](https://github.com/Disble/dharness/commit/d40a1b98bd8716acfba34503796478602a35f602))

## [1.7.6](https://github.com/Disble/dharness/compare/v1.7.5...v1.7.6) (2026-09-12)


### Bug Fixes

* **gate:** ignore the GIT_DIR git exports into worktree hooks ([#50](https://github.com/Disble/dharness/issues/50)) ([0ce0654](https://github.com/Disble/dharness/commit/0ce06543be79a1c1dfc6e6f20e229f7f64041ded))

### Worth knowing if you wrote your own hook scripts

The mechanism behind this fix is not specific to dharness, and elsewhere it
fails quietly. `git` exports `GIT_DIR` into every hook it runs, and an
explicit `GIT_DIR` switches git's discovery off: `git rev-parse
--show-toplevel` then answers with the **current directory** rather than the
working tree root, and reports no error doing it.

So a script that derives a path prefix from `--show-toplevel` while running
under a hook manager's `root:` computes an empty prefix, filters its whole
input away, and reports success having checked nothing. Every dharness
project has a `root:` by construction. Reported from the field alongside this
defect, in a repository's own staged-mutation guard, where it had been inert
for every commit made inside a worktree — which is worse than the failure
fixed here, because nothing ever went red.

If such a script reads the index, clear `GIT_DIR` but keep `GIT_INDEX_FILE`:
`git commit --only <paths>` points it at a temporary index, so scrubbing both
silently widens the check from the commit under way to everything staged.

## [1.7.5](https://github.com/Disble/dharness/compare/v1.7.4...v1.7.5) (2026-08-30)


### Bug Fixes

* **setup:** name both builds in the withdrawal note ([#47](https://github.com/Disble/dharness/issues/47)) ([1c57fd6](https://github.com/Disble/dharness/commit/1c57fd61d83dcb4dcb2c095639ebe9f3257a8640))

## [1.7.4](https://github.com/Disble/dharness/compare/v1.7.3...v1.7.4) (2026-08-30)


### Bug Fixes

* **preset:** ask the withdrawal question over every probed path ([#45](https://github.com/Disble/dharness/issues/45)) ([24ed12e](https://github.com/Disble/dharness/commit/24ed12ed4785542b0ac5ca1b6915602e01b2ee28))

## [1.7.3](https://github.com/Disble/dharness/compare/v1.7.2...v1.7.3) (2026-08-30)


### Bug Fixes

* **preset:** withdraw a layer whose plugin the project already registers ([#43](https://github.com/Disble/dharness/issues/43)) ([c19cd10](https://github.com/Disble/dharness/commit/c19cd109dca842ff24c3c29e4fd0f54349e99184))

## [1.7.2](https://github.com/Disble/dharness/compare/v1.7.1...v1.7.2) (2026-08-30)


### Bug Fixes

* **sync:** fail when the config it just wrote cannot load ([#41](https://github.com/Disble/dharness/issues/41)) ([674fe18](https://github.com/Disble/dharness/commit/674fe1895c739f72e5b5950428e11728de5c793f))

## [1.7.1](https://github.com/Disble/dharness/compare/v1.7.0...v1.7.1) (2026-08-30)


### Bug Fixes

* **preset:** write an Expo ESLint config that actually loads ([#39](https://github.com/Disble/dharness/issues/39)) ([255f43f](https://github.com/Disble/dharness/commit/255f43f485c4c358874c5d32944a7265db67421a))

## [1.7.0](https://github.com/Disble/dharness/compare/v1.6.0...v1.7.0) (2026-08-21)


### Features

* **mutate:** show what each surviving mutant became ([5ba5e05](https://github.com/Disble/dharness/commit/5ba5e052f57653dce32b827388ee346ad0dc6e2c))


### Bug Fixes

* **gate:** check the commit being made, not the working tree ([#36](https://github.com/Disble/dharness/issues/36)) ([fd5a994](https://github.com/Disble/dharness/commit/fd5a994061e0489864307a87caba7934f84ef9ec))
* **mutate:** say what the cumulative table is, and add --fresh to skip it ([46dfe3c](https://github.com/Disble/dharness/commit/46dfe3cbe8913f65057d8324d4b2054e5aff2f3d))

## [1.6.0](https://github.com/Disble/dharness/compare/v1.5.1...v1.6.0) (2026-08-21)


### Features

* **check:** say why most of the gate's wait is dependency resolution ([f1c2838](https://github.com/Disble/dharness/commit/f1c28380f59c2ec62a8bcfa69c8a374c686a3557))
* **cli:** point init, setup and bootstrap at sync ([51fa3ad](https://github.com/Disble/dharness/commit/51fa3ad5acf14c3c06714d9bebbf1be4b0ff5fdb))
* **jsconfig:** resolve a default export bound to a const ([a036042](https://github.com/Disble/dharness/commit/a036042f89c680bfb166d56000ac5ed3328df064))
* **sync:** contribute only the ESLint layers the project lacks ([5784aba](https://github.com/Disble/dharness/commit/5784aba1d78eb6b1c53bee66d08964c00ea32f0d))


### Bug Fixes

* **check:** suppress the ignored-file warning dharness's own layer causes ([5f7b7cc](https://github.com/Disble/dharness/commit/5f7b7cc4af076a1b9b951f0b13c812016b005038))
* **sync:** report an unwired ESLint layer as delegated, not satisfied ([a01f206](https://github.com/Disble/dharness/commit/a01f206071b55306fc6f585ca947b49da9bfbb20))
* **sync:** stop reporting a snapshotted path that was never created ([e6dc525](https://github.com/Disble/dharness/commit/e6dc5255533abe64a3c3ea6a89de860d8e665c2f))
* **sync:** stop the file dharness owns from failing dharness's own rules ([4b638b9](https://github.com/Disble/dharness/commit/4b638b9e9935e08d9b1e624fed678334fdde21f2))
* **sync:** verify a commit hook carries the gate instead of trusting exit 0 ([eddd1a8](https://github.com/Disble/dharness/commit/eddd1a89a4c0a2633baaab2a00b116bf6cf8e80b))
* **sync:** write into lefthook's own scaffold instead of refusing it ([cdef364](https://github.com/Disble/dharness/commit/cdef3641d5453d27e5fe52f961d5435b2ac6e772))

## [1.5.1](https://github.com/Disble/dharness/compare/v1.5.0...v1.5.1) (2026-08-15)


### Bug Fixes

* deliver paths holding cmd.exe metacharacters to Windows shims ([#31](https://github.com/Disble/dharness/issues/31)) ([026052e](https://github.com/Disble/dharness/commit/026052e53abdb7dee5e34be62bcabef36f8b24c6))

## [1.5.0](https://github.com/Disble/dharness/compare/v1.4.1...v1.5.0) (2026-08-15)


### Features

* **jsconfig:** recognise a CommonJS flat config ([eeb6f58](https://github.com/Disble/dharness/commit/eeb6f585b4b6f279fd27aa7025d99925f7642093))
* **preset:** ship the ESLint presets the frameworks recommend ([bbac419](https://github.com/Disble/dharness/commit/bbac4193c553d54228005f8999bdaae6910c736d))


### Bug Fixes

* **eslint:** write an owned-config specifier Node can resolve ([bbac419](https://github.com/Disble/dharness/commit/bbac4193c553d54228005f8999bdaae6910c736d))
* **check:** name each stage after the subcommand it runs ([d9b53fb](https://github.com/Disble/dharness/commit/d9b53fbafa3142306edb79401ae3822020525648))
* **check:** scope fallow audit to the staged change ([84dad03](https://github.com/Disble/dharness/commit/84dad03054cd76e549b2e2fb0eac67f0f198a5e2))

### Upgrade note

`.dharness/eslint.config.js` was referenced without a leading `./`, which Node
reads as a package name rather than a relative path, so ESLint failed to start
with `ERR_INVALID_MODULE_SPECIFIER` on every conventional (non-split) layout.
Run `dharness sync` once after upgrading to rewrite the reference. The fix rides
in the `preset` commit above because it could not be separated from it at file
granularity.

## [1.4.1](https://github.com/Disble/dharness/compare/v1.4.0...v1.4.1) (2026-08-13)


### Bug Fixes

* **mutate:** keep the Stryker version the project declared ([8741e56](https://github.com/Disble/dharness/commit/8741e560add90946c79ccb616352f14e8945ae0f))
* **mutate:** keep the Stryker version the project declared ([13b5367](https://github.com/Disble/dharness/commit/13b536774e399fa93069c85ebbe5ef936938468e))

## [1.4.0](https://github.com/Disble/dharness/compare/v1.3.0...v1.4.0) (2026-08-13)


### Features

* **mutation:** refuse to score when the baseline suite is red ([b60b9a4](https://github.com/Disble/dharness/commit/b60b9a4f725f9514ea837d6489bb9e2da6b45419))


### Bug Fixes

* **mutate:** compare scope paths by slash on every platform ([b9be01b](https://github.com/Disble/dharness/commit/b9be01b34dc748780b2d54a7ba37eb7532e9b03a))
* **mutate:** run the Stryker the project installed, never a transient one ([4beaba2](https://github.com/Disble/dharness/commit/4beaba2f13d44647282e05a9066192a76d189e37))
* **mutate:** run the Stryker the project installed, never a transient one ([44a8fce](https://github.com/Disble/dharness/commit/44a8fce8f067ffc668a32c24e47bdff15746a997))
* **mutation:** stop the wrapper and its fixtures from addressing another repository ([055ff96](https://github.com/Disble/dharness/commit/055ff96df81b3074c772e9c120d333736f4e38fc))


### Performance Improvements

* **mutation:** let ditto scope the run, and stop merging the ranges flat ([a659721](https://github.com/Disble/dharness/commit/a65972194a5dd8617a9aecad2fbe7e215aa5a6d7))

## [1.3.0](https://github.com/Disble/dharness/compare/v1.2.0...v1.3.0) (2026-08-13)


### Features

* **sync:** make the report a result model, not a transcript ([#21](https://github.com/Disble/dharness/issues/21)) ([4f16015](https://github.com/Disble/dharness/commit/4f16015fa506217b9420c4fdc6f18e98dd495c90))

## [1.2.0](https://github.com/Disble/dharness/compare/v1.1.0...v1.2.0) (2026-08-12)


### Features

* **cli:** run ESLint in the gate, placed by measured cost not assumption ([e253aa6](https://github.com/Disble/dharness/commit/e253aa62f6b72a687cd3cbad726418a377507c36))
* **cli:** run fallow dupes, because audit does not enforce the ceiling ([149b924](https://github.com/Disble/dharness/commit/149b924f1f6e0bcddadbd4d011bb5a46a53840bf))
* **jsconfig:** parse eslint.config.js with a pure-Go tree-sitter parser ([546cf71](https://github.com/Disble/dharness/commit/546cf71048c37b90f6f26f8f228a5df9e95424f9))
* **preset:** layer eslint-config-next and eslint-config-expo into the owned config ([90e22f6](https://github.com/Disble/dharness/commit/90e22f60369f2dd8911b95579aef2d50409a629f))
* **preset:** opine on how fallow looks for duplication, not just how much ([0db3bca](https://github.com/Disble/dharness/commit/0db3bca06e8ba698f92e53c63a8cb7e2dc44a764))
* **setup:** splice or replace eslint.config.js instead of only writing it ([7a40835](https://github.com/Disble/dharness/commit/7a408351a3784f246eb98373ce17db9561787ac8))
* **setup:** write eslint.config.js when a project has none at all ([703f51d](https://github.com/Disble/dharness/commit/703f51d10781c06c04ef7284d9cf3ac2da77af6a))
* **setup:** write the owned ESLint factory config and repair its allow-list entry ([7227829](https://github.com/Disble/dharness/commit/7227829760944b64f786adb4c59fe23f27b7e30a))


### Bug Fixes

* **setup:** name the residue entries the note found, not a disjunction ([d40b995](https://github.com/Disble/dharness/commit/d40b99599ab9a0ebe3f02535e2cd6a771e8da1bb))
* **setup:** report doctor.config.json eslint residue instead of staying silent ([f28ee62](https://github.com/Disble/dharness/commit/f28ee62a83a5b5df4746052b472d85eb8aeea6bd))

## [1.1.0](https://github.com/Disble/dharness/compare/v1.0.2...v1.1.0) (2026-08-11)


### Features

* **preset:** add Next.js and Expo, and let a preset seed the prompt ([72339b3](https://github.com/Disble/dharness/commit/72339b391d88ccd1661f8f3bea279761934b180c))
* **preset:** add the registry and the region dharness rewrites ([53330fa](https://github.com/Disble/dharness/commit/53330fa8b4f783cd9d572507709f4b7c1f66230b))
* **preset:** add the Wails preset and let a match say what it could not read ([542dab1](https://github.com/Disble/dharness/commit/542dab1d9d36841ea863d789cb4dbdb8b7054911))
* **preset:** ship a cross-cutting duplication ceiling through generic ([116f542](https://github.com/Disble/dharness/commit/116f54272f896afa006a13923dc84eb7104678c5))
* **project:** derive folder-ownership's default from the tree, not a constant ([2094e6b](https://github.com/Disble/dharness/commit/2094e6b607cda679ec35d37c2cb46bac41ea5fe8))
* **setup:** report every contributed key the project also declares ([17b9295](https://github.com/Disble/dharness/commit/17b92955bea0475d7e12b560aaccbf0ffe2e9f0c))

## [1.0.2](https://github.com/Disble/dharness/compare/v1.0.1...v1.0.2) (2026-08-11)


### Bug Fixes

* **setup:** report a legacy lint config react-doctor cannot read ([bd9525e](https://github.com/Disble/dharness/commit/bd9525e3b52608b7f2b2e9a2cc378a2795d62e54))
* **setup:** report a project that declares its own fallow boundaries ([308c29e](https://github.com/Disble/dharness/commit/308c29e43e2d54fcabfd627b075d12dfb4e071e8))
* **setup:** ship folder-ownership off and let the project turn it on ([5506ad2](https://github.com/Disble/dharness/commit/5506ad21d13d58ecc4fe9fcded5ec1a7351342e2))

## [1.0.1](https://github.com/Disble/dharness/compare/v1.0.0...v1.0.1) (2026-08-11)


### Bug Fixes

* **setup:** install through the package manager instead of reading node_modules ([3afbe65](https://github.com/Disble/dharness/commit/3afbe65c6cfa60a5aa5d1cbe8b4c84f151cc0a72))

## [1.0.0](https://github.com/Disble/dharness/compare/v0.2.0...v1.0.0) (2026-08-11)


### ⚠ BREAKING CHANGES

* **cli:** dharness init no longer exists. There is one command, sync, which both adopts a repository and brings it up to date — there is no install command and a separate maintenance command (15). Anything invoking dharness init must call dharness sync instead. sync also writes now: the old read-only sync that only reported has been removed.

### Features

* **cli:** merge init into sync and make delegation a per-project answer ([af5f353](https://github.com/Disble/dharness/commit/af5f353c9b9256384d8bb9d4d735268c8dceffd2))

## [0.2.0](https://github.com/Disble/dharness/compare/v0.1.0...v0.2.0) (2026-08-10)


### Features

* run wrapped tools from remote latest ([5ac96c8](https://github.com/Disble/dharness/commit/5ac96c8bb0e2bfbe8b27347ad0843ff610dfd17e))


### Bug Fixes

* **setup:** restore package state after failed init ([01b05c7](https://github.com/Disble/dharness/commit/01b05c78cf56ba61b3e9d5dfbec127fc1b252964))

## 0.1.0 (2026-08-10)


### Features

* give dharness the local gate it installs everywhere else ([c3740c0](https://github.com/Disble/dharness/commit/c3740c0c2217657f490106024305d76ed3413357))
* one plan, two verbs — sync reports it, init applies it ([07926b8](https://github.com/Disble/dharness/commit/07926b8a0c2d45167b059db58c7dd613f1e5ef5e))
* record the measurement so sync can finish ([59d1cdc](https://github.com/Disble/dharness/commit/59d1cdc4b6881f2aaa6f3685dd342d0ba9bfecbb))
* tell the repository apart from the JS project inside it ([450007c](https://github.com/Disble/dharness/commit/450007cbd607b74dab5bd2c49a1a035d6ff0382c))
* wrap react-doctor, fallow and Stryker behind four commands ([420b7fb](https://github.com/Disble/dharness/commit/420b7fbda4442269804f5e4a92b6df9a6e0c17d8))


### Bug Fixes

* budget the dry run, which is where Stryker starts its processes ([2176b7b](https://github.com/Disble/dharness/commit/2176b7b43aada5222f3c930434c2475d1074b24c))
* check out LF on every platform ([e3414a4](https://github.com/Disble/dharness/commit/e3414a429f264bdeb989c042f811204e6adc0aba))
* do not run fallow before there is anything to compare against ([3f2f6c3](https://github.com/Disble/dharness/commit/3f2f6c38caa411b7cb95d9481cd2aef1ef5fa42e))
* give Stryker the paths it will actually read ([c73548f](https://github.com/Disble/dharness/commit/c73548f560f10d51b95b49343c890b16556181ff))
* gofmt check fails on the Windows runner ([a6d04c3](https://github.com/Disble/dharness/commit/a6d04c301d1f36f48667e38e631971a44160b866))
* make mutate mean something, verified against real Stryker ([7120785](https://github.com/Disble/dharness/commit/7120785270083999690ee272bc3fb60f7b8cf71a))
* stop the mutation sandbox leaking into the repository ([15e4c01](https://github.com/Disble/dharness/commit/15e4c0160ad3d7070c7ec7a63fb6a2e3f6547d01))
* sync reports setup, and can say there is nothing left ([51e94ec](https://github.com/Disble/dharness/commit/51e94ec734093d2f52c86515ab1a485e6d89ad5a))

## Changelog

This file is generated by release-please from the conventional commit messages
on main. Nothing here is written by hand: an entry that has to be maintained is
an entry that can disagree with the history it claims to describe.

Commits prefixed `docs:`, `test:` and `chore:` are left out — they change
nothing a person installing this needs to know about.
