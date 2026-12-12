# Changelog

## [0.2.1](https://github.com/muratcanozdemir/grease/compare/v0.2.0...v0.2.1) (2026-12-12)


### Bug Fixes

* build with Go 1.26.12 for standard library security fixes ([d7fb4f9](https://github.com/muratcanozdemir/grease/commit/d7fb4f999099c09d81dcb60337d649673b6889b3))
* build with Go 1.26.12 for standard library security fixes ([44d653e](https://github.com/muratcanozdemir/grease/commit/44d653e256946c5f7c6f9427110cd04c696b174a))

## [0.2.0](https://github.com/muratcanozdemir/grease/compare/v0.1.0...v0.2.0) (2026-12-04)


### Features

* accept PDF resumes by extracting their text with pdftotext ([43a02f4](https://github.com/muratcanozdemir/grease/commit/43a02f45df94311b6ca691acae21c1bd0ab38d26))
* accept your own contacts from a CSV file ([4fb23b5](https://github.com/muratcanozdemir/grease/commit/4fb23b5ab5908c4429d0b804d6b69122a81c2c16))
* add -limit paging and an optional department search ([be97efc](https://github.com/muratcanozdemir/grease/commit/be97efc23dd60e8f05acaf35920f9b8fc3199ca6))
* check the sender address and model server before doing any work ([d24e6bd](https://github.com/muratcanozdemir/grease/commit/d24e6bdc0dfbf9f2d8e4ea59b6d504c34e03aa4c))
* register in Murat's software catalog, fix module path ([669eb7b](https://github.com/muratcanozdemir/grease/commit/669eb7bb39687f3cd91d355438d5c5762e7579f6))
* save Hunter lookups and reuse them for a week ([802523e](https://github.com/muratcanozdemir/grease/commit/802523e64d4ac64645df0a02664e6e82a010247d))


### Bug Fixes

* ground drafts on real resume text and never overwrite drafts ([ce06dae](https://github.com/muratcanozdemir/grease/commit/ce06dae1b3ef55ff348aefe1a530b149c30342e7))
* Hunter key leak and untrusted contact data ([6311d4a](https://github.com/muratcanozdemir/grease/commit/6311d4a757573eb745ff299744d21f17e47dd7fc))
* keep going after a bad selection or a failed draft ([af30408](https://github.com/muratcanozdemir/grease/commit/af30408463e6d30e32d90e4154705bfd7d95273e))
* keep the Hunter key out of URLs and harden untrusted contact data ([82df793](https://github.com/muratcanozdemir/grease/commit/82df793ace8663004fe82334892cb02c43542ce9))
* make llama.cpp accept the extraction grammar ([cf06642](https://github.com/muratcanozdemir/grease/commit/cf06642d254f7d93169f4fdb26d92a42e4c0ab6e))
* require Go 1.26.11 for standard library security fixes ([51fd2f3](https://github.com/muratcanozdemir/grease/commit/51fd2f37bc2c7f05d5a4dee19d870d876fa9a57d))
* send a real User-Agent when fetching postings ([c50d196](https://github.com/muratcanozdemir/grease/commit/c50d1963797c53c9e2ed7fa13adfac520cd6e049))
