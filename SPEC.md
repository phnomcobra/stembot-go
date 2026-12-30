# Implementation Spec
This is to be a direct port of stembot-rust v3.1.0
stembot-python and stembot-rust are compatible with one another.

# Requirements
1. Replicate the general project structure used for stembot-rust.
2. When porting unit tests, ensure the expected values are represenented as simple data types: strings, integers, etc.
3. Use the unit tests as data contracts to enforce protocol compatiblity.
4. Use godantic to model, decode, and serialize data structures.
5. Create a similar docker compose file to deploy a mesh and exercise configuration.
6. Implement the same supporting shell scripts to run, package, and control agents.
7. Update the readme
8. Start a change log beginning at 3.1.0
9. Preserve the school folder and supporting shell scripts.

# References
1. stembot-rust (application to port)
    ../stembot-rust
    https://github.com/phnomcobra/stembot-rust/releases/tag/v3.1.0
2. stembod-python (reference design)
    ../stembot-python
    https://github.com/phnomcobra/stembot-python/releases/tag/v3.1.0
