# Changelog

All notable changes to GrammarForge are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Unreleased

### Added

* linux/arm64 bridge image + Apple Silicon / Metal setup docs ([#TBD](https://github.com/legion-works/grammar-forge/commit/TBD))

### CI

* publish multi-arch bridge image (amd64 + arm64) ([#TBD](https://github.com/legion-works/grammar-forge/commit/TBD))
* ship Firefox + Vencord release artifacts ([#TBD](https://github.com/legion-works/grammar-forge/commit/TBD))

## [0.28.1](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.28.0...grammar-forge-v0.28.1) (2027-01-01)


### Bug Fixes

* **opencode:** keep the cursor at its words when one key applies all fixes ([652face](https://github.com/legion-works/grammar-forge/commit/652face5037e92b8352059667b3b5f547b4204ec))
* **opencode:** show no notice on an OpenCode version without a live test ([6780e68](https://github.com/legion-works/grammar-forge/commit/6780e681de1261edcd719e6ab01df5150410badd))

## [0.28.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.27.0...grammar-forge-v0.28.0) (2027-01-01)


### Features

* **bridge:** update Harper to 3.5.0 ([367d166](https://github.com/legion-works/grammar-forge/commit/367d166d85c25e4334108612f7ff1133fd371fd5))

## [0.27.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.26.0...grammar-forge-v0.27.0) (2027-01-01)


### Features

* **bridge:** keep chat marks where the sentence requires the verb form ([d6ec9c7](https://github.com/legion-works/grammar-forge/commit/d6ec9c77864791450700939a960bc8197f33ba08))

## [0.26.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.25.0...grammar-forge-v0.26.0) (2026-12-31)


### Features

* **bridge:** add a limit for changes of tense in chats ([c3d74eb](https://github.com/legion-works/grammar-forge/commit/c3d74eb3c7d2fba1aaa30de50a62d8df74e7c243))

## [0.25.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.24.0...grammar-forge-v0.25.0) (2026-12-30)


### Features

* **bridge:** hide marks in emoji codes and capital-only marks in chats ([567d4d3](https://github.com/legion-works/grammar-forge/commit/567d4d37b44f95cbecec95ed96d7bf4739ecefcd))

## [0.24.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.23.1...grammar-forge-v0.24.0) (2026-12-30)


### Features

* **bridge:** put the nearer word first in spelling suggestions ([58b4471](https://github.com/legion-works/grammar-forge/commit/58b44713c13603aa2cddae12dfdde31bad1d0e25))
* **opencode:** support OpenCode 2.7.0 and two chats at the same time ([cdfb8d5](https://github.com/legion-works/grammar-forge/commit/cdfb8d5b14c2868a2e383de0058427137b880b2e))

## [0.23.1](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.23.0...grammar-forge-v0.23.1) (2026-12-29)


### Bug Fixes

* **bridge:** hide the spelling edit of a name whose capital letters are hidden ([ffbfab1](https://github.com/legion-works/grammar-forge/commit/ffbfab11bf88f43846bb4c7cb94ea5622364db91))
* **bridge:** keep the spelling edit of a name if one adjacent key is wrong ([27f0dc5](https://github.com/legion-works/grammar-forge/commit/27f0dc554d5ee91e6354c1ac7a18f26eab96b237))

## [0.23.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.22.0...grammar-forge-v0.23.0) (2026-12-29)


### Features

* **bridge:** hide selected Harper rules in chat messages only ([3103d6d](https://github.com/legion-works/grammar-forge/commit/3103d6dc9ed906e8f083723bbaa1da44ddcf7665))


### Bug Fixes

* **bridge:** put a word of the user dictionary first if it is in the list ([c430280](https://github.com/legion-works/grammar-forge/commit/c430280b92d94ebd795638298873a09637c43e59))

## [0.22.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.21.0...grammar-forge-v0.22.0) (2026-12-29)


### Features

* **bridge:** suggest words of the user dictionary and check text in capitals ([bd6e15e](https://github.com/legion-works/grammar-forge/commit/bd6e15e39d77d3c24a3ae4163b6f6d5159818397))

## [0.21.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.20.1...grammar-forge-v0.21.0) (2026-12-28)


### Features

* **bridge:** mark more typing errors and fewer names in chat messages ([9f9935f](https://github.com/legion-works/grammar-forge/commit/9f9935fa7ddd5c77a97abe91e5fa474649b73d44))

## [0.20.1](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.20.0...grammar-forge-v0.20.1) (2026-12-27)


### Bug Fixes

* **bridge:** find short Afrikaans texts with a large word list ([6a48c63](https://github.com/legion-works/grammar-forge/commit/6a48c6360a98a1ffc8e176c21d768b4b493728f3))

## [0.20.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.19.1...grammar-forge-v0.20.0) (2026-12-27)


### Features

* **bridge:** set GECToR confidence limits for each type of edit in chat ([7988722](https://github.com/legion-works/grammar-forge/commit/79887227b7553e69a2997a21589746932301ba87))
* **opencode:** apply the nearest correction without a cursor movement ([9dcd4d6](https://github.com/legion-works/grammar-forge/commit/9dcd4d6516747827f7d6fbfdecb0224d2a814372))
* **vencord:** apply the mark at the caret with the accept key ([9aad0bc](https://github.com/legion-works/grammar-forge/commit/9aad0bc4b5ef8c0fda80eaea941d40268fd2637e))


### Bug Fixes

* **bridge:** keep a new full stop and its capital letter together ([94545a5](https://github.com/legion-works/grammar-forge/commit/94545a513ec402eaa32bb5be4d5f0bf9d1d04c23))
* **vencord:** keep the text right after two fast accept keys ([abdd11f](https://github.com/legion-works/grammar-forge/commit/abdd11f4cd4ac534f2c1e709b7bbb8fcb2f542e8))

## [0.19.1](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.19.0...grammar-forge-v0.19.1) (2026-12-26)


### Bug Fixes

* **bridge:** give the memory of the model load back to the system ([d016a37](https://github.com/legion-works/grammar-forge/commit/d016a37756ab2fbc615091de42f48ef10440a565))
* **bridge:** keep the backticks of code in GECToR suggestions ([70ab421](https://github.com/legion-works/grammar-forge/commit/70ab421fab4cc9a5de09a172076a3b1d68552530))
* **bridge:** treat "it's" as a function word in capital letter repair ([c5e3866](https://github.com/legion-works/grammar-forge/commit/c5e3866d876a809d8e7f3e548e1a89ce5ae472dc))

## [0.19.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.18.1...grammar-forge-v0.19.0) (2026-12-26)


### Features

* **bridge:** do not check sentences in Afrikaans ([dc979ad](https://github.com/legion-works/grammar-forge/commit/dc979ad31c1eab7db3ce2730083907441ea9b3ed))
* **bridge:** hide spelling marks on unknown names ([bbdb9df](https://github.com/legion-works/grammar-forge/commit/bbdb9df137e8e8427d0848de1f40f6b1426df593))


### Bug Fixes

* **bridge:** accept a lower-case start in chat with a name or a question ([cd27a5b](https://github.com/legion-works/grammar-forge/commit/cd27a5b9bf9157f5f075b80beae1910cc3bf3b47))
* **bridge:** delete one space together with a word in GECToR edits ([2bbe300](https://github.com/legion-works/grammar-forge/commit/2bbe300dcd1c409a0abf2e3db63086f27ef5059c))
* **bridge:** drop three types of incorrect Harper suggestions ([4b53493](https://github.com/legion-works/grammar-forge/commit/4b53493d46904a1cb528bfb6c3ead1edc52313fb))
* **bridge:** keep "could have" when the same modal ends another clause ([9fa2e97](https://github.com/legion-works/grammar-forge/commit/9fa2e9753f10942b9ab16912c612545f3cdb44e5))
* **bridge:** keep the space before a last dash, slash or ellipsis ([1fb71a4](https://github.com/legion-works/grammar-forge/commit/1fb71a41dc77bc2cbc17f2aed829d2373f80f730))
* **bridge:** turn off seven Harper rules for style and regional words ([ff2f01d](https://github.com/legion-works/grammar-forge/commit/ff2f01df1959d26162545577f4875ae27a4ff93e))
* **eval:** keep an insertion before a replaced word in the M2 reference ([4a6ff2d](https://github.com/legion-works/grammar-forge/commit/4a6ff2d2efa528a8543190f8501e1a4493446296))

## [0.18.1](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.18.0...grammar-forge-v0.18.1) (2026-12-26)


### Bug Fixes

* **bridge:** keep the meaning of contractions in GECToR suggestions ([5d8bc11](https://github.com/legion-works/grammar-forge/commit/5d8bc11259da508f93a8e19b9d86f265ead16c95))

## [0.18.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.17.0...grammar-forge-v0.18.0) (2026-12-26)


### Features

* **bridge:** add a low-memory mode for GECToR ([e121c63](https://github.com/legion-works/grammar-forge/commit/e121c63b4e950af6e9b8ab8b1c1f903cc25c3fa5))
* **bridge:** build and install the bridge natively on macOS ([fd02672](https://github.com/legion-works/grammar-forge/commit/fd02672cf6038e678fb7fed5f708f619d1f25632))


### Bug Fixes

* **bridge:** limit the memory of Harper ([896d6d2](https://github.com/legion-works/grammar-forge/commit/896d6d207f784b079537652fd575fd4feaf8b846))
* **browser:** stay quiet without a bridge and recover alone ([3ab497f](https://github.com/legion-works/grammar-forge/commit/3ab497f1a80faf371929a913b83de433b05f2e01))
* **opencode:** remove old marks without a bridge and recover alone ([1640cb3](https://github.com/legion-works/grammar-forge/commit/1640cb394735124c59b692fddf441b558d36b1ad))
* **vencord:** stay quiet without a bridge and recover alone ([ea87bfc](https://github.com/legion-works/grammar-forge/commit/ea87bfcd37e15da737c4df770b08290e1d8c520d))

## [0.17.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.16.0...grammar-forge-v0.17.0) (2026-12-25)


### Features

* **bridge:** hide spelling marks that the user ignores again and again ([c9e0178](https://github.com/legion-works/grammar-forge/commit/c9e01782fc9c7ff57934e05333f46345dcfaf50d))
* **vencord:** send the ignored signal for marks in a sent message ([49c4a9a](https://github.com/legion-works/grammar-forge/commit/49c4a9abf2de157e1a1ecbc9a67dbb36fbaaa4d2))


### Bug Fixes

* **bridge:** warn about settings that the bridge cannot read ([483d34b](https://github.com/legion-works/grammar-forge/commit/483d34bb15521ea2e5fd3f8241e7fc0c048d2540))
* **opencode:** undo a replaced word with one press ([40377ae](https://github.com/legion-works/grammar-forge/commit/40377ae4ed0d627c0c2b07f9b7d8f7a56d8698be))

## [0.16.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.15.0...grammar-forge-v0.16.0) (2026-12-22)


### Features

* **bridge:** add a minimum confidence for GECToR suggestions ([d45ccd6](https://github.com/legion-works/grammar-forge/commit/d45ccd60a0eecd4177fb96619ec64da5863bacb3))
* **bridge:** hide GECToR edits on an unfinished word ([f1d66e5](https://github.com/legion-works/grammar-forge/commit/f1d66e55032cd40dacf1fd16c24176e3dc0cc02e))
* **opencode:** support OpenCode 2.6.4 to 2.6.7 ([fbf5801](https://github.com/legion-works/grammar-forge/commit/fbf58016ed1eb32a7d9fc8597399ae3486c02253))

## [0.15.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.14.0...grammar-forge-v0.15.0) (2026-12-22)


### Features

* **bridge:** hide unneeded SpellCheck suggestions ([1a9624c](https://github.com/legion-works/grammar-forge/commit/1a9624cbe2b673eb3b8f0f7c1f40fc66d747dafe))
* **opencode:** support OpenCode 2.6.0, 2.6.1 and 2.6.3 ([035b4dc](https://github.com/legion-works/grammar-forge/commit/035b4dcad2c075c5e0b61caad3f82b2fa3ce3592))


### Bug Fixes

* **clients:** stop automatic package downloads in check runners ([570289f](https://github.com/legion-works/grammar-forge/commit/570289f67b6fd6ccb69a10ebbfb4c1af021cdf61))
* **opencode:** take composer offsets from the editor ([17be908](https://github.com/legion-works/grammar-forge/commit/17be908e0b27fe3d182ed4c07f82cf9bbf201860))
* **opencode:** undo an applied fix in one step ([1d366ac](https://github.com/legion-works/grammar-forge/commit/1d366acc631e1b94afb2bb09a03c7d3b915493f6))

## [0.14.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.13.0...grammar-forge-v0.14.0) (2026-12-16)


### Features

* **bridge:** add an opt-in terse chat filter for GECToR ([28f05e1](https://github.com/legion-works/grammar-forge/commit/28f05e10b98d98267c38148e80ca48cec6b0c4ad))
* **bridge:** learn the user's vocabulary for spelling suggestions ([de0c5da](https://github.com/legion-works/grammar-forge/commit/de0c5da053b8167d45add113ceaea9c35790b075))
* **opencode:** support OpenCode 2.4.6 ([33cfb04](https://github.com/legion-works/grammar-forge/commit/33cfb04777f26c7dec487d49e8937489e8b20ae3))
* **opencode:** support OpenCode 2.5.1 ([1ec431d](https://github.com/legion-works/grammar-forge/commit/1ec431d0a020cb35376bba904071da0581398c90))


### Bug Fixes

* **bridge:** keep Discord markup and invisible characters in chat filters ([344fd29](https://github.com/legion-works/grammar-forge/commit/344fd298a02dd158660d62482b024d0dcf6865ae))
* **bridge:** update golang.org/x/net to v0.64.0 ([44c4c29](https://github.com/legion-works/grammar-forge/commit/44c4c2929d7cce38c29bc149dd7a2bcb4ed3ca84))

## [0.13.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.12.0...grammar-forge-v0.13.0) (2026-12-10)


### Features

* **bridge:** update Harper to 3.4.0 ([510c525](https://github.com/legion-works/grammar-forge/commit/510c5259f34f2e807a13c0c12de2c0352d966ef4))

## [0.12.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.11.0...grammar-forge-v0.12.0) (2026-12-10)


### Features

* **opencode:** support OpenCode 2.4.5 ([7b77572](https://github.com/legion-works/grammar-forge/commit/7b77572ca4859a3a17de4303fa96e52d7eb4110a))


### Bug Fixes

* **bridge:** build with Go 1.26.12 and serde_json 1.0.157 ([8d351fd](https://github.com/legion-works/grammar-forge/commit/8d351fdfd6f98922cd960e4aab5b80ba872e2a03))

## [0.11.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.10.0...grammar-forge-v0.11.0) (2026-12-03)


### Features

* **opencode:** support OpenCode 2.4.4 ([e609859](https://github.com/legion-works/grammar-forge/commit/e609859bf8a1119911dacc2eaf48265af10c3cdb))


### Bug Fixes

* **bridge:** update Harper native dependencies for security advisories ([4b5ce56](https://github.com/legion-works/grammar-forge/commit/4b5ce56b460a4d516bb6f4dc931830858498da78))
* **opencode:** open the card after a mouse click ([466b498](https://github.com/legion-works/grammar-forge/commit/466b498cf440022038c719e3a71dcf8c6319959f))
* **vencord:** match the real Vencord chat-bar types ([7746e95](https://github.com/legion-works/grammar-forge/commit/7746e95bab730afc6b5511d8ca89edaa797ada92))

## [0.10.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.9.0...grammar-forge-v0.10.0) (2026-11-30)


### Features

* **eval:** measure advisory spelling detection ([fe22467](https://github.com/legion-works/grammar-forge/commit/fe2246720cdb7ed8c54ad876b4004f74e6cbd51c))


### Bug Fixes

* **clients:** show fix counts only when they differ ([46e3e22](https://github.com/legion-works/grammar-forge/commit/46e3e22f94d6624d82d79f714fe922ed3bb58011))
* **clients:** wait for final advisory candidates ([d173bde](https://github.com/legion-works/grammar-forge/commit/d173bde980c88ecc8c09c9d679d444eace177788))
* **eval:** stabilize ERRANT breakdown order ([725a02f](https://github.com/legion-works/grammar-forge/commit/725a02ff71bd21bce0a9a850918ee1f7ce936381))
* **opencode:** add v2.4.3 host compatibility ([0ed7d6a](https://github.com/legion-works/grammar-forge/commit/0ed7d6a3d89960ea91c80b7b270eda5be28e856f))

## [0.9.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.8.0...grammar-forge-v0.9.0) (2026-11-30)


### Features

* **bridge:** record applied advisory replacements ([8a4bfa8](https://github.com/legion-works/grammar-forge/commit/8a4bfa8bff831a2eaaf27a9dc33a0e31956dac87))
* **clients:** support opt-in spelling advisories ([3aa6568](https://github.com/legion-works/grammar-forge/commit/3aa6568822db49d1c4f004bcb777cc6237c5c779))

## [0.8.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.7.0...grammar-forge-v0.8.0) (2026-11-30)


### Features

* **bridge:** add opt-in advisory suggestions ([c4a785a](https://github.com/legion-works/grammar-forge/commit/c4a785a20300dc8b9cc933738ce5243ea9dcd916))


### Bug Fixes

* **bridge:** enable Harper question agreement by default ([43ff501](https://github.com/legion-works/grammar-forge/commit/43ff5019b36991aa31a317ce5b161bc5dbc7ba84))

## [0.7.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.6.0...grammar-forge-v0.7.0) (2026-11-30)


### Features

* **bridge:** attribute fast-path suggestions to rules ([e865133](https://github.com/legion-works/grammar-forge/commit/e865133603fca616b85367f4c769fd8b56b5cba6))


### Bug Fixes

* **bridge:** document and test rule id contracts ([7b69651](https://github.com/legion-works/grammar-forge/commit/7b69651c9492be7ae95cd556c9c819a60ee696bb))
* **ci:** reject skips for required jobs ([435e63e](https://github.com/legion-works/grammar-forge/commit/435e63e89f9b2aac5bb66345ebbe94ad8e9a6b29))
* **eval:** reject invalid comparator measurements ([a035616](https://github.com/legion-works/grammar-forge/commit/a035616a6b09949d4f865056a286c1550c7ec809))
* **eval:** require complete gate measurements ([d51fbfc](https://github.com/legion-works/grammar-forge/commit/d51fbfcc2fc106d272cd442e7dc1704489d24a09))
* **scripts:** fail on incomplete smoke checks ([825d457](https://github.com/legion-works/grammar-forge/commit/825d45720d5f65233c69a6ac1dee19e485932760))
* **scripts:** fail on LanguageTool readiness timeout ([94b9f90](https://github.com/legion-works/grammar-forge/commit/94b9f900e7fe848adafface888ed2231f5b18c0b))

## [0.6.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.5.1...grammar-forge-v0.6.0) (2026-11-30)


### Features

* **bridge:** abstain on ambiguous spelling edits ([853868e](https://github.com/legion-works/grammar-forge/commit/853868e558dfa21997cab82a717d74dca9c53911))


### Bug Fixes

* **bridge:** skip Harper lints without edits ([bcab44c](https://github.com/legion-works/grammar-forge/commit/bcab44c0c6a09b4009395a3be8b0fdac8ec24088))

## [0.5.1](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.5.0...grammar-forge-v0.5.1) (2026-11-30)


### Bug Fixes

* **bridge:** cache Harper git dependencies ([546e3a1](https://github.com/legion-works/grammar-forge/commit/546e3a14659b76953098b41dc7d3739d7e8515ca))
* **bridge:** preserve casual Harper contractions ([3be3d0a](https://github.com/legion-works/grammar-forge/commit/3be3d0a7aeba416521400927c3afb30e0f49053f))

## [0.5.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.4.0...grammar-forge-v0.5.0) (2026-11-30)


### Features

* **bridge:** use the measured Harper 3.3 rules ([3ea404e](https://github.com/legion-works/grammar-forge/commit/3ea404ee55e44a85d439725dd4fd80598b22ac48))


### Bug Fixes

* **deps:** keep esbuild within the range wxt declares ([c8045f5](https://github.com/legion-works/grammar-forge/commit/c8045f5cf31065097c20b6769c559251a20d2e51))
* **deps:** update golang.org/x/image ([30d9d75](https://github.com/legion-works/grammar-forge/commit/30d9d757f4f861a53262ca86dd7adf02813dca6d))
* **deps:** update vulnerable browser dependencies ([6a1bea9](https://github.com/legion-works/grammar-forge/commit/6a1bea905afc6ca42f133f3780b90d2d9fbdca73))
* **deps:** update vulnerable opencode dependencies ([247bee3](https://github.com/legion-works/grammar-forge/commit/247bee3da54bfefd94c13ea4aebe6f7be5b2a37b))
* **deps:** update vulnerable vencord dependencies ([2f0e6bd](https://github.com/legion-works/grammar-forge/commit/2f0e6bd69f86f22f8ac3eefed619bdd4ef4b997b))
* **docker:** lock the shared cargo registry cache during parallel Rust builds ([e1ebd4c](https://github.com/legion-works/grammar-forge/commit/e1ebd4cd47ef3f2188df0840b5a5d3b80b58655d))

## [0.4.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.3.0...grammar-forge-v0.4.0) (2026-11-29)


### Features

* **scripts:** preflight check for GPU container support ([#4](https://github.com/legion-works/grammar-forge/issues/4)) ([4957568](https://github.com/legion-works/grammar-forge/commit/4957568dd39996fa0f93f8a4d01fa0af62c4d31d))


### Bug Fixes

* **ci:** dispatch checks for release-please pull requests ([5b82421](https://github.com/legion-works/grammar-forge/commit/5b82421b6dbb424904195bd859305ac4dc92cbc2))
* **docker,scripts:** address review of the data ownership and GPU preflight changes ([9e13c8c](https://github.com/legion-works/grammar-forge/commit/9e13c8c2b1f02ec33662ab884747d95b4555b639))
* **docker:** run the bridge as the host user so data/ stays user-owned ([#3](https://github.com/legion-works/grammar-forge/issues/3)) ([cb6c4f3](https://github.com/legion-works/grammar-forge/commit/cb6c4f315707818d62c39a16b477823ad785a2d8))
* **gector:** log when the verb-form vocabulary is missing ([13d71a8](https://github.com/legion-works/grammar-forge/commit/13d71a802415ec1b7bc1130d23810d96d3a8f98c))
* **scripts:** build a loadable GECToR config from the pinned upstream revision ([bf4fc4f](https://github.com/legion-works/grammar-forge/commit/bf4fc4f2fff06186eda65a9a9038862ffffb73bb))

## [0.3.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.2.2...grammar-forge-v0.3.0) (2026-11-29)


### Features

* **bridge:** chat and code false-positive filters for the fast path behind GF_FASTPATH_CHAT_FILTERS ([f0bf826](https://github.com/legion-works/grammar-forge/commit/f0bf826536651404e8463edf9126bae853f5512d))
* **bridge:** pair restored GECToR capitalization with its sentence boundary behind GF_FASTPATH_PAIRED_CAPITALIZATION ([4f64864](https://github.com/legion-works/grammar-forge/commit/4f64864ef1ae0da6e5eec404aed325e965a97fa5))
* **opencode:** adapt the OpenCode 2 composer ([7c379d1](https://github.com/legion-works/grammar-forge/commit/7c379d178c47fc64e67452caf135832418ae4ba1))
* **opencode:** attach on untested OpenCode versions with a warning ([3af5ab6](https://github.com/legion-works/grammar-forge/commit/3af5ab6fa6efa4d159734bb7f42dccb4a521ccdc))
* **opencode:** mask secret-shaped text before bridge requests ([251f47f](https://github.com/legion-works/grammar-forge/commit/251f47fb7e69fedba13f2db0318a24540723a54b))
* **opencode:** ship the OpenCode 2 TUI plugin ([fea49b3](https://github.com/legion-works/grammar-forge/commit/fea49b3145ada2c7cef784090115aab4557add92))
* **opencode:** show a card for the pinned suggestion ([8d5f719](https://github.com/legion-works/grammar-forge/commit/8d5f719e4d4894c75ebd5f0f8a73699154891972))


### Bug Fixes

* **bridge-client:** share strict loopback validation ([acb4931](https://github.com/legion-works/grammar-forge/commit/acb49312236ee3947dc83e7ee5d21449f7acd313))
* **bridge:** drop invalid-span suggestions before logging so valid edits keep IDs ([e5e8e8e](https://github.com/legion-works/grammar-forge/commit/e5e8e8e3d1d61a5a813abca71bf2d2bcb7faa558))
* **bridge:** emit paired capitalization only from final selection and validate its boundary ([2dd7a8a](https://github.com/legion-works/grammar-forge/commit/2dd7a8a94a7c88be1742df5c1e59bd1a39e9909c))
* **bridge:** keep grammar edits over overlapping style edits ([84fbebb](https://github.com/legion-works/grammar-forge/commit/84fbebb28dec3933477b457ac40e6e87a3c547c4))
* **bridge:** narrow fast-path chat filters and filter before overlap resolution ([a25d2be](https://github.com/legion-works/grammar-forge/commit/a25d2be4279e8cc8d432b45a61a915dbc37d6584))
* **bridge:** prevent missed Harper reloads at startup ([63c5bd6](https://github.com/legion-works/grammar-forge/commit/63c5bd622bbfc5502bb64e06e6b56b7e14542855))
* **bridge:** repair the arm64 ONNX Runtime download ([6f6a981](https://github.com/legion-works/grammar-forge/commit/6f6a9814417b507f011b3676d405ae86d7e9a338))
* **bridge:** skip invalid spans in personalization examples ([a8a4061](https://github.com/legion-works/grammar-forge/commit/a8a406163643a9384903c4726736926364e9386e))
* **bridge:** update Go toolchain and x/net for GO-2026-6611 ([09e4dfa](https://github.com/legion-works/grammar-forge/commit/09e4dfac5890d0cbadf950baed39af3616748ad7))
* **bridge:** upgrade sqlite driver past the WAL-reset bug ([f8f500e](https://github.com/legion-works/grammar-forge/commit/f8f500ebcfbf8d71e25ea37797a90f71a434e923))
* **bridge:** validate spans before merge and dedup; treat empty LLM output as a failed generation ([72dd34b](https://github.com/legion-works/grammar-forge/commit/72dd34bf35a3b65208af73a0e3b119756dd112c8))
* **opencode:** avoid host key binding collisions ([f7ef91f](https://github.com/legion-works/grammar-forge/commit/f7ef91f0a98dc5cca602e0eb055ef897438544e0))
* **opencode:** block bridge requests through ambient proxies ([26cfdae](https://github.com/legion-works/grammar-forge/commit/26cfdae231b0f774803b6faa01dcaad3a2c852cf))
* **opencode:** clear pinned suggestions when the composer loses focus ([3f00e6d](https://github.com/legion-works/grammar-forge/commit/3f00e6d58ee44b1d086eaceda4164dc679c8c38e))
* **opencode:** contain debug log write failures and cap buffered bytes ([1531f9e](https://github.com/legion-works/grammar-forge/commit/1531f9e5574c62c5e07f1958e4c8667038c0ef46))
* **opencode:** force direct bridge fetches on supported Bun ([393b4a2](https://github.com/legion-works/grammar-forge/commit/393b4a2c16a1ef46b0066b619b880e89fcd01b23))
* **opencode:** include object-form and leader host keys in the collision guard ([38074d3](https://github.com/legion-works/grammar-forge/commit/38074d383b46e4e135e44165e79a70f4228bd2a3))
* **opencode:** mask quoted credentials and recognize PEM lines ([6517fd0](https://github.com/legion-works/grammar-forge/commit/6517fd0174f8eb17df80ce60f694cbfa4efba1b6))
* **opencode:** preserve host keys and isolate tests ([19f3550](https://github.com/legion-works/grammar-forge/commit/19f3550bb7316f983b21773969dad5f6424b7922))
* **opencode:** protect composer edits and correction payloads ([5b0ab8d](https://github.com/legion-works/grammar-forge/commit/5b0ab8db1bc0d8a14b48fb1ce887460c443368e8))
* **opencode:** refine credential masking ([bf7e190](https://github.com/legion-works/grammar-forge/commit/bf7e190dc706e1bda155e0d0b941798494ea08a5))
* **opencode:** reject a read-only composer cursor ([706839b](https://github.com/legion-works/grammar-forge/commit/706839b91d7964bfbd2fb8ec68030534693d4d51))
* **opencode:** render the pinned card in full-width slots ([c02fa91](https://github.com/legion-works/grammar-forge/commit/c02fa916b08d878f9678c208ba357fd2b283508c))
* **opencode:** write the debug log asynchronously so disk stalls cannot block the TUI ([30c5a1b](https://github.com/legion-works/grammar-forge/commit/30c5a1b824f0785854621f006effb370c4ca4797))
* **overlay:** flip the rephrase control above when the clear rect leaves no room below ([d542a2e](https://github.com/legion-works/grammar-forge/commit/d542a2e9841ed1032693e772fbd8e2b321d65747))
* **overlay:** keep the correction popover clear of the composer and toolbar ([e21d552](https://github.com/legion-works/grammar-forge/commit/e21d552cf7a70dfa15b1335bde257a382e2b5998))
* **overlay:** place clear-rect surfaces on the side that fits ([5f64857](https://github.com/legion-works/grammar-forge/commit/5f6485788f849a96666955b2c7421f22d47e8287))
* **scripts:** normalize the tokenizer archive only when it contains LLVM bitcode ([5c9e318](https://github.com/legion-works/grammar-forge/commit/5c9e31838962133968826f1671c2371bbcbe9dc4))
* **scripts:** strip LLVM bitcode from the tokenizer archive for Go 1.26.11 ([b6ea9ed](https://github.com/legion-works/grammar-forge/commit/b6ea9edd1a005256a8e767d9b6fdaa01a370f300))

## [0.2.2](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.2.1...grammar-forge-v0.2.2) (2026-09-24)


### Bug Fixes

* **browser:** reject stale zero-width insertions before apply ([d79a119](https://github.com/legion-works/grammar-forge/commit/d79a119f68a528580bae89b5ea85bd8ed50ecee2))
* **browser:** resolve panel clicks against live items after a re-check ([83a9182](https://github.com/legion-works/grammar-forge/commit/83a9182456e88e89b961be07586337d0aee094b1))
* **deps:** patch called vulnerabilities (grpc v1.83.2, x/net v0.58.0, Go 1.26.6) ([a9d13e1](https://github.com/legion-works/grammar-forge/commit/a9d13e15c705031dff3bd95992cb05633af8dfe5))
* **vencord:** keep rephrase and dictionary undo toasts clear of composer ([e28a2ca](https://github.com/legion-works/grammar-forge/commit/e28a2caab73ba8a9164b30c9dd09ed9477e7ddc9))
* **vencord:** keep undo toast clear of the composer ([75629f0](https://github.com/legion-works/grammar-forge/commit/75629f0c404405cae647d02dc96096082dc05336))

## [0.2.1](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.2.0...grammar-forge-v0.2.1) (2026-09-24)


### Bug Fixes

* **browser:** preserve relay responses and aborts ([d0e2b6b](https://github.com/legion-works/grammar-forge/commit/d0e2b6b888a5a15b132a5c4997b78a095395025d))
* **browser:** relay bridge requests through worker ([99443ff](https://github.com/legion-works/grammar-forge/commit/99443ff8226912f2b604e47ab894b677f2cd24d9))
* **correction:** deduplicate zero-width suggestions ([8ceae07](https://github.com/legion-works/grammar-forge/commit/8ceae07bec1920668f36bc4fe1f2a5454173103d))

## [0.2.0](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.1.1...grammar-forge-v0.2.0) (2026-07-11)


### Features

* **bridge:** linux/arm64 image support ([eb7e630](https://github.com/legion-works/grammar-forge/commit/eb7e6300d6de36fed6c69a31e5d71493c183f30c))

## [0.1.1](https://github.com/legion-works/grammar-forge/compare/grammar-forge-v0.1.0...grammar-forge-v0.1.1) (2026-07-11)


### Bug Fixes

* **compose:** default to the GHCR bridge image + verify model mounts ([b83a92b](https://github.com/legion-works/grammar-forge/commit/b83a92b15d677e711179da11fb07778d46d53a58))
* **compose:** pin bridge image to release version (dclint) + release-please bump annotation ([a99acca](https://github.com/legion-works/grammar-forge/commit/a99acca79b61ef3a7a91cdbae193270b6dd2e30e))
* **scripts:** correct hugot native-lib asset names + make fetch-models fully idempotent ([4aed4a2](https://github.com/legion-works/grammar-forge/commit/4aed4a2d39e0b2e0c06173be57d81d38b348b8c7))

## 0.1.0 (2026-07-11)


### Features

* **api:** add CompleteRequest/CompleteResponse types and BridgeClient.complete() ([94b1313](https://github.com/legion-works/grammar-forge/commit/94b13138499d4f7e433031cc511eab686cf9770e))
* **bridge:** ±1 sentence LLM context behind GF_LLM_SENTENCE_CONTEXT ([e2e3386](https://github.com/legion-works/grammar-forge/commit/e2e33869e09bf3effff2cbfd51ad3d5a4afc3682))
* **bridge:** acceptance-rate fields on /stats ([c9b54df](https://github.com/legion-works/grammar-forge/commit/c9b54dfc3d834f00db1a3190ce028c613adf8f5e))
* **bridge:** add offline GET /synonyms (Moby Thesaurus II, public domain) ([2679a6d](https://github.com/legion-works/grammar-forge/commit/2679a6d09049022f57ca615a81ee93a04ae45290))
* **bridge:** aggregate top_issues/streak/words_this_week in /stats ([28a5634](https://github.com/legion-works/grammar-forge/commit/28a5634789b302e5cf50869483b8401d1bf12e80))
* **bridge:** all replacement candidates via grpc ([2aeef8a](https://github.com/legion-works/grammar-forge/commit/2aeef8a14c17eeb36c2eaf92b23ec2de47f252c6))
* **bridge:** anthropic messages provider ([a8b4c4c](https://github.com/legion-works/grammar-forge/commit/a8b4c4cd30e8899928308942f65243673e55eac9))
* **bridge:** apply over-edit repair chain before LLM diff ([88ee716](https://github.com/legion-works/grammar-forge/commit/88ee716dd54c501d1576ec3ecd4dfcb68b6a2b1f))
* **bridge:** byte to utf-16 offset conversion ([bdc3603](https://github.com/legion-works/grammar-forge/commit/bdc36032a9231163942bffaa0d19afb1cea2a2ed))
* **bridge:** calibrated confidence on the wire behind GF_CONFIDENCE_CALIBRATION ([581dbb0](https://github.com/legion-works/grammar-forge/commit/581dbb0c11533b450ba00f2f55041cac5725010d))
* **bridge:** calibrated-confidence escalation behind GF_ESCALATION_CALIBRATED ([531efff](https://github.com/legion-works/grammar-forge/commit/531efff424e8600c2f22e7f46b85073b92798973))
* **bridge:** completion temperature + dialect-aware LLM prompts ([db34404](https://github.com/legion-works/grammar-forge/commit/db34404f71879b1b210d3359fde9728772a61d40))
* **bridge:** config and wiring for the semantic verifier ([b2f28fb](https://github.com/legion-works/grammar-forge/commit/b2f28fb5ca53fc1b79ba784f6e4eb3fe683a2293))
* **bridge:** default and wire user dictionary ([7f2a906](https://github.com/legion-works/grammar-forge/commit/7f2a90698adb3e1db759bde714a4e1af0b70d614))
* **bridge:** default over-edit rule chain ([e3675bd](https://github.com/legion-works/grammar-forge/commit/e3675bd41b1b059161041d0ba91a7e510f06138d))
* **bridge:** deterministic dialect-spelling revert as an over-edit rule ([0c1a11a](https://github.com/legion-works/grammar-forge/commit/0c1a11ace864e14b13ab1f866eaa24be62e60cc4))
* **bridge:** deterministic reject suppression in finalize (GF_REJECT_SUPPRESSION) ([26fa0a4](https://github.com/legion-works/grammar-forge/commit/26fa0a459553aa43eef71cefb3292ae012448bc1))
* **bridge:** dictionary rest endpoints ([8de3107](https://github.com/legion-works/grammar-forge/commit/8de31075ca8044caa35ca252aa1207266eeccb2d))
* **bridge:** embedded VarCon-derived British dialect lexicon ([fdb6eae](https://github.com/legion-works/grammar-forge/commit/fdb6eae4c46c0f365f067ad8173fec85b90fa35d))
* **bridge:** GF_ESCALATION_TRUSTED_CATEGORIES with eval-gated enablement protocol ([80d3ebb](https://github.com/legion-works/grammar-forge/commit/80d3ebb8b471196d6ee3f14a15136775751b5bd4))
* **bridge:** GF_OVEREDIT_FILTER config wiring (default on) ([58df729](https://github.com/legion-works/grammar-forge/commit/58df7292ac42234f98096315f218faae301aec70))
* **bridge:** iterative GECToR decoding behind GF_GECTOR_PASSES ([6f103c0](https://github.com/legion-works/grammar-forge/commit/6f103c09601758b1e4e844bdc2cd316473e79272))
* **bridge:** merge-not-replace escalation spike flag ([4ab0e09](https://github.com/legion-works/grammar-forge/commit/4ab0e09ef88b3062a9aff846e11e365e24b93268))
* **bridge:** MiniLM semantic verifier behind the ORT build tag ([ba7ae7e](https://github.com/legion-works/grammar-forge/commit/ba7ae7ea628f21710942666a6a465b0bdf90e002))
* **bridge:** mount lt-compat routes on rest server ([54243a4](https://github.com/legion-works/grammar-forge/commit/54243a456991e52307f16437458a11e93e91c736))
* **bridge:** N-best LLM sampling with majority-vote merge behind GF_LLM_NBEST ([e045d25](https://github.com/legion-works/grammar-forge/commit/e045d25e11c6befa2f92cc62b37091db997458ac))
* **bridge:** named over-edit rules with firing counters ([c90997b](https://github.com/legion-works/grammar-forge/commit/c90997b4bde18d5b55a9855835583a4e1128aa66))
* **bridge:** native languagetool-compatible v2 check ([3d44a7e](https://github.com/legion-works/grammar-forge/commit/3d44a7e9edb4f965db00bcfa5a60f54a16603f35))
* **bridge:** optional fast-path-only spelling serve ([0562b0a](https://github.com/legion-works/grammar-forge/commit/0562b0aeef7f20847cd97c1739bccf88c724a5de))
* **bridge:** over-edit rule reverting nor/or proximity-agreement flips ([235315e](https://github.com/legion-works/grammar-forge/commit/235315e7cc61d4ae95734ede8995039c2c17c062))
* **bridge:** over-edit rule reverting proper-noun comma restructures ([2216001](https://github.com/legion-works/grammar-forge/commit/22160010afcce245ab91a3a537570ca2c7b922b7))
* **bridge:** per-edit signal logging ([39756d6](https://github.com/legion-works/grammar-forge/commit/39756d6d971d5cb0c21e149d8892ae9cca197ad3))
* **bridge:** per-model-category signal rate aggregation ([dba065f](https://github.com/legion-works/grammar-forge/commit/dba065f1614ba5e1ee9c8bd71cfcf3dfed6bdde3))
* **bridge:** protect dictionary words in llm prompt ([422c194](https://github.com/legion-works/grammar-forge/commit/422c194ccb7c291dc4c613c69d8a3d5a0d5c20ec))
* **bridge:** rephrase backend override and variants ([b22858e](https://github.com/legion-works/grammar-forge/commit/b22858e5371be2f3151754548c707b6db3417deb))
* **bridge:** rephrase override and alternatives REST ([eb75e69](https://github.com/legion-works/grammar-forge/commit/eb75e695065c007846f9a4b39019f5cc06ab0d6a))
* **bridge:** request body cap and server timeouts ([5260d97](https://github.com/legion-works/grammar-forge/commit/5260d9744467a517edc55166a2e65f23951a5a9b))
* **bridge:** retention pruning for corrections db ([75b967e](https://github.com/legion-works/grammar-forge/commit/75b967e7eac84014a2e7089b64a6cb1511c1af92))
* **bridge:** semantic verifier gate discards low-similarity LLM rewrites ([737f83f](https://github.com/legion-works/grammar-forge/commit/737f83ffec4e1513f8051c5bfb54d117e832aa16))
* **bridge:** sentence segmentation with offsets ([35b835f](https://github.com/legion-works/grammar-forge/commit/35b835ff3e8629952165face12ca13f703d21adb))
* **bridge:** sentence suggestion cache ([3fc5f68](https://github.com/legion-works/grammar-forge/commit/3fc5f68605e4cff02446289eca54e56df3723d3c))
* **bridge:** sentence-level pipeline with cache ([8efb394](https://github.com/legion-works/grammar-forge/commit/8efb3948ae8ce3f4e0fec2b39b301d2d81a98da1))
* **bridge:** signal-derived confidence calibrator ([ca68353](https://github.com/legion-works/grammar-forge/commit/ca683536ef0e9b93d195ed4c0317adcc9b0571c8))
* **bridge:** spike fast-path spelling hints in prompt ([4c222db](https://github.com/legion-works/grammar-forge/commit/4c222dbc1fbafed0d1d66e438babbfd571ec0c06))
* **bridge:** sqlite wal and busy timeout ([1585317](https://github.com/legion-works/grammar-forge/commit/15853172422184c67bfdb4f8170cf8d03773865f))
* **bridge:** sse /correct/stream endpoint ([b30222a](https://github.com/legion-works/grammar-forge/commit/b30222a0d0f9ef01a52e957ccfe54b8d6e501a18))
* **bridge:** staged correction with fast-path preview ([08adfcb](https://github.com/legion-works/grammar-forge/commit/08adfcb7905dd9881adbd80b02c31f7e0c42665c))
* **bridge:** suppress all-allowlisted multiword edits ([28821f1](https://github.com/legion-works/grammar-forge/commit/28821f18a66c412d9dc3a2391b6413ab220ef728))
* **bridge:** suppress llm re-flags of dictionary words ([742a434](https://github.com/legion-works/grammar-forge/commit/742a4345e73a31ec9c6f580d02a90be112d58c5f))
* **bridge:** T5a multi-frame incremental fast-path streaming ([b224d02](https://github.com/legion-works/grammar-forge/commit/b224d023d0afa9268ced9dba7ff4d9e30f9d7271))
* **bridge:** tag grpc requests with lt source ([3b8064a](https://github.com/legion-works/grammar-forge/commit/3b8064a83298364da2e9c8190bce06a764d8b714))
* **bridge:** trusted-category escalation routing generalizes spelling-only skip ([be65b8b](https://github.com/legion-works/grammar-forge/commit/be65b8b983239672fcc4ec2e20b8b70f12df1424))
* **bridge:** TTL-cached reject suppressor over the personalization signal ([1074b2d](https://github.com/legion-works/grammar-forge/commit/1074b2d4677364cb13b014500bff36346a4ce46b))
* **bridge:** user dictionary store ([ae4e7df](https://github.com/legion-works/grammar-forge/commit/ae4e7df13d4c67c6e2963fa78f00d08b1173bd71))
* **bridge:** wire dialect spelling guard for british deploys (GF_DIALECT_SPELLING_GUARD) ([191da7e](https://github.com/legion-works/grammar-forge/commit/191da7e08e68740168f03326b7900efeed863990))
* **bridge:** wire sentence cache and prompt caching ([3af70a0](https://github.com/legion-works/grammar-forge/commit/3af70a0b72254996711c24368f7d9493bd216544))
* **bridge:** wire tone analysis (cache, gate, GF_TONE_* backend) ([8cc7a41](https://github.com/legion-works/grammar-forge/commit/8cc7a41efdd9bd980dec11f1561b15f3613d2c22))
* **bridge:** word-granularity merge spike modes ([88eb529](https://github.com/legion-works/grammar-forge/commit/88eb529389d5f55bb2da2f3786f79e373ea29386))
* **browser:** accept hotkey applies all in field ([d27cd93](https://github.com/legion-works/grammar-forge/commit/d27cd93cc3500aa51bee23934baba38b08455cff))
* **browser:** accessibility for pill popover and chip ([112e4aa](https://github.com/legion-works/grammar-forge/commit/112e4aa3d72ff115dde69974df408838d33037bb))
* **browser:** add extension icon ([492a619](https://github.com/legion-works/grammar-forge/commit/492a619924e661b9e679803c824747926b0427f2))
* **browser:** add multiword edits to dictionary ([161795b](https://github.com/legion-works/grammar-forge/commit/161795b37caa8d9facb18edf507d6e02886faa64))
* **browser:** add rephraseHotkey setting (default Ctrl+/) ([ad5d7ac](https://github.com/legion-works/grammar-forge/commit/ad5d7ac0db24d4123bb5ceb815233e74bfdbb7d5))
* **browser:** add shared getCaretOffset + keepHighlightsBeforeEdit helpers ([a8146cc](https://github.com/legion-works/grammar-forge/commit/a8146cc4d1c897e4b6afe953a97a1066c71902e9))
* **browser:** add suppressNativeSpellcheck setting ([1fc5e4b](https://github.com/legion-works/grammar-forge/commit/1fc5e4b5aeabc047689258c940b2881afc50ba21))
* **browser:** adopt Legion Works design system + Forge Caret mark ([ab7a737](https://github.com/legion-works/grammar-forge/commit/ab7a737cb9975123d1302ec51a500803989dd185))
* **browser:** apply-moment highlight flourish ([1b31cdb](https://github.com/legion-works/grammar-forge/commit/1b31cdbfce7d6484ab4815c4bb7209b41ea14f0b))
* **browser:** beforeinput check trigger ([1d89919](https://github.com/legion-works/grammar-forge/commit/1d89919644137a0dceb7ad8e146cdb7ed438e2fd))
* **browser:** bridge-backed dictionary options ([68110a4](https://github.com/legion-works/grammar-forge/commit/68110a467969643dd1057565709b655260c1f44b))
* **browser:** clearer clean-state affordance ([bbb0d70](https://github.com/legion-works/grammar-forge/commit/bbb0d70041cb8a87945d7809ef78331fc4152442))
* **browser:** collapse hover tooltip into preview chip ([2e410a4](https://github.com/legion-works/grammar-forge/commit/2e410a46b96ff69fca159080aa47948284b92550))
* **browser:** correctstream with remembered fallback ([2c54c92](https://github.com/legion-works/grammar-forge/commit/2c54c92239acfdae0a9f319ae6a3af824af6749c))
* **browser:** debug logging setting toggle ([ff025c0](https://github.com/legion-works/grammar-forge/commit/ff025c0c7039fff00821c6044bd5d13244fbaafe))
* **browser:** default accept hotkey to Alt+Enter ([365cb6f](https://github.com/legion-works/grammar-forge/commit/365cb6f658d1d853e02f30dad2dbd56694cd2952))
* **browser:** delay grammar check after paste ([061dfc1](https://github.com/legion-works/grammar-forge/commit/061dfc1de7378212ee88d3101acca75c4775dd58))
* **browser:** dictionary api client ([6208d03](https://github.com/legion-works/grammar-forge/commit/6208d03bf7d1f5f7ce9f6bf79654c6a058298a60))
* **browser:** draggable faint bottom-right pill ([2acb42d](https://github.com/legion-works/grammar-forge/commit/2acb42da95b1922815f88bc2e072ab4edeae4204))
* **browser:** expose rephrase hotkey in settings UI ([f87187c](https://github.com/legion-works/grammar-forge/commit/f87187cc4fabe3e67571f637627d3ca985e622f1))
* **browser:** fetch-stream sse parser ([51d8f5a](https://github.com/legion-works/grammar-forge/commit/51d8f5ab31ee43b0ec862bde528c76d6aa9e1cf4))
* **browser:** include hostname in tab status ([b842510](https://github.com/legion-works/grammar-forge/commit/b842510e6fbc21661a8f1fce08a6ee7b90f27a00))
* **browser:** main-world apply agent for slate ([00f25ea](https://github.com/legion-works/grammar-forge/commit/00f25eaffb4836f3132c7ea42d1a2a7010a9139b))
* **browser:** native highlight api for contenteditable ([3948e74](https://github.com/legion-works/grammar-forge/commit/3948e7491dd10634fea0502474f66f1a1a6cd883))
* **browser:** options toggle for spellcheck suppress ([125a5a8](https://github.com/legion-works/grammar-forge/commit/125a5a89ea8a7b6a8c78023979896e075faf5a87))
* **browser:** pill breakdown bar and top-right anchor ([ec2585c](https://github.com/legion-works/grammar-forge/commit/ec2585cac14bb5c2fa946d2d117e2c96316abe1a))
* **browser:** pill panel api + optional rephrase ([df8672e](https://github.com/legion-works/grammar-forge/commit/df8672eb7b44663e55c9b9f70baceaf63f04e43d))
* **browser:** popover API top-layer for click card ([4b4d5a7](https://github.com/legion-works/grammar-forge/commit/4b4d5a7221010ed4d727192f4f86cc124d916622))
* **browser:** recheck focused field on re-enable ([0e89ea6](https://github.com/legion-works/grammar-forge/commit/0e89ea6d4eaddeca412ff9a84ad167c14d6134d3))
* **browser:** rephrase api client ([ed512f5](https://github.com/legion-works/grammar-forge/commit/ed512f56330999853816ecc8a5d4ddb72e2ce67a))
* **browser:** rephrase card pending and error states ([7cd50f0](https://github.com/legion-works/grammar-forge/commit/7cd50f0df1165b78a815ade9d366102e4ff49dd3))
* **browser:** rephrase selection button and card ([70f381a](https://github.com/legion-works/grammar-forge/commit/70f381a8df1a1dbdb1892aa3db190893ac86aba7))
* **browser:** rephrase settings section ([cd97882](https://github.com/legion-works/grammar-forge/commit/cd97882b33985a2106f4d64e79a18df955f4cca5))
* **browser:** route slate editors through safe apply ([0e2579e](https://github.com/legion-works/grammar-forge/commit/0e2579e835334f227e78cbb1cc7f5329af7d52a3))
* **browser:** slate-safe rich editor apply module ([2eef83b](https://github.com/legion-works/grammar-forge/commit/2eef83bda68ce2f96126cccda3c034b42c417702))
* **browser:** soft highlight replaces underline ([9b6baf7](https://github.com/legion-works/grammar-forge/commit/9b6baf7cdb91f3ec57d3b48d848257fc17e9bf37))
* **browser:** staged preview rendering via sse ([c8e9e9c](https://github.com/legion-works/grammar-forge/commit/c8e9e9c92566710b9b76ff0f13303a1deea56609))
* **browser:** suppress native spellcheck on fields ([ec14d89](https://github.com/legion-works/grammar-forge/commit/ec14d894dc74945f520e908830420029e6f2c5a6))
* **browser:** sync pipeline builder with preview flag ([ec38015](https://github.com/legion-works/grammar-forge/commit/ec3801596d47bf4d9ca57722ff88b49339216b58))
* **browser:** tabbed popup with status and settings ([87e992e](https://github.com/legion-works/grammar-forge/commit/87e992ebfe2be0f3617dd448fe15eb1355c00299))
* **browser:** tune highlight intensity ladder ([1b2cf1b](https://github.com/legion-works/grammar-forge/commit/1b2cf1bfc4120a4dff2e20a363d3e8324e71292f))
* **browser:** tune hover chip timing ([71b7a89](https://github.com/legion-works/grammar-forge/commit/71b7a897f3a791926032a770341306491cd539bf))
* **browser:** undo bookkeeping module ([fc8643a](https://github.com/legion-works/grammar-forge/commit/fc8643a7568564a3fa066b112b25838b2662a915))
* **browser:** undoable ignore with toast ([d696c46](https://github.com/legion-works/grammar-forge/commit/d696c46d3fc254d737e62633f8754f70827a7988))
* **browser:** unified pill panel with action row ([3bf8bde](https://github.com/legion-works/grammar-forge/commit/3bf8bdef93a927f7eb776b549af29a4fc349bef0))
* **browser:** widen category palette and scrim polish ([13373dc](https://github.com/legion-works/grammar-forge/commit/13373dc15798600cde1c7785f295dff109660ab5))
* **browser:** wire add-to-dictionary popover action ([931b890](https://github.com/legion-works/grammar-forge/commit/931b890a93cc21c589c3d061c0d5547d8c49ba2b))
* **browser:** wire Bug 1 scoped-clear-on-edit + 4 siblings into content orchestrator ([230f651](https://github.com/legion-works/grammar-forge/commit/230f651d48c19bc4de585c0b3ed3638655c1c097))
* **browser:** wire rephrase hotkey (default Ctrl+/) in content keydown ([4b317f5](https://github.com/legion-works/grammar-forge/commit/4b317f5ffff1b21872b238f157b8d2297bcf5d1f))
* **browser:** wire rephrase selection flow ([7b2e06d](https://github.com/legion-works/grammar-forge/commit/7b2e06d26c3f1f15574818a82b33cdea9d58989b))
* **browser:** wire undo, panel rephrase, paused pill ([f7a8cff](https://github.com/legion-works/grammar-forge/commit/f7a8cffb2a89f3ec8c1bee70738c47a899952f14))
* **ci:** publish bridge image to GHCR on release ([f35015e](https://github.com/legion-works/grammar-forge/commit/f35015ebda088e122c22885a8cda6a896db923a5))
* **compose:** build the custom PremiumOn LanguageTool image ([4747c13](https://github.com/legion-works/grammar-forge/commit/4747c1335b4e0869b790504d737476f0f71a9796))
* **compose:** idle VRAM offload via llama.cpp --sleep-idle-seconds 300 ([77d4e82](https://github.com/legion-works/grammar-forge/commit/77d4e828153bb4fb8fb5a09d2210f838b6bf9085))
* **config:** add GF_ARTICLE_FIX flag and wire article fix into service ([69afce3](https://github.com/legion-works/grammar-forge/commit/69afce3ba9009b44d59a5344f10555427ec0dcff))
* **config:** add GF_COMPLETE_ENABLED gate for /complete endpoint ([d1c82aa](https://github.com/legion-works/grammar-forge/commit/d1c82aa0e1a579c27285556a275e74b7a85d6f42))
* **config:** GF_ESCALATE_ON_FAST_EDIT (default true) wires the policy flag ([1b6d580](https://github.com/legion-works/grammar-forge/commit/1b6d580913b4f79b8cdc01bedc9d66276f445651))
* **config:** GF_PERSONALIZATION_TTL/ENABLED + wire the cache in main ([3aac3aa](https://github.com/legion-works/grammar-forge/commit/3aac3aa2b78676aeb092779e3fc23b4c19e0f369))
* **config:** GF_TONE_* tone backend + gate env vars ([4dd2183](https://github.com/legion-works/grammar-forge/commit/4dd2183589dde137536de4eb51617e8a9d86decd))
* **correction:** add deterministic a/an article fix for silent-h words ([1d1d8f6](https://github.com/legion-works/grammar-forge/commit/1d1d8f6a73a66bbd4fc99a57ae4b8b702ad510ec))
* **correction:** add EscalateOnFastEdit policy (escalate on any fast edit) ([46acce8](https://github.com/legion-works/grammar-forge/commit/46acce84baf33643d07be723410d659b39ae3c8a))
* **correction:** add Rephrase to the core (rephrase prompt + service) ([996d5a0](https://github.com/legion-works/grammar-forge/commit/996d5a07f504ed50e543efaec3f442490db41247))
* **correction:** add Service.Complete + CompleteEnabled gate ([8478bce](https://github.com/legion-works/grammar-forge/commit/8478bce2029583176a1e379d6ac081d549b19c0d))
* **correction:** add style Category + Picky request flag ([907dd66](https://github.com/legion-works/grammar-forge/commit/907dd6682f563ca89f3f7b0bc2ecf5928cfc3add))
* **correction:** correct Harper irregular-plural possessive misfires on the fast path ([043469a](https://github.com/legion-works/grammar-forge/commit/043469a65edf3b7a4c61ccb9f43958ba50a0021b))
* **correction:** drop GECToR/Harper mid-sentence capitalization of function words ([b1ea370](https://github.com/legion-works/grammar-forge/commit/b1ea3705874454d72c005486916ff4d2679113c0))
* **correction:** emit category + replacements[] on /correct ([209ac8f](https://github.com/legion-works/grammar-forge/commit/209ac8f3e6ff0758dee383cab26fd0148803cced))
* **correction:** per-text-unit tone tag LRU cache ([0e2c429](https://github.com/legion-works/grammar-forge/commit/0e2c42979f90d5ba756609c00b335f77d4846460))
* **correction:** revert LLM clause-final modal-perfect over-edits ([5bbc4f4](https://github.com/legion-works/grammar-forge/commit/5bbc4f4f0f0b7a1d5d26b888d3fa90b67548efff))
* **correction:** revert LLM contraction-expansion and singular-they over-edits ([42ae17e](https://github.com/legion-works/grammar-forge/commit/42ae17ea8ad631e4a41befc63b4f7afe8acdaff2))
* **correction:** run gated style pass on picky requests ([cb3c93a](https://github.com/legion-works/grammar-forge/commit/cb3c93ac2cd1b1ffc15ea26058c960f07ff7d128))
* **correction:** Service.AnalyzeTone (field + sentence, cached) + parser nit tests ([c62b6cc](https://github.com/legion-works/grammar-forge/commit/c62b6ccb21d533b9316c30105c762d7e11d6cf73))
* **correction:** tag LLM-diff edits with Harper's spelling/punctuation category ([51c0460](https://github.com/legion-works/grammar-forge/commit/51c0460d0e90654aab34618eaa4e9726aaf2553f))
* **correction:** tolerant tone-JSON parser ([61062ff](https://github.com/legion-works/grammar-forge/commit/61062ffa1851fd36739a3ca664f6339cf805c230))
* **correction:** tone domain types + fixed tag vocabulary ([830462f](https://github.com/legion-works/grammar-forge/commit/830462f9a223400be024c932aac52eb3e1846df1))
* **eval+bridge:** trustworthy benchmarks + concurrency/resilience ([613f54e](https://github.com/legion-works/grammar-forge/commit/613f54e5c8c8075eb5bbedafbc1b31506c664dbf))
* **eval:** 125/125 baseline with LLM over-edit repair chain ([e1a4aef](https://github.com/legion-works/grammar-forge/commit/e1a4aef7c98b1f477221d0a44cc90c13aa25c1f0))
* **eval:** add benchmark fetch script + M2 parsing lib (WS-C) ([23f15bc](https://github.com/legion-works/grammar-forge/commit/23f15bc60a4ca9c88b71294dc17fbc1500ac5b5a))
* **eval:** add CoNLL-2014 (m2scorer) + BEA-2019 (ERRANT) runners (WS-C) ([4f13520](https://github.com/legion-works/grammar-forge/commit/4f13520b4f8d3c57ecc2bf7da1a4706888e2eb65))
* **eval:** clean-text corpus builder with register tags ([fa2a760](https://github.com/legion-works/grammar-forge/commit/fa2a760fd98be3d9fd47e5e6d5e96262dbc9ceeb))
* **eval:** clean-text FP scorer with per-model attribution and --require-exact gate ([5375d18](https://github.com/legion-works/grammar-forge/commit/5375d1845bebb448022c4dc436582f04d13867e6))
* **eval:** machine-enforceable gates in run_all (--require-exact, --max-fp-rate, GF_GATE) + metric summary ([83276fe](https://github.com/legion-works/grammar-forge/commit/83276fe5f4d5f2949c61d2fc422e666a0856a3bf))
* **eval:** per-rule fired-pair-conditioned over-edit threshold study ([df3586d](https://github.com/legion-works/grammar-forge/commit/df3586dc3e318766c229263484efa74a92007d50))
* **eval:** per-suggestion confidence capture and per-edit ECE with a distance-reduction oracle ([8ce9c48](https://github.com/legion-works/grammar-forge/commit/8ce9c485a329e114ae7743272e00e16276559b5a))
* **eval:** record clean-text FP baseline and document the gate ([6eadb4d](https://github.com/legion-works/grammar-forge/commit/6eadb4d37dca1cf4ba845a48638ce3b58eed76e6))
* **eval:** semantic-verifier threshold calibration study + equivalence probe ([ab8c0d6](https://github.com/legion-works/grammar-forge/commit/ab8c0d646d00abc0db531e6b6014a9f6da73e002))
* **extension:** add api/ layer (wire types, byte offset conversion, category) ([07e48fd](https://github.com/legion-works/grammar-forge/commit/07e48fd041c1a0482d4727c5d9cd89ed164d3230))
* **extension:** add batched signal queue ([d4b0e2f](https://github.com/legion-works/grammar-forge/commit/d4b0e2f65b22cb4016cf2c1be9509a120f49e6b8))
* **extension:** add bridge REST client + exact-IPv4 local-URL guard ([1268c6a](https://github.com/legion-works/grammar-forge/commit/1268c6afeba3978d2f5125eeccfba1725e672f9f))
* **extension:** add input/ layer (detect, observe, debounce, paste-guard, apply) ([e098c71](https://github.com/legion-works/grammar-forge/commit/e098c711e452892a0e5343670589ea5444d84847))
* **extension:** add liquid-glass overlay (underline, popover, status) ([d31b399](https://github.com/legion-works/grammar-forge/commit/d31b399b35cc882653bd7998ca80c9783f02fd9f))
* **extension:** add local-only settings store + accept-hotkey logic ([9e78174](https://github.com/legion-works/grammar-forge/commit/9e78174a8608dd41279798dab153d596ed8b7162))
* **extension:** hover tooltip + click card, full-word hit target, fix pill ([97f6cb4](https://github.com/legion-works/grammar-forge/commit/97f6cb4a0aa699d2453c832850a15043ed5e5740))
* **extension:** liquid-glass edge refraction + refractive rim on overlays ([9cf103b](https://github.com/legion-works/grammar-forge/commit/9cf103bb3da3f71caa45d587c0b6d626aabadea0))
* **extension:** pill power button, collapse-to-disable, hover Apply-all panel ([1251c1c](https://github.com/legion-works/grammar-forge/commit/1251c1c924071f29b4a306ec7e062bbdad628e78))
* **extension:** red-&gt;green word-level diff preview in tooltip + popover ([f80b854](https://github.com/legion-works/grammar-forge/commit/f80b854cf5310807331f20421e9c676c1effac3e))
* **extension:** wire content orchestrator + popup/options + pipeline ([87bd706](https://github.com/legion-works/grammar-forge/commit/87bd70664aaa855ca47863f686ddd5a50270decf))
* **harper:** apply style-gating in Correct (suppresses style false positives) ([d6bb427](https://github.com/legion-works/grammar-forge/commit/d6bb427ccdab7dac94165d850729de20eda2dfec))
* **harper:** classify lints by LintKind via vendored harper-c fork ([c081f8a](https://github.com/legion-works/grammar-forge/commit/c081f8aa5a99730f6437aba5061d89500faa222b))
* **harper:** configurable dialect + per-rule enable/disable + max-input guard ([0f8a097](https://github.com/legion-works/grammar-forge/commit/0f8a097e39895bc647bb313e883c9f109c1f8f4a))
* **harper:** gate style/word-choice "Vocabulary enhancement" lints ([3ebe65a](https://github.com/legion-works/grammar-forge/commit/3ebe65a31a3360f9b54c8cadfa128c651b3dd643))
* **harper:** structured suggestions + Markdown parsing via FFI ([1097b93](https://github.com/legion-works/grammar-forge/commit/1097b93e8955a42c4dbe319f56cb4c95719eeb23))
* **harper:** user dictionary via MergedDictionary (SPEC §6) ([450c052](https://github.com/legion-works/grammar-forge/commit/450c05213fe066243bf018b96373ddda807e875c))
* **hotkeys:** extract shared rephrase-target decision (browser + vencord) ([eae3b7f](https://github.com/legion-works/grammar-forge/commit/eae3b7f6144b63e3ecdaac877f251dd2da3aabda))
* **lib:** add pluggable debug-log backends (4e-1) ([8c25719](https://github.com/legion-works/grammar-forge/commit/8c257196b6ab79601133a92b11cb9e855e25f27c))
* **lib:** add process-monotonic checkSeq initializer ([638790a](https://github.com/legion-works/grammar-forge/commit/638790a0c5618f16f6353fbc704c4030db7346d1))
* **lib:** add shared settings-core schema and resolver (4f-1) ([5d682ba](https://github.com/legion-works/grammar-forge/commit/5d682ba15a4a72a73f23e2b8ca71fc9f343fad7c))
* **llm:** send a fixed sampling seed for reproducible output ([df430be](https://github.com/legion-works/grammar-forge/commit/df430be718bc222256fbd4ec2e688a6d5f70c45d))
* **ltgrpc:** inject premium:true on emitted matches ([d4157c3](https://github.com/legion-works/grammar-forge/commit/d4157c33cb7fa112d974e159d79c779f1261f23c))
* **main:** wire GF_COMPLETE_ENABLED to service gate ([c24394b](https://github.com/legion-works/grammar-forge/commit/c24394b48f5be5a29c6833821f9b04046a72a385))
* **opencode:** add completeFn injection seam to OrchestratorDeps ([8c4bc38](https://github.com/legion-works/grammar-forge/commit/8c4bc38f2c325d43e6ebca5e96356aa9fb19b264))
* **opencode:** add completionEnabled + completionDebounceMs settings ([3657313](https://github.com/legion-works/grammar-forge/commit/36573135d17bd4637c0427a26dfc956d233a720a))
* **opencode:** add nextIssueHotkey / prevIssueHotkey settings ([1d8768a](https://github.com/legion-works/grammar-forge/commit/1d8768a92176be56c761983c7062a63182708f86))
* **opencode:** add status-line state machine (A6) ([58b2485](https://github.com/legion-works/grammar-forge/commit/58b24857d6d3727680e2fbe8debe48e4c772104d))
* **opencode:** add ungated review-jump commands (ctrl+g/ctrl+shift+g) ([bee5326](https://github.com/legion-works/grammar-forge/commit/bee532665e422f3a5ae0d0fc04ce1666a727a6df))
* **opencode:** at-word suggestion details overlay ([f86a53e](https://github.com/legion-works/grammar-forge/commit/f86a53eec5da14e3ece8475b6a46c546b736e4c9))
* **opencode:** completion accept/dismiss keymap layer (⇧Tab / esc) ([51e7ca8](https://github.com/legion-works/grammar-forge/commit/51e7ca8aaecee8a4aa565865d3a418e9539d0b91))
* **opencode:** completion status-line state (✎ completion ready) ([aa4a31c](https://github.com/legion-works/grammar-forge/commit/aa4a31c423835144e7598e592752d1786e4d46e3))
* **opencode:** completion trigger with line-looks-unfinished heuristic ([e907ece](https://github.com/legion-works/grammar-forge/commit/e907ecea4a9d3644c55b01499b4584321f37e0a3))
* **opencode:** eagerly clear completion ghost on edit (WS-C + A8) ([076ae1a](https://github.com/legion-works/grammar-forge/commit/076ae1a1ef058ca242ac474f8fbb6d83b5ed25ec))
* **opencode:** ghost completion overlay component (Path A self-render) ([055d496](https://github.com/legion-works/grammar-forge/commit/055d49687848686b193efb0d9f77e82d6f4b48f3))
* **opencode:** live grammar-check orchestrator with underlines ([19b0b65](https://github.com/legion-works/grammar-forge/commit/19b0b65e58c638be654e167de714ce47a02858ca))
* **opencode:** mask paste placeholders from bridge text ([9e28a4a](https://github.com/legion-works/grammar-forge/commit/9e28a4a5d11bf52983094f7901aec911ce408351))
* **opencode:** mouse accelerator (A7) + eager dismiss (A8) ([7f8e9ad](https://github.com/legion-works/grammar-forge/commit/7f8e9ad6df1d745cd26c4ec07f014583d29e73db))
* **opencode:** mouse accelerators + status-line category fix ([97520c5](https://github.com/legion-works/grammar-forge/commit/97520c5741cb98b2e1f2a90ef8a6fc0866197853))
* **opencode:** remap cycle defaults to ctrl+n/ctrl+p ([40599ba](https://github.com/legion-works/grammar-forge/commit/40599ba7d0ee5960b9af206af8e94501c71f2383))
* **opencode:** rephrase alternatives + regenerate + cycle ([8abfc91](https://github.com/legion-works/grammar-forge/commit/8abfc9194a0c45eddb3e2d7453c1e4009aa5a8bb))
* **opencode:** scaffold tui plugin with display-width primitives ([6a3337b](https://github.com/legion-works/grammar-forge/commit/6a3337b540b07caa7c23c509914929fde6bc2688))
* **opencode:** suggestion actions - cycle, apply-all, rephrase ([2c67285](https://github.com/legion-works/grammar-forge/commit/2c672852d126ab420c57c339afc1674a9e08b99f))
* **overlay:** add updateItem + clearItem per-item primitive to HighlightLayer ([f99b19c](https://github.com/legion-works/grammar-forge/commit/f99b19cf6cc7ed2ccde4c4f4362c74e3244dac26))
* **overlay:** add updateItem + clearItem per-item primitive to NativeHighlighter ([668d220](https://github.com/legion-works/grammar-forge/commit/668d220bb943e365146fb710297e90aa3b62265c))
* **perf:** cache verifyByteSpan by (suggestionId, textHash) (T2/P1) ([7ec9de8](https://github.com/legion-works/grammar-forge/commit/7ec9de8c596181f923ee9634c6e1ed2890c16d54))
* **personalization:** TTL few-shot cache from the signal log ([5b9e4e0](https://github.com/legion-works/grammar-forge/commit/5b9e4e0e16a632897e72f01afdf9c08f68d40850))
* **pipeline:** drop suggestions whose span abuts or crosses a newline (C1 belt) ([6646f06](https://github.com/legion-works/grammar-forge/commit/6646f069cd436cd0a449b6436e9d61539553963b))
* **premium:** add PremiumOn shim + custom LanguageTool image ([1da7556](https://github.com/legion-works/grammar-forge/commit/1da75567f01eb038bbf2e9679dd4a9286858defe))
* **prompt:** add BuildComplete + completeSystemPrompt for /complete endpoint ([b144370](https://github.com/legion-works/grammar-forge/commit/b1443704e6749f6d57c26b83f33c0e40ccfe6bd0))
* **prompt:** add BuildStyle picky-mode prompt ([4cc7e4e](https://github.com/legion-works/grammar-forge/commit/4cc7e4eefe9c15979e99bd7f43f8820585799904))
* **prompt:** BuildTone (chat tone prompt; GRMR-native skip) ([633ed3d](https://github.com/legion-works/grammar-forge/commit/633ed3dcd01712f6c643bf18a4af7786e71f7f65))
* **prompt:** inject accept/reject few-shots into the chat system prompt ([11a5ee6](https://github.com/legion-works/grammar-forge/commit/11a5ee6394e3b593e95d2b49b499e3f7b88690d0))
* **redesign:** [#5](https://github.com/legion-works/grammar-forge/issues/5) build stamp — [gf] build &lt;sha&gt; &lt;iso-time&gt; at content-script load ([b7d4406](https://github.com/legion-works/grammar-forge/commit/b7d4406102df2df5dbf1dd95e442db46856c43c4))
* **redesign:** browser extension icon = GrammarForge pencil logo ([0674e18](https://github.com/legion-works/grammar-forge/commit/0674e1877c5e8c44a343e7ce8e50723b79b5c0fc))
* **redesign:** field scan-line streaming visual (both clients) ([cad22be](https://github.com/legion-works/grammar-forge/commit/cad22bee70b0daf95321a3830e634306245a5459))
* **redesign:** port shared design system to OVERLAY_CSS ([91a9bcf](https://github.com/legion-works/grammar-forge/commit/91a9bcf7e25e7d733e77b8234cbead9a61642239))
* **redesign:** vencord review panel rephrase button ([b86f437](https://github.com/legion-works/grammar-forge/commit/b86f437f774c62975cd0d099effb7f8e1882dcc5))
* **redesign:** w0 shared types + card helpers ([c918ab6](https://github.com/legion-works/grammar-forge/commit/c918ab6e62d721029d5a1479dbd5fac0082f209b))
* **redesign:** w1-1 underline tint-on-hover to .gf-u ([8195923](https://github.com/legion-works/grammar-forge/commit/8195923bfe49cab847b3301cd2afc130b4bc0683))
* **redesign:** w1-2 hover pill re-skin to .gf-tip ([7295c6a](https://github.com/legion-works/grammar-forge/commit/7295c6adff4ceea53a715a7cc84c01db6c1b15f6))
* **redesign:** w1-3 correction card to .gf-card ([08edd51](https://github.com/legion-works/grammar-forge/commit/08edd5118c7d9d0dcbd793bf42f361d6716495dc))
* **redesign:** w1-4 rephrase card scope/tone/skeleton/regenerate ([6266ed8](https://github.com/legion-works/grammar-forge/commit/6266ed8c8ceeacc3c89fd2173e33bef123a50d6b))
* **redesign:** w1-5 undo toast re-skin ([b041733](https://github.com/legion-works/grammar-forge/commit/b04173385652c80be0599b372d99f5e813144eb6))
* **redesign:** w2-1 score orb + streaming fast/slow viz ([47e1f1c](https://github.com/legion-works/grammar-forge/commit/47e1f1c440d20d9474dc2b0ebdac916ae4cb8b55))
* **redesign:** w2-2 review panel ([10a9f12](https://github.com/legion-works/grammar-forge/commit/10a9f12032a3a5f6433c7b28aa3a530b477692bd))
* **redesign:** w2-3 goals popover ([c56503a](https://github.com/legion-works/grammar-forge/commit/c56503add97994ae15320ca0faa4a5aa0c91cf98))
* **redesign:** w2-4 stats tab + dictionary manager ([74f677c](https://github.com/legion-works/grammar-forge/commit/74f677ca8bf037d2bfefd260f1cb58ebdc8cbf73))
* **redesign:** w2-5 synonyms popover ([155802d](https://github.com/legion-works/grammar-forge/commit/155802d395593e228804aff056c0bb0dff64cab1))
* **redesign:** w2-fnd client stats/tone/synonyms methods + shared types ([8267ef0](https://github.com/legion-works/grammar-forge/commit/8267ef0e5913778c0f1b5631df6c5180ab645dea))
* **redesign:** w2-fnd view-model helpers (score/band/visible/high-conf/mute/tone) ([e44acdf](https://github.com/legion-works/grammar-forge/commit/e44acdfac378a2a2cebfa51d404d4ee4b2d9963a))
* **redesign:** w2b styles for review panel + goals popover ([956e85c](https://github.com/legion-works/grammar-forge/commit/956e85cb898084e7eb7191cb1cd49a3431140ba7))
* **redesign:** w3-1+3b browser wire orb/panel/streaming/synonyms + paused empty-state ([8fd2034](https://github.com/legion-works/grammar-forge/commit/8fd20349efa5d94466bd4f6e8f4ff96e91516840))
* **redesign:** w3-2 settings goals + w3-4 theme detect ([a52f786](https://github.com/legion-works/grammar-forge/commit/a52f786d479ee74d72ebd4d90462e31b0dd26ba8))
* **redesign:** w3-2 settings goals + w3-4 theme detect ([0cc885f](https://github.com/legion-works/grammar-forge/commit/0cc885ff3388683e8d31460a8c6e3ac626c8a518))
* **redesign:** w3-3 vencord wire panel/goals/stats/synonyms + w3-3b chatbar power glyph + w3-4 dark theme ([7fb9629](https://github.com/legion-works/grammar-forge/commit/7fb962989b39660b17f02e070110014ab3b85c6f))
* **redesign:** wire disabled=paused panel state (both clients) ([dd2882e](https://github.com/legion-works/grammar-forge/commit/dd2882e1fc6b33a5ab04aa77a51f1c2a8c5153b5))
* **rest:** add POST /rephrase endpoint ([b618240](https://github.com/legion-works/grammar-forge/commit/b6182402b291cf0a5db4d1af32d1890848295cb6))
* **rest:** advertise premium:true on /health for bridge-native clients ([3276e9f](https://github.com/legion-works/grammar-forge/commit/3276e9f78a98b17c1df3a391390b260cf765738b))
* **rest:** POST /tone endpoint ([f0a0233](https://github.com/legion-works/grammar-forge/commit/f0a02332af56e1766f72dc4d2935c5d39fa33c32))
* **restserver:** add CORS so browser clients can call the bridge ([29366ff](https://github.com/legion-works/grammar-forge/commit/29366fff4391ee58adefa1c88d3c662da8b713c6))
* **restserver:** add POST /complete handler with CompleteEnabled gate ([e856d40](https://github.com/legion-works/grammar-forge/commit/e856d401746005e3ebd88e89acd9ff2d87fa9be8))
* **rest:** thread picky flag through /correct ([d7d1284](https://github.com/legion-works/grammar-forge/commit/d7d128463da565b6b8a332f853762d7728d3c282))
* **scripts:** add fetch-models.sh to provision GGUF + native libs + GECToR files ([45ccd9d](https://github.com/legion-works/grammar-forge/commit/45ccd9dd5dc02b247a60a13d0351c9b2726dad74))
* sensitive-field exclusion + split rephrase/synonyms control ([7769023](https://github.com/legion-works/grammar-forge/commit/77690239dba6dad626df0f006d4622dba3710c8a))
* **store:** add PersonalizationExamples aggregation query ([c52d091](https://github.com/legion-works/grammar-forge/commit/c52d09163391aa403f898c3b4b89c86bef9c9cbf))
* **store:** tone_signals Phase-3 log + AnalyzeTone best-effort logging ([ec76249](https://github.com/legion-works/grammar-forge/commit/ec76249bae7fccb4e1bf06645ea728cd09b8e5ea))
* **vencord:** add rephraseHotkey setting (default ctrl+/) ([7258fc3](https://github.com/legion-works/grammar-forge/commit/7258fc32a9f4f62ea4d0bfc6cf4c33e98b585d15))
* **vencord:** chat-bar button with pill and panel ([6d73cd8](https://github.com/legion-works/grammar-forge/commit/6d73cd818ca4da3dfd0453a3c4ed39f23abf7eea))
* **vencord:** click and focus-flow debug tracing ([9fce5be](https://github.com/legion-works/grammar-forge/commit/9fce5be67ace28f93a9f73984c8b903520041890))
* **vencord:** composer check orchestrator ([6550318](https://github.com/legion-works/grammar-forge/commit/655031802b880f2c9205c774a287c991c85b6592))
* **vencord:** debug logging setting + hotkey guard ([54cb85a](https://github.com/legion-works/grammar-forge/commit/54cb85a0b7741f402a106476943f139f4b4e2955))
* **vencord:** default accept hotkey ctrl+period ([789b1ae](https://github.com/legion-works/grammar-forge/commit/789b1aeae2989f65483e85d1036b3b45b1a67dd3))
* **vencord:** discord composer detection gate ([a9d1afc](https://github.com/legion-works/grammar-forge/commit/a9d1afc82f61059838d4d501c6ac2877431d7539))
* **vencord:** expose rephrase hotkey in settings UI ([111ca11](https://github.com/legion-works/grammar-forge/commit/111ca11b3f33a8deda645659cc8ec2cfa76cd74d))
* **vencord:** full apply/selection instrumentation ([67e3768](https://github.com/legion-works/grammar-forge/commit/67e3768bd3acae7c13fabab980067ec64b1b0c18))
* **vencord:** hover preview tooltip on flagged words (click still opens panel) ([41af6bb](https://github.com/legion-works/grammar-forge/commit/41af6bbfcce7c233a54656a459f09d9acf347f4d))
* **vencord:** Legion re-skin polish + dead code removal ([2d1a0b0](https://github.com/legion-works/grammar-forge/commit/2d1a0b085a410faedb40dacfd069afcaaa25cfa7))
* **vencord:** panel, undo, dictionary, rephrase ([953a4d0](https://github.com/legion-works/grammar-forge/commit/953a4d073be1246f69c03fcd8ac029ae1e39ed06))
* **vencord:** plugin entry with settings ([eb96d50](https://github.com/legion-works/grammar-forge/commit/eb96d50209787d57176d0cc9ff3ecfbe87346881))
* **vencord:** scaffold toolchain and bundler ([5e76c4c](https://github.com/legion-works/grammar-forge/commit/5e76c4c95ca7d00c364ee7b4b18d1492756d4028))
* **vencord:** validated plugin config with defaults ([cbd2242](https://github.com/legion-works/grammar-forge/commit/cbd2242608479d2e5399b9ae562ceb70e8317857))
* **vencord:** wire Bug 1 scoped-clear-on-edit + 4 siblings into orchestrator ([ed6f54f](https://github.com/legion-works/grammar-forge/commit/ed6f54fff0e6eec5645debce9e50adce7fcc9860))
* **vencord:** wire rephrase hotkey (default ctrl+/) in capture keydown ([8cd4090](https://github.com/legion-works/grammar-forge/commit/8cd409045acf72b891e2bae0e3859dd7e596e010))


### Bug Fixes

* **bridge:** bypass sentence split for code-like text ([f636820](https://github.com/legion-works/grammar-forge/commit/f6368206f0dd3c11875241c27a56efec93042232))
* **bridge:** close verifier session on shutdown + warn on stub no-op ([7d5d45d](https://github.com/legion-works/grammar-forge/commit/7d5d45d5234164bc6de161e63c5d4f86454dd088))
* **bridge:** coalesce same-word llm diff edits ([2d3128a](https://github.com/legion-works/grammar-forge/commit/2d3128acf53eed05dbbbca37880315127fd47bff))
* **bridge:** expand allowlist check to word bounds ([133ed0c](https://github.com/legion-works/grammar-forge/commit/133ed0c25bfdc970cce783db966e06138faa7910))
* **bridge:** give anthropic max_tokens thinking headroom ([eee7c4c](https://github.com/legion-works/grammar-forge/commit/eee7c4cf21041eece5153457eff6cfbfecba75e0))
* **bridge:** guard against truncated llm output ([1c50058](https://github.com/legion-works/grammar-forge/commit/1c5005865e41d574f057efe7c6118564c5e5309b))
* **bridge:** inject vocabulary block only on dictionary match ([d2a3928](https://github.com/legion-works/grammar-forge/commit/d2a39285de89424a018f6e96b8a5ddac9c8abbd5))
* **bridge:** reconstruct word-level personalization pairs ([9183ef5](https://github.com/legion-works/grammar-forge/commit/9183ef59bbbe3a963e8e84e9b3856922acdce9b6))
* **bridge:** revert LLM mid-word case-flip over-edits ([82a31c8](https://github.com/legion-works/grammar-forge/commit/82a31c89448ed8d0fc84f3fa180474feb31d263d))
* **bridge:** rune-safe personalization truncation ([3372a34](https://github.com/legion-works/grammar-forge/commit/3372a347c679752f3d58053bf1fa68a701804737))
* **bridge:** sort dialect splices before apply + lexicon cleanup pass ([03985a2](https://github.com/legion-works/grammar-forge/commit/03985a22984387f7b2a7e9aa45ac9c1bbc6b3c6a))
* **bridge:** tighten chat prompt against restyle + or/nor overcorrection ([d0a62d4](https://github.com/legion-works/grammar-forge/commit/d0a62d49bef2e09500336b467eb4191a07cce9fa))
* **bridge:** widen zero-length insertions in v2 check ([8d4d1c5](https://github.com/legion-works/grammar-forge/commit/8d4d1c5ebb3b7804ab2fa8265516c35c804849ad))
* **browser:** 30s rephrase timeout ([2dcd15a](https://github.com/legion-works/grammar-forge/commit/2dcd15abe23ebf24e1606368bc520a0e40da8261))
* **browser:** add whole words to dictionary ([7269bb9](https://github.com/legion-works/grammar-forge/commit/7269bb99faf067d5764148c0b7efe8fa234a67c2))
* **browser:** allowlist bridge url schemes ([be8aa79](https://github.com/legion-works/grammar-forge/commit/be8aa793e5be51339bb27ba047e51974c586b015))
* **browser:** check paste and undo/redo in rich editors ([75864fd](https://github.com/legion-works/grammar-forge/commit/75864fda7bf2a6a9fd32f1b3203ad83b0dc4d373))
* **browser:** clear chip aria-describedby on teardown ([7d34533](https://github.com/legion-works/grammar-forge/commit/7d34533d38f338dc0f5fc0e5d09378f9b419bd71))
* **browser:** detach fields nested in removed containers ([d52eb07](https://github.com/legion-works/grammar-forge/commit/d52eb07f072be2428c4a3c1d7d8bd2620ebcd64d))
* **browser:** drop jagged SVG glass-rim distortion ([545580a](https://github.com/legion-works/grammar-forge/commit/545580a830c2815d8a4b95913ffd9ef3d2d5c827))
* **browser:** harden multi-field pill and popover ([524ea52](https://github.com/legion-works/grammar-forge/commit/524ea52987465c3a4382a45676bce312d8d40c73))
* **browser:** harden shared overlay + apply/telemetry correctness ([11704a2](https://github.com/legion-works/grammar-forge/commit/11704a2b22d2685474ebf5269e6e74320b54152b))
* **browser:** highlight word range not edit span ([ca0acc6](https://github.com/legion-works/grammar-forge/commit/ca0acc66035f8f1e49ba52ffd78f51a837dde376))
* **browser:** include span in verifyByteSpan cache key ([267ab52](https://github.com/legion-works/grammar-forge/commit/267ab5262c735f8829e9725197271ad18085b261))
* **browser:** isolate measurement mirror from page DOM ([8f53e77](https://github.com/legion-works/grammar-forge/commit/8f53e77ac11c68975511e955d622a17dd6e1ce74))
* **browser:** keep overlay on SPA nav, persist pill pos ([94e5903](https://github.com/legion-works/grammar-forge/commit/94e5903ded76af06488ac8497b66312e24adae74))
* **browser:** keep pill alive across render swaps ([2f95f9e](https://github.com/legion-works/grammar-forge/commit/2f95f9e2d2b981be5d8100e05ad82b1071ad81a3))
* **browser:** keep popover anchored not centered ([526f20d](https://github.com/legion-works/grammar-forge/commit/526f20d6b327e4ad6435f85bf626f4f50a4cab68))
* **browser:** line-aware contenteditable text model ([0c1cbdf](https://github.com/legion-works/grammar-forge/commit/0c1cbdf45f1320709a053e2f726cfc3ac5516f9d))
* **browser:** match hotkey by physical key code ([8ef0753](https://github.com/legion-works/grammar-forge/commit/8ef07539f0fa49a3e2e09db85590f8fe9a32b64a))
* **browser:** mount runtime at startup (nextPauseMode returned off from initial off-state) ([abd1874](https://github.com/legion-works/grammar-forge/commit/abd1874c1f4901c2fc7777fcb615902ec4d39c34))
* **browser:** orb positions via left/top + popover card resets popover API centering ([90c7df6](https://github.com/legion-works/grammar-forge/commit/90c7df6aff269da955a3860ea6f5a51db7edfd76))
* **browser:** paused pill seeds from last-focused field ([ed76484](https://github.com/legion-works/grammar-forge/commit/ed76484eafaea3e37d915f34e0db5cfd8ca1e5bc))
* **browser:** persist highlights across edits, focus-only pill ([491eb73](https://github.com/legion-works/grammar-forge/commit/491eb73d4d702c3c0e2c1818d55ff157dd9fdb56))
* **browser:** pill keeps field focus, visible debug logs ([7e89f0f](https://github.com/legion-works/grammar-forge/commit/7e89f0f4800e8717f8db7ab35e8fcd1422893584))
* **browser:** pill power-button click, faint idle, count badge ([1e09b86](https://github.com/legion-works/grammar-forge/commit/1e09b86d7eeb206e9806cd056a6b0d2a93b71262))
* **browser:** pill tracks field, refresh native rects ([470ffd9](https://github.com/legion-works/grammar-forge/commit/470ffd9834c2a380462d4e204cc10ed36a2124f5))
* **browser:** popup contrast for tabs and surfaces ([063eeff](https://github.com/legion-works/grammar-forge/commit/063eeffdc911acde1e7807856860a07b1380eebe))
* **browser:** reconcile underlines and track scroll ([cbc1b06](https://github.com/legion-works/grammar-forge/commit/cbc1b0677bb87f4c3ef8b605d535197ac0fe9f8a))
* **browser:** revert slate apply to legacy path ([46a15ef](https://github.com/legion-works/grammar-forge/commit/46a15ef5d08b2165fa4550351088ae1a9d6b35b6))
* **browser:** stored undefined cannot clobber defaults ([80fc569](https://github.com/legion-works/grammar-forge/commit/80fc569f5f74f3dbbeb9e6114f5e809890c10350))
* **browser:** svg namespace on pill icon constants ([c0b129f](https://github.com/legion-works/grammar-forge/commit/c0b129f98ff60de001251ff26d7d0a966ce35a3b))
* **browser:** unspoofable native-highlight style marker ([2adf946](https://github.com/legion-works/grammar-forge/commit/2adf9463d2a6d7fac9661efb02b3ee567802e8b1))
* **clients:** keep highlights when focus moves into our overlay popover ([c890659](https://github.com/legion-works/grammar-forge/commit/c8906599152dafb6d4d1166a784a1390ceebbe5f))
* **config:** realign LogLevel to new Tone column position ([4518ba9](https://github.com/legion-works/grammar-forge/commit/4518ba92ca5ba80d11cb7c85fccfb3466064421c))
* **correction:** decouple per-segment dispatch from sentence cache; cover cache-off newline path ([90dec63](https://github.com/legion-works/grammar-forge/commit/90dec631e639c72ad7415f5ba695c8c973ffc469))
* **correction:** drop zero-effect LLM-diff suggestions (D2) ([457427a](https://github.com/legion-works/grammar-forge/commit/457427acfa1e5feb5d5128776e1c1f1a75b9adf6))
* **correction:** feed the LLM the original text on escalation ([d688eb0](https://github.com/legion-works/grammar-forge/commit/d688eb0fb2ef39e462b80b1f9b5d0b3f227fac9a))
* **correction:** finalize picky style suggestions once on the llm-only path ([e287dee](https://github.com/legion-works/grammar-forge/commit/e287deeeb5e18786d2f7b54dbb57cfdd2a007e21))
* **correction:** gofumpt-format fakePB method group ([64671b3](https://github.com/legion-works/grammar-forge/commit/64671b3635a4fe3fb2c2ae1d89e9fbe5c07362a1))
* **correction:** guarantee extractJSONObject termination (no infinite loop on pathological inputs) ([888174b](https://github.com/legion-works/grammar-forge/commit/888174bea90800bafa74bedd697527cdb0b93d62))
* **correction:** sort combined suggestions by span before finalize ([78c3d23](https://github.com/legion-works/grammar-forge/commit/78c3d233fb1f9f09a622692854ce63b1478dcf1f))
* **correction:** tolerate stray braces around tone JSON (balanced + json.Valid scan) ([9768de9](https://github.com/legion-works/grammar-forge/commit/9768de9a33d7df2ced99020b0c03ca6a4e349577))
* **correction:** treat '\n' as hard sentence boundary in SegmentSentences ([639f9e5](https://github.com/legion-works/grammar-forge/commit/639f9e5d7828b6499a40be019a2be35e05ddf77c))
* **eval:** correct benchmark tokenization (CoNLL PTB-tokenize, BEA caveat) ([21476dd](https://github.com/legion-works/grammar-forge/commit/21476dd85c416cadb4551e71ffbb8a6f6f429eb7))
* **eval:** gitignore exception for clean corpus + per-request error handling in clean_eval ([e4ce6f8](https://github.com/legion-works/grammar-forge/commit/e4ce6f8f68f9133fb8ad20e591e016ec553a733e))
* **eval:** record relative source path in calibration artifact ([e9af194](https://github.com/legion-works/grammar-forge/commit/e9af1944aa9de6bdbf55c2efeb6b7aab0f293a9f))
* **eval:** submit de-tokenized CoNLL source to the bridge (D3) ([7cc7692](https://github.com/legion-works/grammar-forge/commit/7cc769223b3dadf515996476119efb9958dcb982))
* **extension:** atomic Apply-all (no text corruption) + real glass edge distortion ([73e986c](https://github.com/legion-works/grammar-forge/commit/73e986c9d1a87623dd1bec8db7f5e996f4e5ebb8))
* **extension:** bake colour into wavy underline SVG (was invisible on dark pages) ([3475bfb](https://github.com/legion-works/grammar-forge/commit/3475bfb687f8b4936e0153effc2ee22f0ce288dd))
* **extension:** clear stale underlines on re-render + repair /signal ([7c02d1b](https://github.com/legion-works/grammar-forge/commit/7c02d1b395089934ba20be33a0f1594743dfb576))
* **extension:** drop stale check results so the pill can't lag (race) ([7e12f04](https://github.com/legion-works/grammar-forge/commit/7e12f0431ff2455035d49760c0d1df3d97d2b663))
* **extension:** reliable Apply-all + add a recheck button to the pill ([b79eac2](https://github.com/legion-works/grammar-forge/commit/b79eac26dcec7ea2b2144ba8d1375521141a0505))
* **ltgrpc:** always set a non-empty match description ([55d8867](https://github.com/legion-works/grammar-forge/commit/55d8867e9d1d299546b75cd76d7fa071c60a5e8b))
* **ltgrpc:** widen zero-length insertion spans for LanguageTool ([5db1f35](https://github.com/legion-works/grammar-forge/commit/5db1f3534d42a04e04244475b5196e5c24404683))
* **opencode:** address cross-family review — blocking + nits + A8 test ([457f7e8](https://github.com/legion-works/grammar-forge/commit/457f7e8edd48e4a6a4145cadddd28e0430f2e575))
* **opencode:** address cross-family review — BLOCKING 1+2, SHOULD-FIX 3, NITS 4-5 ([fee0dd7](https://github.com/legion-works/grammar-forge/commit/fee0dd7155146decbdf283db4b0a54ac98f8bcf2))
* **opencode:** completion polish, render/status fixes, bridge completion scoping + cache ([a048a30](https://github.com/legion-works/grammar-forge/commit/a048a30c0a7e449700a9ba2375f3f351fdda94fc))
* **opencode:** import Category from @/api/types not @/api/category ([823ca29](https://github.com/legion-works/grammar-forge/commit/823ca2914d6a232aa99429e1e2ebde9f93d913cc))
* **opencode:** paste-mask privacy leak, ghost/rephrase conflict, theming ([b93cc04](https://github.com/legion-works/grammar-forge/commit/b93cc0416c78057dc8e92e51b597180d1aabbcca))
* **opencode:** refine overlay interaction ([4ba9983](https://github.com/legion-works/grammar-forge/commit/4ba9983fca486b299acd5e5bc2c411f0a2ce8647))
* **opencode:** rendering regressions from the redesign pass ([637f40b](https://github.com/legion-works/grammar-forge/commit/637f40b52da29e9c0a31649c68e3c696eaa0b1c3))
* **opencode:** word-wrap rephrase card (no truncation) ([530f2b0](https://github.com/legion-works/grammar-forge/commit/530f2b0d1c6f249ce836541870336bbd1e0f2891))
* **overlay:** HighlightLayer updateItem/clearItem look up by data-item, not pool index ([cdc2bc0](https://github.com/legion-works/grammar-forge/commit/cdc2bc0bd4069fb7f896d334e33b4b1b46124100))
* **overlay:** placement + z-index audit across all floating surfaces ([41b5ddd](https://github.com/legion-works/grammar-forge/commit/41b5ddd3d63faf4f01fe10be95b0154372b66dc9))
* **personalization:** escape user text in few-shot prompt lines (prompt-injection guard) ([a38de50](https://github.com/legion-works/grammar-forge/commit/a38de50b96730901b75227ad2ae48eb70a5919ea))
* **pipeline:** C1 filter only drops suggestions whose span CONTAINS a newline ([b8a4652](https://github.com/legion-works/grammar-forge/commit/b8a465237cd38c60114648c690e7cd3f141fc50b))
* **prompt:** escape rephrase tone/style to prevent prompt injection ([03f67cd](https://github.com/legion-works/grammar-forge/commit/03f67cd68da1fc07493383d81cc86a2ae5e41535))
* **prompt:** forbid accent-stripping and correct-agreement changes ([565ab87](https://github.com/legion-works/grammar-forge/commit/565ab872027bf4f99f85befa20266a8c0e2ab3e1))
* **redesign:** [#1](https://github.com/legion-works/grammar-forge/issues/1) panel refreshes after accept-all/category/item (no stale list) ([090f256](https://github.com/legion-works/grammar-forge/commit/090f256947f67bb1086822ee67fd7af3ae2d2680))
* **redesign:** [#1](https://github.com/legion-works/grammar-forge/issues/1) rephrase card + button close on scroll ([417a3f8](https://github.com/legion-works/grammar-forge/commit/417a3f8721f333d7b13aba738d6236027cc07565))
* **redesign:** [#1](https://github.com/legion-works/grammar-forge/issues/1) spellcheck suppression on by default; [#2](https://github.com/legion-works/grammar-forge/issues/2) orb 60→44px (DC: z(46,40)) ([8a0a770](https://github.com/legion-works/grammar-forge/commit/8a0a770b67f47d612154068c2f5bf46da7bb91ba))
* **redesign:** [#1](https://github.com/legion-works/grammar-forge/issues/1) underline — replace invalid border-bottom:wavy with SVG mask wave ([20571ea](https://github.com/legion-works/grammar-forge/commit/20571ea4a60c511b5adb7b89f2ab63c421c43b3b))
* **redesign:** [#1](https://github.com/legion-works/grammar-forge/issues/1)/[#3](https://github.com/legion-works/grammar-forge/issues/3) dismiss one-shot + Goals/synonyms onClose calls destroy() ([79df9a8](https://github.com/legion-works/grammar-forge/commit/79df9a89a201eefe2a5dedbdcfb42c3b2baf1fa0))
* **redesign:** [#10](https://github.com/legion-works/grammar-forge/issues/10) rephrase card closes after accept + onClose wired ([22d8184](https://github.com/legion-works/grammar-forge/commit/22d818446d4836d5cf43c29c640aeb5740340cff))
* **redesign:** [#2](https://github.com/legion-works/grammar-forge/issues/2) hover pill centered on actual width (not TOOLTIP_WIDTH_MAX) ([75fed5d](https://github.com/legion-works/grammar-forge/commit/75fed5d9d72ba4cb031db6a2235006082b1b4f51))
* **redesign:** [#2](https://github.com/legion-works/grammar-forge/issues/2) hover pill centered on word (left = wordCenterX - pillWidth/2) ([f610b2b](https://github.com/legion-works/grammar-forge/commit/f610b2bad9172dd280d9500e03caadf29adb38b0))
* **redesign:** [#3](https://github.com/legion-works/grammar-forge/issues/3) hover pill hover-bridge (400ms grace + pill mouseenter/leave) ([327d670](https://github.com/legion-works/grammar-forge/commit/327d670b5d765bdab242110e67c65a9730ebc3e6))
* **redesign:** [#3](https://github.com/legion-works/grammar-forge/issues/3) tab switch in-place (no rebuild flash) + [#4](https://github.com/legion-works/grammar-forge/issues/4) card closes on scroll ([e14f10d](https://github.com/legion-works/grammar-forge/commit/e14f10db3e35281681a96c7875f14f769a444190))
* **redesign:** [#4](https://github.com/legion-works/grammar-forge/issues/4) tab swap atomic (off-DOM fragment + replaceChildren, no flash) ([cd59ae9](https://github.com/legion-works/grammar-forge/commit/cd59ae93899476c58883b9d4a4491179de63238c))
* **redesign:** gf-card compact sizing + orb clickable (pointer-events) vs pre-redesign ([655e9aa](https://github.com/legion-works/grammar-forge/commit/655e9aae6bb20672f968b40184f0f98427dffd9e))
* **redesign:** Goals/synonyms light-dismiss + Goals closes with panel ([f1e682b](https://github.com/legion-works/grammar-forge/commit/f1e682b6b9afb6128d3d68caf50ecffbf583e9ed))
* **redesign:** Goals+synonyms light-dismiss — mousedown→pointerdown ([0eda976](https://github.com/legion-works/grammar-forge/commit/0eda976e68931ac392b77df39e5c6986dcd3f0db))
* **redesign:** highlight tint hover/active-only (remove focused→is-on) ([09000da](https://github.com/legion-works/grammar-forge/commit/09000da8f3903172214d333e6bfe82de012abf88))
* **redesign:** hover pill defaults above word with caret flip ([b95eeef](https://github.com/legion-works/grammar-forge/commit/b95eeef59d175487b3674e864724a527074fcd16))
* **redesign:** hover pill position + quick-accept button (DC: gf-pillok) ([1e795dc](https://github.com/legion-works/grammar-forge/commit/1e795dc8fe368492ee4000a522282ca3c3b5565e))
* **redesign:** panel light-dismiss + Stats→Review tab rebuild ([68a8236](https://github.com/legion-works/grammar-forge/commit/68a82360f8de08bd9c6419bbc1d5434eb136714f))
* **redesign:** panel-aside glass opacity + misleading gf-card comment ([da341ef](https://github.com/legion-works/grammar-forge/commit/da341ef74170ca40a24eb9665be405ddd224a1fc))
* **redesign:** rephrase card styling (DC parity) + outside-click dismiss ([ded87d5](https://github.com/legion-works/grammar-forge/commit/ded87d58eb0590a5d11dd203157d8d1dca2507d3))
* **redesign:** synonyms closes on selectionchange/input (stale anchor) ([fdff939](https://github.com/legion-works/grammar-forge/commit/fdff939ceca983bfc601556e82317e93a00fb152))
* **redesign:** synonyms word-resolution for textarea (use selectionStart) ([263e8cd](https://github.com/legion-works/grammar-forge/commit/263e8cd82c67718a230ce74509a2702e08dfa30f))
* **redesign:** SYSTEMIC-1 — scroll/resize closes transient surfaces + panel out-of-viewport ([6de0121](https://github.com/legion-works/grammar-forge/commit/6de0121175afb972394cb25ca9ac090c1cfa4dae))
* **redesign:** SYSTEMIC-2 — unified window-capture dismiss (Goals/synonyms/panel/popover) ([3288eac](https://github.com/legion-works/grammar-forge/commit/3288eacb0d0d510fcd7f4061f443f8e3725e60d5))
* **redesign:** underline-at-rest regression + tooltip z-index + goals/syn opacity ([4dd2c1b](https://github.com/legion-works/grammar-forge/commit/4dd2c1b818a37aec753a9e8b0f1e1733464da768))
* **redesign:** vencord blur must not clear items when focus moves to GF orb/panel ([8fa2224](https://github.com/legion-works/grammar-forge/commit/8fa2224d62e7b7f1bc725f46170e3ff7b42818b7))
* **redesign:** vencord rerunFor reset phase on stream error ([4f7d37f](https://github.com/legion-works/grammar-forge/commit/4f7d37fe0b9d41d0a51c88adcd52b049cd70bb8d))
* **redesign:** vencord review panel builds from live items on open ([4dcf23c](https://github.com/legion-works/grammar-forge/commit/4dcf23c99c34a01fdcc7b44c81543a4b9f5c7dbe))
* **redesign:** vencord review panel refreshes on check results + accept ([99b9752](https://github.com/legion-works/grammar-forge/commit/99b975236d3f319822aa1d00b7202a2018fb2cb3))
* **redesign:** vencord scan-line removal on detach + blur (leak fix) ([fb68c83](https://github.com/legion-works/grammar-forge/commit/fb68c83ef0e432f43c03264ca087dbff15522d8e))
* **redesign:** vencord tab sync + orb removed; panel Stats-guard on refresh ([57c91f2](https://github.com/legion-works/grammar-forge/commit/57c91f2a8453045c7fe7a422582b49602e788835))
* **redesign:** w1b review — vencord stub status field + toast timer test ([56ef8bb](https://github.com/legion-works/grammar-forge/commit/56ef8bbee62edea28ffe8234a50a43a424182f90))
* **redesign:** w2-fnd align score/band/ring/insights to reference DC ([8d4bb0a](https://github.com/legion-works/grammar-forge/commit/8d4bb0adc1ae362c6fd6f0bce42ca8c43dee24bf))
* **redesign:** w2c review nits - getBodyContainer null-on-destroy + synonyms ownerDocument ([12a85ce](https://github.com/legion-works/grammar-forge/commit/12a85ceedfc6480617fa39e5d82d54fdd4917546))
* **redesign:** w3a review - onAcceptItem re-measure live + drop dead anchor ternary + unused param ([0abb809](https://github.com/legion-works/grammar-forge/commit/0abb80935948534ebdfd88ff205f1a1fe674472d))
* **rest:** reject trailing data after JSON body in all POST handlers ([bd28c0f](https://github.com/legion-works/grammar-forge/commit/bd28c0f3a26cea894b450eb83acb17ae9c8e6452))
* **scripts:** atomic GGUF download in fetch-models.sh ([622c8db](https://github.com/legion-works/grammar-forge/commit/622c8dbfa3c6ca5fc59ff011610678c18e50577e))
* **store:** order rejected examples by recency, not count ([0500fdc](https://github.com/legion-works/grammar-forge/commit/0500fdc2b43d975c1914af8fc5f6beee24f8f166))
* **vencord:** apply via synthetic replacement events ([0a25a61](https://github.com/legion-works/grammar-forge/commit/0a25a615aae218462ae9bc941031ec237b3497ca))
* **vencord:** clear field state when Enter send empties the composer ([11358b3](https://github.com/legion-works/grammar-forge/commit/11358b33406aeca8782d1ef7c3271f76a747b19b))
* **vencord:** correct oxfmt invocation in fmt script ([e495e08](https://github.com/legion-works/grammar-forge/commit/e495e082e3856c8ec9f259074668e34cfd000919))
* **vencord:** drive checks from beforeinput events ([5db1c9f](https://github.com/legion-works/grammar-forge/commit/5db1c9fd3dccf7b334995375c15b3c24534ae147))
* **vencord:** goals persistence, teardown leaks, hotkey collision ([23fe399](https://github.com/legion-works/grammar-forge/commit/23fe399f7f07b40b15b5776ca5ac8c122cd85d25))
* **vencord:** inline selection offsets in traces ([d504cb5](https://github.com/legion-works/grammar-forge/commit/d504cb50333f9e6bdd22839c4ca79b68fefd925b))
* **vencord:** keep synonyms popover clear of composer and selection toolbar ([b4f16ed](https://github.com/legion-works/grammar-forge/commit/b4f16edd3e46576c0d1572c837fadf13cc051b5f))
* **vencord:** paste fallback cancels pending check ([9f2b602](https://github.com/legion-works/grammar-forge/commit/9f2b60240090664b51a5316b7e1bf2ea3c5ba8f0))
* **vencord:** pill above button, solid, first in bar ([c6128ac](https://github.com/legion-works/grammar-forge/commit/c6128ac437c6254643928ea3382e21c35ae0b739))
* **vencord:** pill update survives rect-measure fail ([dd81928](https://github.com/legion-works/grammar-forge/commit/dd81928ad1b9087be0a0f117541d01198dc9fc57))
* **vencord:** slate-aware apply prevents caret desync ([ac72c33](https://github.com/legion-works/grammar-forge/commit/ac72c333e2e8ed6729d80c8d7dc72922ed4cd9af))
* **vencord:** use pnpm with local workspace config ([9d21e2f](https://github.com/legion-works/grammar-forge/commit/9d21e2fb9b5c9263af7b371b6051bdff9420a89a))
* **vencord:** widen insertions for slate target ranges ([7c2ad8e](https://github.com/legion-works/grammar-forge/commit/7c2ad8e166cc193d9d922a975c5ece1abefb4a2f))


### Performance Improvements

* **browser:** cache textarea mirror style ([43aa309](https://github.com/legion-works/grammar-forge/commit/43aa309d59603b078eec3306bc7f42c21c64ed63))
* **browser:** hit-test index and hover-only restyle ([40445d6](https://github.com/legion-works/grammar-forge/commit/40445d6712b3e1b476f76a67a2aa81d8ca8e71f3))
* **browser:** native hover skips category rebuild ([3e886a2](https://github.com/legion-works/grammar-forge/commit/3e886a28728070ada34078f81f0bb8c219da798e))
* **browser:** one shared scroll resize loop ([e8746de](https://github.com/legion-works/grammar-forge/commit/e8746de1b18f71ed5fc0ce821f6d0324d71f49cc))
* **browser:** reconcile and transform the pill ([5858a18](https://github.com/legion-works/grammar-forge/commit/5858a1814059a06aac459c577fc3f32607042893))
* **browser:** single-walk contenteditable rect batch ([798d0f3](https://github.com/legion-works/grammar-forge/commit/798d0f3bcfd7c10800f89da52227808a539556da))
* **client:** null-caret short-circuit in applyScopedClearToField (Finding 5) ([44e42a0](https://github.com/legion-works/grammar-forge/commit/44e42a09d9767d9a0bbac1d225dd33bee28a8764))
* **extension:** fix SPA listener leak, debounce text read, batch span rects ([9a92532](https://github.com/legion-works/grammar-forge/commit/9a92532cf691e6cadba3addcd4322b2c2040c9e0))
* **opencode:** cache display spans to avoid per-cursor rescan ([b2ce8df](https://github.com/legion-works/grammar-forge/commit/b2ce8df9ad34e826656e33a9c79b3994eebc9cc0))
* **verify-cache:** bound at 4096 entries (FIFO eviction) ([5cf359f](https://github.com/legion-works/grammar-forge/commit/5cf359f844b438e04d7cea058945b0b9e2398a85))

## [Unreleased]

### Added

- GHCR container image: `ghcr.io/legion-works/grammar-forge-bridge` published on every release.
- Bridge fast path: Harper (spelling/mechanics, ~10 ms) + GECToR-2024 (structural grammar, ONNX INT8, ~25 ms CPU) running in-process, with a per-sentence LRU cache and concurrent corrector execution.
- Bridge slow path: LLM escalation for low-confidence sentences, speaking the OpenAI-compatible API with configurable backend (llama.cpp default; vLLM, Ollama, LM Studio, remote supported). GRMR-native and chat-instruct prompt formats supported.
- LanguageTool compatibility: native `POST /v2/check` + `GET /v2/languages`, including UTF-16 code-unit offset conversion and `software.premium` surface.
- REST endpoints: `/correct`, `/rephrase`, `/tone`, `/complete`, `/synonyms`, `/signal`, `/health`, `/stats`.
- gRPC `RemoteRule` server for optional real-LT compose profile federation.
- Browser extension (WXT MV3, Chrome + Firefox): in-page overlay, popover, rephrase card, synonyms, stats, per-category highlights.
- Vencord plugin: Discord composer underlines, popover with apply + dictionary, Ctrl+. hotkey, rephrase, chat-bar button with hover pill.
- OpenCode TUI plugin: floating review card, inline completion ghost, per-suggestion category palette.
- Eval harness: 125-case cold golden set (`run_eval.py --require-exact`), CoNLL-14, BEA-19, JFLEG benchmarks via ERRANT scoring, clean-text false-positive gate against a 155-sentence corpus, MiniLM semantic-verifier calibration with Python↔Go equivalence probe.
- Personalisation: per-user reject suppression from the signal log, loaded via TTL-cached stale-while-revalidate snapshot.
- Dialect guard: VarCon-derived British/Canadian/Australian lexicon stops the LLM from "fixing" spelling of `colour`, `centre`, etc.
- Confidence calibration: per-bin ECE scoring on `/correct` confidence values with machine-enforceable eval gates.
- LLM retry with jittered backoff + consecutive-failure circuit breaker (per-backend, with metrics surface).
- Offline thesaurus (Moby Thesaurus II) backing `GET /synonyms`.
- User dictionary with hot-reload watcher, wired into Harper's merged-dict and LLM re-flag suppression.
- SQLite signal log (pure-Go `modernc.org/sqlite`) for correction events, edit-level tracking, and stats.
