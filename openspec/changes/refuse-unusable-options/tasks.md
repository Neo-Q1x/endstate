## 1. Engine

- [x] 1.1 Refuse an unusable option in the six commands, and `--dry-run` where a command that writes has none, with a test for each scenario and for every flag that `capabilities` lists.
- [x] 1.2 Describe the refusal in `docs/contracts/cli-json-contract.md`.
- [x] 1.4 Refuse an unknown option in every other command but `capabilities`, let `schedule run` go on with a warning, and test every command line that a released app or a saved task sends.
- [x] 1.5 Test that the readme and the contracts name only commands and options that the engine has.
- [ ] 1.3 Run the tests of `cmd/endstate` on the three systems.

## 2. GUI repository

- [ ] 2.1 Mirror the contract.
