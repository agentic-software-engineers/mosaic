# Changelog

## 0.1.0 (2026-12-26)


### Features

* **cli:** add mosaic run and let project add only save the project ([#57](https://github.com/agentic-software-engineers/mosaic/issues/57)) (@Zomt3c) ([fc2e151](https://github.com/agentic-software-engineers/mosaic/commit/fc2e1511587f812136d96a150d2b343d1933de08))
* **cli:** name the coding agent when a project is added ([#54](https://github.com/agentic-software-engineers/mosaic/issues/54)) (@Zomt3c) ([4ddfc71](https://github.com/agentic-software-engineers/mosaic/commit/4ddfc7172836d0617debe76a9a45ef04e435581d))
* **cli:** name the kind of git host when a project is added ([#52](https://github.com/agentic-software-engineers/mosaic/issues/52)) (@Zomt3c) ([1773e44](https://github.com/agentic-software-engineers/mosaic/commit/1773e44835f4f54ca19328cbacf4c8aa9046e209))
* **cli:** say so when a list of projects or issues is empty ([#58](https://github.com/agentic-software-engineers/mosaic/issues/58)) (@Zomt3c) ([8c17c84](https://github.com/agentic-software-engineers/mosaic/commit/8c17c8459505f39d6583ade0df52d4ba7f492847))
* **cli:** show what a failed program said last instead of asking beforehand ([#53](https://github.com/agentic-software-engineers/mosaic/issues/53)) (@Zomt3c) ([72c1577](https://github.com/agentic-software-engineers/mosaic/commit/72c1577d6618183c91eaaf9da502fbde0d0728b3))
* **cli:** start mosaic with its first commands ([#25](https://github.com/agentic-software-engineers/mosaic/issues/25)) (@Zomt3c) ([cfa79b1](https://github.com/agentic-software-engineers/mosaic/commit/cfa79b1366f3b695a1ffb739b6b673396cbe41b2))
* **core:** build an issue in a sealed container, from the clone to the pull request ([#59](https://github.com/agentic-software-engineers/mosaic/issues/59)) (@Zomt3c) ([4ece61c](https://github.com/agentic-software-engineers/mosaic/commit/4ece61ce587e06acc6e447a98dcb6a5836d6e91a))
* **core:** check every value the store takes ([#18](https://github.com/agentic-software-engineers/mosaic/issues/18)) (@Zomt3c) ([b0f2d70](https://github.com/agentic-software-engineers/mosaic/commit/b0f2d70c5d3eeab4771f8d2949893ae4b2f97729))
* **core:** find free ports for the services of a project ([#21](https://github.com/agentic-software-engineers/mosaic/issues/21)) (@Zomt3c) ([1b1ac99](https://github.com/agentic-software-engineers/mosaic/commit/1b1ac99fe60a642e05cda65819c5b787352de9fa))
* **core:** give errors one form and one exit code per kind, and drop what nothing used ([#62](https://github.com/agentic-software-engineers/mosaic/issues/62)) (@Zomt3c) ([2d64c22](https://github.com/agentic-software-engineers/mosaic/commit/2d64c22b40f79cc98b7c4eb84a7e76130764aa00))
* **core:** go on at the step that failed, remove an issue, and fix what the code review found ([#63](https://github.com/agentic-software-engineers/mosaic/issues/63)) (@Zomt3c) ([ece3c2c](https://github.com/agentic-software-engineers/mosaic/commit/ece3c2c6c5e35e24e71e4d1752183fd36cb6a0db))
* **core:** keep issues as files ([#17](https://github.com/agentic-software-engineers/mosaic/issues/17)) (@Zomt3c) ([2f18f54](https://github.com/agentic-software-engineers/mosaic/commit/2f18f543cc6df6fb660801368172cd14708aac9a))
* **core:** keep projects as files ([#15](https://github.com/agentic-software-engineers/mosaic/issues/15)) (@Zomt3c) ([923cb50](https://github.com/agentic-software-engineers/mosaic/commit/923cb504b1b0f2c16871b422acb356d928223f27))
* **core:** keep the runs of an issue and let one run at a time take a project ([#20](https://github.com/agentic-software-engineers/mosaic/issues/20)) (@Zomt3c) ([040dece](https://github.com/agentic-software-engineers/mosaic/commit/040decea191a0dbcc4b6220d817b78ec5ba1ea63))
* **core:** make Mosaic an extension of o3s: check the cage and leave the network to it ([#60](https://github.com/agentic-software-engineers/mosaic/issues/60)) (@Zomt3c) ([46c1c9a](https://github.com/agentic-software-engineers/mosaic/commit/46c1c9a638fa33b02f0163da60cfac741f0b85f2))
* **core:** open a project once when it is added ([#28](https://github.com/agentic-software-engineers/mosaic/issues/28)) (@Zomt3c) ([c593f53](https://github.com/agentic-software-engineers/mosaic/commit/c593f53a0055d35333ae2d68849e5474d7631f64))
* **core:** read the stacks with their ports and options ([#22](https://github.com/agentic-software-engineers/mosaic/issues/22)) (@Zomt3c) ([1469c8e](https://github.com/agentic-software-engineers/mosaic/commit/1469c8ebf2c0b306573fc3d1a48bd755eea42f8f))
* **core:** run the programs mosaic drives ([#13](https://github.com/agentic-software-engineers/mosaic/issues/13)) (@Zomt3c) ([d3da4f8](https://github.com/agentic-software-engineers/mosaic/commit/d3da4f8cc2036bbb0f74849595a73f798d421318))
* **core:** stop an agent that does not end within 60 minutes ([#61](https://github.com/agentic-software-engineers/mosaic/issues/61)) (@Zomt3c) ([4574593](https://github.com/agentic-software-engineers/mosaic/commit/45745937bb6fd58ef15970ded25b7decc9e87767))
* **stack:** add the stack plain in place of laravel-php and write nothing into the clone ([#55](https://github.com/agentic-software-engineers/mosaic/issues/55)) (@Zomt3c) ([ec0b777](https://github.com/agentic-software-engineers/mosaic/commit/ec0b7771d950e60905786b97ac1af88352ee9cd0))


### Bug Fixes

* **core:** enter an issue whole or not at all ([#66](https://github.com/agentic-software-engineers/mosaic/issues/66)) (@Zomt3c) ([437b636](https://github.com/agentic-software-engineers/mosaic/commit/437b636920e3ceb846e73770d680b05b8099e9b6))
* **core:** give a step that failed the kind Failed with the exit code 1 ([#67](https://github.com/agentic-software-engineers/mosaic/issues/67)) (@Zomt3c) ([19400ba](https://github.com/agentic-software-engineers/mosaic/commit/19400ba5e1d833f275babafca08c47b9f46f817a))
* **core:** keep an issue built once its pull request is open ([#64](https://github.com/agentic-software-engineers/mosaic/issues/64)) (@Zomt3c) ([f87fa81](https://github.com/agentic-software-engineers/mosaic/commit/f87fa819de143e6e78007244a6f937f5df26b77f))
* **core:** make the error messages say what is, in a short and steady form ([#70](https://github.com/agentic-software-engineers/mosaic/issues/70)) (@Zomt3c) ([7144c7a](https://github.com/agentic-software-engineers/mosaic/commit/7144c7a565dc0820e139947fe524bdae9ca72ffc))
* **core:** name a missing document of an issue with the exit code 3 ([#69](https://github.com/agentic-software-engineers/mosaic/issues/69)) (@Zomt3c) ([ecd4efb](https://github.com/agentic-software-engineers/mosaic/commit/ecd4efbbd21eb693e242f015671c00ff49fb530e))
* **core:** name the repo of the project when the pull request is opened ([#75](https://github.com/agentic-software-engineers/mosaic/issues/75)) (@Zomt3c) ([018bd23](https://github.com/agentic-software-engineers/mosaic/commit/018bd23ff665502c12667327cb3ccd35efa03324))
* **core:** refuse an unknown stack like an unknown host or agent ([#68](https://github.com/agentic-software-engineers/mosaic/issues/68)) (@Zomt3c) ([d86cda9](https://github.com/agentic-software-engineers/mosaic/commit/d86cda92c722ebb2fa2fb2cb4a5f3773c0bcbf57))
* **core:** say in words that Mosaic was stopped or a step did not end in its time ([#65](https://github.com/agentic-software-engineers/mosaic/issues/65)) (@Zomt3c) ([170fb43](https://github.com/agentic-software-engineers/mosaic/commit/170fb436ce5b433795e20db3888386038ecedab0))
* **deps:** update go module directive to v1.27.5 ([#33](https://github.com/agentic-software-engineers/mosaic/issues/33)) ([@ase-renovate](https://github.com/ase-renovate)[bot]) ([88f1a59](https://github.com/agentic-software-engineers/mosaic/commit/88f1a597e05298a3ddd9a8aaa1f1db86eae8b7c0))
* **deps:** update module github.com/spf13/pflag to v1.1.0 ([#35](https://github.com/agentic-software-engineers/mosaic/issues/35)) ([@ase-renovate](https://github.com/ase-renovate)[bot]) ([1e2983e](https://github.com/agentic-software-engineers/mosaic/commit/1e2983e53b59cf21ad631001e85eb0791dc163cb))
